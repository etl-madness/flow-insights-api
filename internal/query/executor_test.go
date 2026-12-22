package query

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/microsoft/go-mssqldb/msdsn"
)

func TestExecuteSQLite(t *testing.T) {
	result, err := Execute(context.Background(), "telemetry", "sqlite://:memory:", "SELECT 42 AS run_count, 'SUCCESS' AS status", nil, 100, 5)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.RowCount != 1 {
		t.Fatalf("RowCount = %d", result.RowCount)
	}
	if result.Rows[0]["status"] != "SUCCESS" {
		t.Fatalf("row = %+v", result.Rows[0])
	}
}

func TestParseMSSQLADOConnectionString(t *testing.T) {
	dsn := `Data Source=testserver;Initial Catalog=testdb;Persist Security Info=False;Authentication=ActiveDirectoryIntegrated`
	driver, dialect, cleanDSN := ParseDSN(dsn)
	if driver != "sqlserver" || dialect != "sqlserver" {
		t.Fatalf("ParseDSN() = %q, %q", driver, dialect)
	}
	if cleanDSN != dsn {
		t.Fatalf("clean DSN = %q", cleanDSN)
	}
}

func TestParseAllDSNFormats(t *testing.T) {
	tests := []struct {
		dsn     string
		driver  string
		dialect string
	}{
		{"postgres://user:pass@localhost/db", "postgres", "postgres"},
		{"mysql://user:pass@tcp(localhost:3306)/db", "mysql", "mysql"},
		{"sql://sqlite@data.db", "sqlite", "sqlite"},
		{"oracle://user:pass@localhost/service", "oracle", "oracle"},
		{"Server=myserver;Database=mydb", "sqlserver", "sqlserver"},
	}
	for _, test := range tests {
		driver, dialect, _ := ParseDSN(test.dsn)
		if driver != test.driver || dialect != test.dialect {
			t.Errorf("ParseDSN(%q) = %q/%q", test.dsn, driver, dialect)
		}
	}
}

func TestNormalizeValuesAndTypes(t *testing.T) {
	if normalizeValue(nil) != nil {
		t.Fatal("nil normalization failed")
	}
	if normalizeValue([]byte("text")) != "text" {
		t.Fatal("byte normalization failed")
	}
	now := time.Now().UTC()
	if normalizeValue(now) != now {
		t.Fatal("time normalization failed")
	}
	if normalizeValue(json.RawMessage(`{"a":1}`)).(map[string]any)["a"] != float64(1) {
		t.Fatal("JSON normalization failed")
	}
	if normalizeColumnType("BIGINT") != "integer" {
		t.Fatal("integer type failed")
	}
	if normalizeColumnType("DOUBLE") != "number" {
		t.Fatal("number type failed")
	}
	if normalizeColumnType("DATETIME") != "datetime" {
		t.Fatal("datetime type failed")
	}
	if normalizeColumnType("JSON") != "json" {
		t.Fatal("json type failed")
	}
	if normalizeColumnType("NVARCHAR") != "string" {
		t.Fatal("string type failed")
	}
	if normalizeColumnType("OTHER") != "unknown" {
		t.Fatal("unknown type failed")
	}
	if inferColumnType(true) != "boolean" ||
		inferColumnType(int64(1)) != "integer" ||
		inferColumnType(float64(1)) != "number" ||
		inferColumnType(now) != "datetime" ||
		inferColumnType(map[string]any{}) != "json" ||
		inferColumnType("text") != "string" ||
		inferColumnType(struct{}{}) != "unknown" {
		t.Fatal("inferColumnType coverage failed")
	}
}

func TestExecuteLimitInvalidAndTimeout(t *testing.T) {
	result, err := Execute(context.Background(), "test", "sqlite://:memory:", "SELECT 1 AS n", nil, -1, -1)
	if err != nil || result.RowCount != 1 {
		t.Fatalf("Execute defaults = %+v, %v", result, err)
	}
	if _, err := Execute(context.Background(), "test", "sqlite://:memory:", "UPDATE run SET status='FAIL'", nil, 100, 5); err == nil {
		t.Fatal("write query should fail")
	}
	if _, err := Execute(context.Background(), "test", "sqlite://:memory:", "", nil, 100, 5); err == nil {
		t.Fatal("empty query should fail")
	}
}

func TestNormalizeKerberosConfig(t *testing.T) {
	t.Setenv("KRB5CCNAME", "FILE:/krb5cache/krb5cc_1000")
	t.Setenv("KRB5_KTNAME", "FILE:/etc/krb5.keytab")
	t.Setenv("AD_REALM", "EXAMPLE.COM")
	t.Setenv("AD_USER", `EXAMPLE\svc_flow_insights`)
	t.Setenv("KRB5_CONFIG", "/etc/krb5.conf")
	cfg := msdsn.Config{Parameters: make(map[string]string)}
	normalizeKerberosConfig(&cfg)
	if cfg.Parameters["krb5-credcachefile"] != "/krb5cache/krb5cc_1000" {
		t.Fatalf("ccache = %q", cfg.Parameters["krb5-credcachefile"])
	}
	if cfg.Parameters["krb5-keytabfile"] != "/etc/krb5.keytab" {
		t.Fatalf("keytab = %q", cfg.Parameters["krb5-keytabfile"])
	}
	if cfg.User != "svc_flow_insights" {
		t.Fatalf("user = %q, want svc_flow_insights", cfg.User)
	}

	// When no principal user env var is set and ccache is present, omit krb5-keytabfile so ccache is used
	t.Setenv("KRB5_PRINCIPAL", "")
	t.Setenv("AD_USER", "")
	t.Setenv("FLOW_WINDOWS_USER", "")
	t.Setenv("HOST_USERNAME", "")
	cfgCcacheOnly := msdsn.Config{Parameters: make(map[string]string)}
	normalizeKerberosConfig(&cfgCcacheOnly)
	if cfgCcacheOnly.Parameters["krb5-credcachefile"] != "/krb5cache/krb5cc_1000" {
		t.Fatalf("ccache = %q", cfgCcacheOnly.Parameters["krb5-credcachefile"])
	}
	if cfgCcacheOnly.Parameters["krb5-keytabfile"] != "" {
		t.Fatalf("expected krb5-keytabfile to be cleared without user, got %q", cfgCcacheOnly.Parameters["krb5-keytabfile"])
	}
	normalizeKerberosConfig(nil)
}
