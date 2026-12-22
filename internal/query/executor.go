package query

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/integratedauth"
	"github.com/microsoft/go-mssqldb/integratedauth/krb5"
	"github.com/microsoft/go-mssqldb/msdsn"
	_ "github.com/sijms/go-ora/v2"
	_ "modernc.org/sqlite"
)

func init() {
	configureUnixKerberosSQLServerAuth()
}

func configureUnixKerberosSQLServerAuth() {
	if runtime.GOOS == "windows" {
		return
	}
	_ = integratedauth.SetIntegratedAuthenticationProvider("krb5", integratedauth.ProviderFunc(func(cfg msdsn.Config) (integratedauth.IntegratedAuthenticator, error) {
		normalizeKerberosConfig(&cfg)
		return krb5.AuthProviderFunc.GetIntegratedAuthenticator(cfg)
	}))
	integratedauth.DefaultProviderName = "krb5"
}

func normalizeKerberosConfig(cfg *msdsn.Config) {
	if cfg == nil {
		return
	}
	if cfg.Parameters == nil {
		cfg.Parameters = make(map[string]string)
	}
	ccache := strings.TrimSpace(cfg.Parameters["krb5-credcachefile"])
	if ccache == "" {
		ccache = strings.TrimSpace(os.Getenv("KRB5CCNAME"))
	}
	ccache = strings.TrimPrefix(ccache, "FILE:")
	if ccache != "" {
		cfg.Parameters["krb5-credcachefile"] = ccache
	}
	keytab := strings.TrimSpace(cfg.Parameters["krb5-keytabfile"])
	if keytab == "" {
		keytab = strings.TrimSpace(os.Getenv("KRB5_KTNAME"))
	}
	keytab = strings.TrimPrefix(keytab, "FILE:")
	if keytab != "" {
		cfg.Parameters["krb5-keytabfile"] = keytab
	}
	if strings.TrimSpace(cfg.Parameters["krb5-realm"]) == "" {
		cfg.Parameters["krb5-realm"] = strings.TrimSpace(os.Getenv("AD_REALM"))
	}
	if strings.TrimSpace(cfg.Parameters["krb5-configfile"]) == "" {
		cfg.Parameters["krb5-configfile"] = strings.TrimSpace(os.Getenv("KRB5_CONFIG"))
	}
	if cfg.Parameters["krb5-keytabfile"] != "" && strings.TrimSpace(cfg.User) == "" {
		if principal := resolveKerberosPrincipalUser(); principal != "" {
			cfg.User = principal
		} else if cfg.Parameters["krb5-credcachefile"] != "" {
			// go-mssqldb requires User when krb5-keytabfile is set; fall back to the
			// credential cache when no keytab principal user is configured.
			delete(cfg.Parameters, "krb5-keytabfile")
		}
	}
}

func resolveKerberosPrincipalUser() string {
	for _, candidate := range []string{
		os.Getenv("KRB5_PRINCIPAL"),
		os.Getenv("AD_USER"),
		os.Getenv("FLOW_WINDOWS_USER"),
		os.Getenv("HOST_USERNAME"),
	} {
		v := strings.TrimSpace(candidate)
		if v == "" {
			continue
		}
		if slashIdx := strings.LastIndexAny(v, `\/`); slashIdx >= 0 {
			v = strings.TrimSpace(v[slashIdx+1:])
		}
		if atIdx := strings.IndexByte(v, '@'); atIdx > 0 {
			v = strings.TrimSpace(v[:atIdx])
		}
		if v != "" {
			return v
		}
	}
	return ""
}

type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type Result struct {
	Columns      []Column         `json:"columns"`
	Rows         []map[string]any `json:"rows"`
	RowCount     int              `json:"row_count"`
	Truncated    bool             `json:"truncated"`
	SourceID     string           `json:"source_id"`
	SourceStatus string           `json:"source_status"`
	RefreshedAt  time.Time        `json:"refreshed_at"`
	DurationMS   int64            `json:"duration_ms"`
	CacheStatus  string           `json:"cache_status"`
}

type Request struct {
	SourceID       string         `json:"source_id"`
	SQL            string         `json:"sql"`
	Parameters     map[string]any `json:"parameters"`
	Limit          int            `json:"limit"`
	TimeoutSeconds int            `json:"timeout_seconds"`
}

func ParseDSN(rawDSN string) (string, string, string) {
	dsn := strings.TrimSpace(rawDSN)
	lower := strings.ToLower(dsn)
	switch {
	case strings.HasPrefix(lower, "sqlserver://"),
		strings.Contains(lower, "server="),
		strings.Contains(lower, "data source="),
		strings.Contains(lower, "initial catalog="),
		strings.Contains(lower, "authentication=activedirectory"),
		strings.Contains(lower, "fedauth="):
		return "sqlserver", "sqlserver", dsn
	case strings.HasPrefix(lower, "postgres://"), strings.HasPrefix(lower, "postgresql://"):
		return "postgres", "postgres", dsn
	case strings.HasPrefix(lower, "mysql://"):
		return "mysql", "mysql", strings.TrimPrefix(dsn, "mysql://")
	case strings.HasPrefix(lower, "sqlite://"), strings.HasPrefix(lower, "sqlite3://"), dsn == ":memory:", strings.HasSuffix(lower, ".db"), strings.HasSuffix(lower, ".sqlite"), strings.HasSuffix(lower, ".sqlite3"):
		clean := strings.TrimPrefix(strings.TrimPrefix(dsn, "sqlite://"), "sqlite3://")
		return "sqlite", "sqlite", clean
	case strings.HasPrefix(lower, "oracle://"):
		return "oracle", "oracle", dsn
	default:
		return "sqlite", "sqlite", dsn
	}
}

func Execute(ctx context.Context, sourceID, dsn, sqlText string, parameters map[string]any, limit, timeoutSeconds int) (*Result, error) {
	if err := ValidateReadOnly(sqlText); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 10000 {
		limit = 10000
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 30
	}
	if timeoutSeconds > 300 {
		timeoutSeconds = 300
	}

	driver, _, cleanDSN := ParseDSN(dsn)
	db, err := sql.Open(driver, cleanDSN)
	if err != nil {
		return nil, fmt.Errorf("open source: %w", err)
	}
	defer db.Close()

	queryCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()

	start := time.Now()
	keys := make([]string, 0, len(parameters))
	for key := range parameters {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	args := make([]any, 0, len(keys))
	for _, key := range keys {
		args = append(args, sql.Named(key, parameters[key]))
	}

	rows, err := db.QueryContext(queryCtx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("execute source query: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	columnTypes, _ := rows.ColumnTypes()
	resultColumns := make([]Column, len(columns))
	for i, name := range columns {
		databaseType := ""
		if i < len(columnTypes) {
			databaseType = columnTypes[i].DatabaseTypeName()
		}
		resultColumns[i] = Column{Name: name, Type: normalizeColumnType(databaseType)}
	}

	resultRows := make([]map[string]any, 0)
	truncated := false
	for rows.Next() {
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if len(resultRows) >= limit {
			truncated = true
			break
		}
		row := make(map[string]any, len(columns))
		for i, name := range columns {
			normalized := normalizeValue(values[i])
			row[name] = normalized
			if resultColumns[i].Type == "unknown" {
				resultColumns[i].Type = inferColumnType(normalized)
			}
		}
		resultRows = append(resultRows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &Result{
		Columns:      resultColumns,
		Rows:         resultRows,
		RowCount:     len(resultRows),
		Truncated:    truncated,
		SourceID:     sourceID,
		SourceStatus: "healthy",
		RefreshedAt:  time.Now().UTC(),
		DurationMS:   time.Since(start).Milliseconds(),
		CacheStatus:  "live",
	}, nil
}

func normalizeValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case []byte:
		return string(typed)
	case time.Time:
		return typed.UTC()
	case json.RawMessage:
		var decoded any
		if err := json.Unmarshal(typed, &decoded); err == nil {
			return decoded
		}
		return string(typed)
	default:
		return typed
	}
}

func normalizeColumnType(databaseType string) string {
	upper := strings.ToUpper(strings.TrimSpace(databaseType))
	switch {
	case strings.Contains(upper, "BOOL"):
		return "boolean"
	case strings.Contains(upper, "INT"), strings.Contains(upper, "DECIMAL"), strings.Contains(upper, "NUMERIC"):
		return "integer"
	case strings.Contains(upper, "FLOAT"), strings.Contains(upper, "REAL"), strings.Contains(upper, "DOUBLE"), strings.Contains(upper, "NUMBER"), strings.Contains(upper, "DEC"):
		return "number"
	case strings.Contains(upper, "DATE"), strings.Contains(upper, "TIME"), strings.Contains(upper, "TIMESTAMP"):
		return "datetime"
	case strings.Contains(upper, "JSON"), strings.Contains(upper, "XML"):
		return "json"
	case strings.Contains(upper, "CHAR"), strings.Contains(upper, "TEXT"), strings.Contains(upper, "UUID"):
		return "string"
	default:
		return "unknown"
	}
}

func inferColumnType(value any) string {
	switch value.(type) {
	case bool:
		return "boolean"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return "integer"
	case float32, float64:
		return "number"
	case time.Time:
		return "datetime"
	case map[string]any, []any, json.RawMessage:
		return "json"
	case string:
		return "string"
	default:
		return "unknown"
	}
}
