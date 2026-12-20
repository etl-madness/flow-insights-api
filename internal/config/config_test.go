package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/etl-madness/flow-insights-api/internal/tableconfig"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("FLOW_INSIGHTS_DSN", "")
	t.Setenv("FLOW_INSIGHTS_REPORTING_DSN", "")
	t.Setenv("FLOW_INSIGHTS_ADDR", "")
	t.Setenv("FLOW_INSIGHTS_TABLES_CONFIG", "")

	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ListenAddr != ":8081" {
		t.Fatalf("ListenAddr = %q, want :8081", cfg.ListenAddr)
	}
	if cfg.DSN != "sqlite://:memory:" {
		t.Fatalf("DSN = %q", cfg.DSN)
	}
}

func TestLoadEnvFileAndEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow-insights.env")
	if err := os.WriteFile(path, []byte("FLOW_INSIGHTS_ADDR=:9091\nFLOW_INSIGHTS_REPORTING_DSN=sqlite://reporting.db\n"), 0644); err != nil {
		t.Fatal(err)
	}
	unsetEnvForTest(t, "FLOW_INSIGHTS_ADDR")
	unsetEnvForTest(t, "FLOW_INSIGHTS_REPORTING_DSN")

	cfg, err := Load([]string{"-env-file", path})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ListenAddr != ":9091" {
		t.Fatalf("ListenAddr = %q", cfg.ListenAddr)
	}
	if cfg.ReportingDSN != "sqlite://reporting.db" {
		t.Fatalf("ReportingDSN = %q", cfg.ReportingDSN)
	}
}

func unsetEnvForTest(t *testing.T, key string) {
	t.Helper()
	previous, existed := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, previous)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

func TestLoadJWTKeyRing(t *testing.T) {
	t.Setenv("FLOW_INSIGHTS_JWT_SIGNING_KEYS", `{"primary":"current-secret","next":"next-secret"}`)
	t.Setenv("FLOW_INSIGHTS_JWT_KEY_ID", "next")
	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.JWTSigningKeys["primary"] != "current-secret" || cfg.JWTSigningKeys["next"] != "next-secret" {
		t.Fatalf("JWT key ring = %+v", cfg.JWTSigningKeys)
	}
	if cfg.JWTKeyID != "next" {
		t.Fatalf("JWT key ID = %q", cfg.JWTKeyID)
	}
}

func TestMandatoryMTLSRequiresClientCA(t *testing.T) {
	t.Setenv("FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT", "true")
	t.Setenv("FLOW_INSIGHT_API_TLS_CLIENT_CA", "")
	if _, err := Load(nil); err == nil {
		t.Fatal("mandatory mTLS should require a client CA")
	}
}

func TestMandatoryMTLSConfiguration(t *testing.T) {
	t.Setenv("FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT", "true")
	t.Setenv("FLOW_INSIGHT_API_TLS_CLIENT_CA", "/tmp/enterprise-ca.crt")
	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.TLSRequireClientCert {
		t.Fatal("mandatory mTLS was not enabled")
	}
	if cfg.TLSClientCAPath != "/tmp/enterprise-ca.crt" {
		t.Fatalf("TLS client CA = %q", cfg.TLSClientCAPath)
	}
}

func TestApplyTableConfig(t *testing.T) {
	cfg := tableconfig.Config{
		Schema:           "reporting",
		Sources:          "source_registry",
		Dashboards:       "reporting_dashboards",
		DashboardSharing: "reporting_sharing",
		Widgets:          "reporting_widgets",
		QueryTemplates:   "reporting_templates",
		RefreshHistory:   "reporting_refresh",
		AuditEvents:      "reporting_audit",
	}
	if err := ApplyTableConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if tableconfig.TableSources != "reporting.source_registry" {
		t.Fatalf("TableSources = %q", tableconfig.TableSources)
	}
}
