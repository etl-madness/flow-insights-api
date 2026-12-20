package tableconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	DefaultSchema = "dbo"

	DefaultTableSources          = "insights_sources"
	DefaultTableDashboards       = "insights_dashboards"
	DefaultTableDashboardSharing = "insights_dashboard_sharing"
	DefaultTableWidgets          = "insights_widgets"
	DefaultTableQueryTemplates   = "insights_query_templates"
	DefaultTableRefreshHistory   = "insights_refresh_history"
	DefaultTableAuditEvents      = "insights_audit_events"
)

var Active = Default()

var (
	TableSources          = Active.Qualify(Active.Sources)
	TableDashboards       = Active.Qualify(Active.Dashboards)
	TableDashboardSharing = Active.Qualify(Active.DashboardSharing)
	TableWidgets          = Active.Qualify(Active.Widgets)
	TableQueryTemplates   = Active.Qualify(Active.QueryTemplates)
	TableRefreshHistory   = Active.Qualify(Active.RefreshHistory)
	TableAuditEvents      = Active.Qualify(Active.AuditEvents)
)

type Config struct {
	Schema           string `json:"schema,omitempty" yaml:"schema,omitempty"`
	Sources          string `json:"insights_sources,omitempty" yaml:"insights_sources,omitempty"`
	Dashboards       string `json:"insights_dashboards,omitempty" yaml:"insights_dashboards,omitempty"`
	DashboardSharing string `json:"insights_dashboard_sharing,omitempty" yaml:"insights_dashboard_sharing,omitempty"`
	Widgets          string `json:"insights_widgets,omitempty" yaml:"insights_widgets,omitempty"`
	QueryTemplates   string `json:"insights_query_templates,omitempty" yaml:"insights_query_templates,omitempty"`
	RefreshHistory   string `json:"insights_refresh_history,omitempty" yaml:"insights_refresh_history,omitempty"`
	AuditEvents      string `json:"insights_audit_events,omitempty" yaml:"insights_audit_events,omitempty"`
}

func Default() Config {
	return Config{
		Schema:           strings.TrimSuffix(strings.TrimSpace(DefaultSchema), "."),
		Sources:          strings.TrimSpace(DefaultTableSources),
		Dashboards:       strings.TrimSpace(DefaultTableDashboards),
		DashboardSharing: strings.TrimSpace(DefaultTableDashboardSharing),
		Widgets:          strings.TrimSpace(DefaultTableWidgets),
		QueryTemplates:   strings.TrimSpace(DefaultTableQueryTemplates),
		RefreshHistory:   strings.TrimSpace(DefaultTableRefreshHistory),
		AuditEvents:      strings.TrimSpace(DefaultTableAuditEvents),
	}
}

func LoadFile(path string) (Config, error) {
	data, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		return Config{}, fmt.Errorf("failed reading tables config %q: %w", path, err)
	}
	return Parse(data)
}

func Parse(data []byte) (Config, error) {
	cfg := Default()
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return cfg, cfg.Validate()
	}

	var rawMap map[string]any
	if trimmed[0] == '{' {
		if err := json.Unmarshal(trimmed, &rawMap); err != nil {
			return Config{}, fmt.Errorf("invalid JSON in tables config: %w", err)
		}
		if err := json.Unmarshal(trimmed, &cfg); err != nil {
			return Config{}, fmt.Errorf("invalid JSON in tables config: %w", err)
		}
	} else {
		if err := yaml.Unmarshal(trimmed, &rawMap); err != nil {
			return Config{}, fmt.Errorf("invalid YAML in tables config: %w", err)
		}
		if err := yaml.Unmarshal(trimmed, &cfg); err != nil {
			return Config{}, fmt.Errorf("invalid YAML in tables config: %w", err)
		}
	}

	if val, ok := rawMap["schema"]; ok {
		if val == nil {
			cfg.Schema = ""
		} else if s, ok := val.(string); ok {
			cfg.Schema = strings.TrimSuffix(strings.TrimSpace(s), ".")
		}
	} else {
		cfg.Schema = strings.TrimSuffix(strings.TrimSpace(cfg.Schema), ".")
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

const identChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_"

func isValidIdent(ident string) bool {
	if ident == "" || len(ident) > 128 {
		return false
	}
	for i := 0; i < len(ident); i++ {
		ch := ident[i]
		if strings.IndexByte(identChars, ch) < 0 {
			return false
		}
		if i == 0 && ch >= '0' && ch <= '9' {
			return false
		}
	}
	return true
}

func validateTableRef(fieldName, raw string) error {
	trimmed := strings.TrimSpace(raw)
	parts := strings.Split(trimmed, ".")
	if len(parts) == 1 {
		if !isValidIdent(parts[0]) {
			return fmt.Errorf("invalid table identifier %q for %s", raw, fieldName)
		}
		return nil
	}
	if len(parts) == 2 {
		if !isValidIdent(parts[0]) || !isValidIdent(parts[1]) {
			return fmt.Errorf("invalid qualified table identifier %q for %s", raw, fieldName)
		}
		return nil
	}
	return fmt.Errorf("invalid table identifier %q for %s (expected <table> or <schema>.<table>)", raw, fieldName)
}

func (c Config) Validate() error {
	schema := strings.TrimSuffix(strings.TrimSpace(c.Schema), ".")
	if schema != "" && !isValidIdent(schema) {
		return fmt.Errorf("invalid schema identifier %q", c.Schema)
	}

	checks := []struct {
		name string
		val  string
	}{
		{"insights_sources", c.Sources},
		{"insights_dashboards", c.Dashboards},
		{"insights_dashboard_sharing", c.DashboardSharing},
		{"insights_widgets", c.Widgets},
		{"insights_query_templates", c.QueryTemplates},
		{"insights_refresh_history", c.RefreshHistory},
		{"insights_audit_events", c.AuditEvents},
	}
	for _, check := range checks {
		if err := validateTableRef(check.name, check.val); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) SchemaPrefix() string {
	schema := strings.TrimSuffix(strings.TrimSpace(c.Schema), ".")
	if schema == "" {
		return ""
	}
	return schema + "."
}

func (c Config) Qualify(tableName string) string {
	tableName = strings.TrimSpace(tableName)
	if tableName == "" || strings.Contains(tableName, ".") {
		return tableName
	}
	return c.SchemaPrefix() + tableName
}

func (c Config) Resolve(dialect, tableName string) string {
	qualified := c.Qualify(tableName)
	switch strings.ToLower(strings.TrimSpace(dialect)) {
	case "sqlite", "sqlite3":
		if idx := strings.LastIndex(qualified, "."); idx >= 0 && idx+1 < len(qualified) {
			return qualified[idx+1:]
		}
	case "mysql", "mariadb":
		if strings.HasPrefix(strings.ToLower(qualified), "dbo.") {
			return qualified[4:]
		}
	}
	return qualified
}

func BaseTableName(tableName string) string {
	tableName = strings.TrimSpace(tableName)
	if idx := strings.LastIndex(tableName, "."); idx >= 0 && idx+1 < len(tableName) {
		return tableName[idx+1:]
	}
	return tableName
}

func (c Config) Map(dialect string) map[string]string {
	resolve := func(tableName string) string {
		if strings.TrimSpace(dialect) == "" {
			return c.Qualify(tableName)
		}
		return c.Resolve(dialect, tableName)
	}
	return map[string]string{
		"insights_sources":           resolve(c.Sources),
		"insights_dashboards":        resolve(c.Dashboards),
		"insights_dashboard_sharing": resolve(c.DashboardSharing),
		"insights_widgets":           resolve(c.Widgets),
		"insights_query_templates":   resolve(c.QueryTemplates),
		"insights_refresh_history":   resolve(c.RefreshHistory),
		"insights_audit_events":      resolve(c.AuditEvents),
	}
}

func Apply(cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	Active = cfg
	TableSources = cfg.Qualify(cfg.Sources)
	TableDashboards = cfg.Qualify(cfg.Dashboards)
	TableDashboardSharing = cfg.Qualify(cfg.DashboardSharing)
	TableWidgets = cfg.Qualify(cfg.Widgets)
	TableQueryTemplates = cfg.Qualify(cfg.QueryTemplates)
	TableRefreshHistory = cfg.Qualify(cfg.RefreshHistory)
	TableAuditEvents = cfg.Qualify(cfg.AuditEvents)
	return nil
}
