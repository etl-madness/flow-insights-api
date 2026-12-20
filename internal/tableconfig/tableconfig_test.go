package tableconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseJSONOverlay(t *testing.T) {
	cfg, err := Parse([]byte(`{
		"schema": "reporting",
		"insights_sources": "source_registry",
		"insights_dashboards": "dashboards"
	}`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if cfg.Qualify(cfg.Sources) != "reporting.source_registry" {
		t.Fatalf("Sources = %q", cfg.Qualify(cfg.Sources))
	}
	if cfg.Resolve("sqlite", cfg.Sources) != "source_registry" {
		t.Fatalf("SQLite source name = %q", cfg.Resolve("sqlite", cfg.Sources))
	}
}

func TestParseYAMLAndExplicitEmptySchema(t *testing.T) {
	cfg, err := Parse([]byte("schema: \"\"\ninsights_widgets: widgets\n"))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if cfg.Qualify(cfg.Widgets) != "widgets" {
		t.Fatalf("Widgets = %q", cfg.Qualify(cfg.Widgets))
	}
}

func TestLoadFileAndRejectInvalidIdentifier(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tables.yaml")
	if err := os.WriteFile(path, []byte("schema: bad;schema\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Fatal("LoadFile() expected invalid schema error")
	}
}

func TestApplyUpdatesActiveTableNames(t *testing.T) {
	original := Active
	t.Cleanup(func() {
		_ = Apply(original)
	})

	cfg, err := Parse([]byte(`{"schema":"reporting","insights_sources":"source_registry"}`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if err := Apply(cfg); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if TableSources != "reporting.source_registry" {
		t.Fatalf("TableSources = %q", TableSources)
	}
	if Active.Resolve("sqlite", Active.Sources) != "source_registry" {
		t.Fatalf("SQLite source name = %q", Active.Resolve("sqlite", Active.Sources))
	}
}

func TestDialectResolutionAndMap(t *testing.T) {
	cfg := Config{Schema: "dbo", Sources: "custom_sources", Dashboards: "custom_dashboards"}
	if BaseTableName("dbo.custom_sources") != "custom_sources" {
		t.Fatal("BaseTableName failed")
	}
	if cfg.Resolve("mysql", "dbo.custom_sources") != "custom_sources" {
		t.Fatalf("MySQL dbo resolution = %q", cfg.Resolve("mysql", "dbo.custom_sources"))
	}
	if cfg.Resolve("postgres", "custom_sources") != "dbo.custom_sources" {
		t.Fatalf("Postgres resolution = %q", cfg.Resolve("postgres", "custom_sources"))
	}
	resolved := cfg.Map("sqlite")
	if resolved["insights_sources"] != "custom_sources" {
		t.Fatalf("Map resolution = %+v", resolved)
	}
	if cfg.Map("")["insights_sources"] != "dbo.custom_sources" {
		t.Fatalf("qualified map = %+v", cfg.Map(""))
	}
}

func TestParseFailureBranches(t *testing.T) {
	if _, err := Parse([]byte(`{"schema":`)); err == nil {
		t.Fatal("malformed JSON should fail")
	}
	if _, err := Parse([]byte("schema: [")); err == nil {
		t.Fatal("malformed YAML should fail")
	}
	cfg, err := Parse([]byte(`{"schema":null,"insights_sources":"sources"}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Schema != "" || cfg.Qualify(cfg.Sources) != "sources" {
		t.Fatalf("nil schema config = %+v", cfg)
	}
	if err := (Config{Schema: "bad;schema"}).Validate(); err == nil {
		t.Fatal("invalid schema should fail")
	}
	if err := (Config{Schema: "dbo", Sources: "1bad"}).Validate(); err == nil {
		t.Fatal("invalid table identifier should fail")
	}
}

func TestDefaultSchemaIsDBO(t *testing.T) {
	cfg := Default()
	if cfg.Schema != "dbo" {
		t.Fatalf("Default schema = %q, want dbo", cfg.Schema)
	}
	if cfg.Qualify(cfg.Sources) != "dbo.insights_sources" {
		t.Fatalf("Qualified source = %q", cfg.Qualify(cfg.Sources))
	}
}
