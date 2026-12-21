package config

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/etl-madness/flow-insights-api/internal/tableconfig"
)

var StartupDSN = "sqlite://:memory:"

type ServerConfig struct {
	DSN                  string
	ReportingDSN         string
	ListenAddr           string
	EnvFilePath          string
	TablesConfigPath     string
	PrintDDLDialect      string
	ServiceName          string
	Debug                bool
	JWTSigningKey        string
	JWTSigningKeyFile    string
	JWTKeyID             string
	JWTSigningKeys       map[string]string
	AuthMode             string
	TLSCertPath          string
	TLSKeyPath           string
	TLSClientCAPath      string
	TLSRequireClientCert bool
}

func Load(args []string) (*ServerConfig, error) {
	fs := flag.NewFlagSet("flow-insights-api", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "Primary/telemetry database connection string (or FLOW_INSIGHTS_DSN)")
	reportingDSNFlag := fs.String("reporting-dsn", "", "Reporting database connection string (or FLOW_INSIGHTS_REPORTING_DSN)")
	addrFlag := fs.String("addr", "", "HTTP listen address (default :8081 or FLOW_INSIGHTS_ADDR)")
	envFileFlag := fs.String("env-file", "", "Environment file path (or FLOW_INSIGHTS_ENV_FILE)")
	tablesConfigFlag := fs.String("tables-config", "", "Schema/table mapping file (or FLOW_INSIGHTS_TABLES_CONFIG)")
	printDDLFlag := fs.String("print-ddl", "", "Print reporting schema DDL for a supported dialect, then exit")
	serviceNameFlag := fs.String("service-name", "flow-insights-api", "Windows service name")
	debugFlag := fs.Bool("debug", false, "Enable debug logging")
	jwtKeyFlag := fs.String("jwt-signing-key", "", "Shared JWT signing key (or FLOW_INSIGHTS_JWT_SIGNING_KEY)")
	jwtKeyFileFlag := fs.String("jwt-signing-key-file", "", "Shared JWT signing key file (or FLOW_INSIGHTS_JWT_SIGNING_KEY_FILE)")
	jwtKeyIDFlag := fs.String("jwt-key-id", "", "JWT key ID (or FLOW_INSIGHTS_JWT_KEY_ID)")
	jwtKeysFlag := fs.String("jwt-signing-keys", "", "JSON JWT key ring (or FLOW_INSIGHTS_JWT_SIGNING_KEYS)")
	jwtKeysFileFlag := fs.String("jwt-signing-keys-file", "", "JWT key ring JSON file (or FLOW_INSIGHTS_JWT_SIGNING_KEYS_FILE)")
	authModeFlag := fs.String("auth-mode", "", "Authentication mode: ApiBasic or JWT (or FLOW_INSIGHTS_AUTH_MODE)")
	tlsCertFlag := fs.String("tls-cert", "", "TLS certificate PEM (or FLOW_INSIGHTS_TLS_CERT)")
	tlsKeyFlag := fs.String("tls-key", "", "TLS private key PEM (or FLOW_INSIGHTS_TLS_KEY)")
	tlsClientCAFlag := fs.String("tls-client-ca", "", "TLS client CA PEM bundle (or FLOW_INSIGHT_API_TLS_CLIENT_CA)")
	tlsRequireClientCertFlag := fs.Bool("tls-require-client-cert", false, "Require verified mTLS client certificates on all routes (or FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT)")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	envFilePath := strings.TrimSpace(*envFileFlag)
	if envFilePath == "" {
		envFilePath = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_ENV_FILE"))
	}
	if envFilePath != "" {
		if err := LoadEnvFile(envFilePath); err != nil {
			return nil, fmt.Errorf("failed loading env file %q: %w", envFilePath, err)
		}
	}

	dsn := strings.TrimSpace(*dsnFlag)
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_DSN"))
	}
	if dsn == "" {
		dsn = strings.TrimSpace(StartupDSN)
	}

	reportingDSN := strings.TrimSpace(*reportingDSNFlag)
	if reportingDSN == "" {
		reportingDSN = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_REPORTING_DSN"))
	}

	listenAddr := strings.TrimSpace(*addrFlag)
	if listenAddr == "" {
		listenAddr = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_ADDR"))
	}
	if listenAddr == "" {
		listenAddr = ":8081"
	}

	tablesConfigPath := strings.TrimSpace(*tablesConfigFlag)
	if tablesConfigPath == "" {
		tablesConfigPath = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_TABLES_CONFIG"))
	}
	if tablesConfigPath != "" {
		tableCfg, err := tableconfig.LoadFile(tablesConfigPath)
		if err != nil {
			return nil, fmt.Errorf("failed loading table config %q: %w", tablesConfigPath, err)
		}
		if err := ApplyTableConfig(tableCfg); err != nil {
			return nil, fmt.Errorf("invalid table config %q: %w", tablesConfigPath, err)
		}
	}

	jwtKey := strings.TrimSpace(*jwtKeyFlag)
	if jwtKey == "" {
		jwtKey = firstNonEmptyEnv("FLOW_JWT_SIGNING_KEY", "FLOW_INSIGHTS_JWT_SIGNING_KEY")
	}
	jwtKeyFile := strings.TrimSpace(*jwtKeyFileFlag)
	if jwtKeyFile == "" {
		jwtKeyFile = firstNonEmptyEnv("FLOW_JWT_SIGNING_KEY_FILE", "FLOW_INSIGHTS_JWT_SIGNING_KEY_FILE")
	}
	jwtKeyID := strings.TrimSpace(*jwtKeyIDFlag)
	if jwtKeyID == "" {
		jwtKeyID = firstNonEmptyEnv("FLOW_JWT_KEY_ID", "FLOW_INSIGHTS_JWT_KEY_ID")
	}
	jwtKeysRaw := strings.TrimSpace(*jwtKeysFlag)
	if jwtKeysRaw == "" {
		jwtKeysRaw = firstNonEmptyEnv("FLOW_JWT_SIGNING_KEYS", "FLOW_INSIGHTS_JWT_SIGNING_KEYS")
	}
	jwtKeysFile := strings.TrimSpace(*jwtKeysFileFlag)
	if jwtKeysFile == "" {
		jwtKeysFile = firstNonEmptyEnv("FLOW_JWT_SIGNING_KEYS_FILE", "FLOW_INSIGHTS_JWT_SIGNING_KEYS_FILE")
	}
	jwtKeys := map[string]string{}
	if jwtKeysFile != "" {
		data, err := os.ReadFile(jwtKeysFile)
		if err != nil {
			return nil, fmt.Errorf("failed reading JWT signing key ring %q: %w", jwtKeysFile, err)
		}
		if err := json.Unmarshal(data, &jwtKeys); err != nil {
			return nil, fmt.Errorf("invalid JWT signing key ring %q: %w", jwtKeysFile, err)
		}
	}
	if jwtKeysRaw != "" {
		if err := json.Unmarshal([]byte(jwtKeysRaw), &jwtKeys); err != nil {
			return nil, fmt.Errorf("invalid FLOW_INSIGHTS_JWT_SIGNING_KEYS: %w", err)
		}
	}
	authMode := strings.TrimSpace(*authModeFlag)
	if authMode == "" {
		authMode = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_AUTH_MODE"))
	}
	if authMode == "" {
		authMode = "ApiBasic"
	}
	tlsCert := strings.TrimSpace(*tlsCertFlag)
	if tlsCert == "" {
		tlsCert = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_TLS_CERT"))
	}
	tlsKey := strings.TrimSpace(*tlsKeyFlag)
	if tlsKey == "" {
		tlsKey = strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_TLS_KEY"))
	}
	tlsClientCA := strings.TrimSpace(*tlsClientCAFlag)
	if tlsClientCA == "" {
		tlsClientCA = strings.TrimSpace(os.Getenv("FLOW_INSIGHT_API_TLS_CLIENT_CA"))
	}
	tlsRequireClientCert := *tlsRequireClientCertFlag
	if !tlsRequireClientCert {
		rawRequire := strings.TrimSpace(os.Getenv("FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT"))
		switch strings.ToLower(rawRequire) {
		case "true", "1", "yes", "on":
			tlsRequireClientCert = true
		}
	}
	if tlsRequireClientCert && tlsClientCA == "" {
		return nil, fmt.Errorf("-tls-require-client-cert (FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT) requires -tls-client-ca (FLOW_INSIGHT_API_TLS_CLIENT_CA)")
	}

	debug := *debugFlag
	if !debug {
		debug = strings.EqualFold(strings.TrimSpace(os.Getenv("FLOW_INSIGHTS_DEBUG")), "true")
	}

	return &ServerConfig{
		DSN:                  dsn,
		ReportingDSN:         reportingDSN,
		ListenAddr:           listenAddr,
		EnvFilePath:          envFilePath,
		TablesConfigPath:     tablesConfigPath,
		PrintDDLDialect:      strings.TrimSpace(*printDDLFlag),
		ServiceName:          strings.TrimSpace(*serviceNameFlag),
		Debug:                debug,
		JWTSigningKey:        jwtKey,
		JWTSigningKeyFile:    jwtKeyFile,
		JWTKeyID:             jwtKeyID,
		JWTSigningKeys:       jwtKeys,
		AuthMode:             authMode,
		TLSCertPath:          tlsCert,
		TLSKeyPath:           tlsKey,
		TLSClientCAPath:      tlsClientCA,
		TLSRequireClientCert: tlsRequireClientCert,
	}, nil
}

func ApplyTableConfig(cfg tableconfig.Config) error {
	return tableconfig.Apply(cfg)
}

func firstNonEmptyEnv(keys ...string) string {
	for _, key := range keys {
		if val := strings.TrimSpace(os.Getenv(key)); val != "" {
			return val
		}
	}
	return ""
}
