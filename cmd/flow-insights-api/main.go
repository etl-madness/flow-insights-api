package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/etl-madness/flow-insights-api/internal/config"
	"github.com/etl-madness/flow-insights-api/internal/server"
	productversion "github.com/etl-madness/flow-insights-api/internal/version"
)

func main() {
	for _, arg := range os.Args[1:] {
		switch arg {
		case "-v", "--version":
			fmt.Printf("flow-insights-api %s\n", productversion.Current.Version)
			return
		case "-h", "--help":
			fmt.Println("flow-insights-api")
			fmt.Println()
			fmt.Println("Usage:")
			fmt.Println("  flow-insights-api [options]")
			fmt.Println()
			fmt.Println("Options:")
			fmt.Println("  -v, --version           Print version information and exit")
			fmt.Println("  -h, --help              Print help and exit")
			fmt.Println("  -addr <address>         HTTP listen address")
			fmt.Println("  -tables-config <path>   JSON or YAML schema/table override")
			fmt.Println("  -tls-cert <path>        PEM TLS server certificate")
			fmt.Println("  -tls-key <path>         PEM TLS server private key")
			fmt.Println("  -tls-client-ca <path>   PEM trusted client CA bundle")
			fmt.Println("  -tls-require-client-cert  Require mTLS on every TLS route")
			return
		}
	}

	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		log.Fatalf("[flow-insights-api] configuration error: %v", err)
	}

	s := server.New(cfg)
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if cfg.TLSClientCAPath != "" {
		pemBytes, err := os.ReadFile(filepath.Clean(cfg.TLSClientCAPath))
		if err != nil {
			log.Fatalf("[flow-insights-api] failed loading TLS client CA: %v", err)
		}
		clientCAs := x509.NewCertPool()
		if !clientCAs.AppendCertsFromPEM(pemBytes) {
			log.Fatalf("[flow-insights-api] failed parsing TLS client CA PEM")
		}
		clientAuth := tls.VerifyClientCertIfGiven
		if cfg.TLSRequireClientCert {
			clientAuth = tls.RequireAndVerifyClientCert
		}
		httpServer.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			ClientCAs:  clientCAs,
			ClientAuth: clientAuth,
		}
	} else if cfg.TLSRequireClientCert {
		log.Fatalf("[flow-insights-api] mandatory mTLS requires FLOW_INSIGHT_API_TLS_CLIENT_CA")
	}

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	go func() {
		sig := <-shutdown
		log.Printf("[flow-insights-api] shutting down after %v", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()

	log.Printf("[flow-insights-api] listening on %s", cfg.ListenAddr)
	var errServe error
	if cfg.TLSCertPath != "" || cfg.TLSKeyPath != "" {
		if cfg.TLSCertPath == "" || cfg.TLSKeyPath == "" {
			log.Fatalf("[flow-insights-api] both TLS certificate and key are required")
		}
		errServe = httpServer.ListenAndServeTLS(cfg.TLSCertPath, cfg.TLSKeyPath)
	} else {
		errServe = httpServer.ListenAndServe()
	}
	if errServe != nil && errServe != http.ErrServerClosed {
		log.Fatalf("[flow-insights-api] server error: %v", errServe)
	}
	_ = s.Close()
}
