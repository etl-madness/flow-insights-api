package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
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
