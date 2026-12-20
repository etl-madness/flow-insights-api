package dashboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/etl-madness/flow-insights-api/internal/query"
	"github.com/etl-madness/flow-insights-api/internal/tableconfig"
)

type SQLStore struct {
	db      *sql.DB
	dialect string
	names   map[string]string
}

func NewSQLStore(dsn string) (*SQLStore, error) {
	driver, dialect, cleanDSN := query.ParseDSN(dsn)
	db, err := sql.Open(driver, cleanDSN)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	store := &SQLStore{
		db:      db,
		dialect: dialect,
		names:   tableconfig.Active.Map(dialect),
	}
	db.SetMaxOpenConns(1)
	if dialect == "sqlite" {
		if err := store.ensureSQLiteSchema(context.Background()); err != nil {
			db.Close()
			return nil, err
		}
	}
	return store, nil
}

func (s *SQLStore) Close() error {
	return s.db.Close()
}

func (s *SQLStore) placeholder(index int) string {
	switch s.dialect {
	case "postgres":
		return fmt.Sprintf("$%d", index)
	case "sqlserver", "azuresql":
		return fmt.Sprintf("@p%d", index)
	case "oracle":
		return fmt.Sprintf(":%d", index)
	default:
		return "?"
	}
}

func jsonText(value map[string]any) string {
	if value == nil {
		return ""
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func decodeJSON(value sql.NullString) map[string]any {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return nil
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(value.String), &result); err != nil {
		return nil
	}
	return result
}

func parseSQLiteTime(value sql.NullString) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	for _, layout := range formatLayouts() {
		if parsed, err := time.Parse(layout, value.String); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

func formatLayouts() []string {
	return []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05",
		time.RFC3339,
	}
}

func (s *SQLStore) ensureSQLiteSchema(ctx context.Context) error {
	statements := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			source_id TEXT PRIMARY KEY, name TEXT NOT NULL, source_type TEXT NOT NULL,
			dialect TEXT, credential_ref TEXT, read_only INTEGER NOT NULL DEFAULT 1,
			timeout_seconds INTEGER NOT NULL DEFAULT 30, max_rows INTEGER NOT NULL DEFAULT 1000,
			metadata_json TEXT, is_enabled INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`, s.names["insights_sources"]),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			dashboard_id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT,
			owner_type TEXT NOT NULL, owner_id TEXT NOT NULL, layout_json TEXT,
			is_deleted INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`, s.names["insights_dashboards"]),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			widget_id TEXT PRIMARY KEY, dashboard_id TEXT NOT NULL, name TEXT NOT NULL,
			widget_type TEXT NOT NULL, source_id TEXT, template_id TEXT,
			configuration_json TEXT, layout_json TEXT, is_deleted INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`, s.names["insights_widgets"]),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			dashboard_id TEXT NOT NULL, principal_type TEXT NOT NULL,
			principal_id TEXT NOT NULL, permission TEXT NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
			PRIMARY KEY (dashboard_id, principal_type, principal_id))`, s.names["insights_dashboard_sharing"]),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			template_id TEXT PRIMARY KEY, name TEXT NOT NULL, source_id TEXT NOT NULL,
			dialect TEXT, query_text TEXT NOT NULL, parameter_schema_json TEXT,
			result_schema_json TEXT, version INTEGER NOT NULL DEFAULT 1,
			is_enabled INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL, UNIQUE (name, version),
			FOREIGN KEY (source_id) REFERENCES %s(source_id))`,
			s.names["insights_query_templates"], s.names["insights_sources"]),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			refresh_id TEXT PRIMARY KEY, dashboard_id TEXT, widget_id TEXT, source_id TEXT NOT NULL,
			operation_id TEXT, started_at TEXT NOT NULL, finished_at TEXT,
			row_count INTEGER NOT NULL DEFAULT 0, truncated INTEGER NOT NULL DEFAULT 0,
			source_status TEXT, http_status INTEGER, error_category TEXT)`, s.names["insights_refresh_history"]),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			event_id TEXT PRIMARY KEY, occurred_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			auth_identity TEXT, effective_permissions TEXT, source_id TEXT, operation_id TEXT,
			dashboard_id TEXT, widget_id TEXT, started_at TEXT, finished_at TEXT,
			duration_ms INTEGER, row_count INTEGER, truncated INTEGER NOT NULL DEFAULT 0,
			http_status INTEGER, source_status TEXT, error_category TEXT)`, s.names["insights_audit_events"]),
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLStore) Create(d Dashboard) (Dashboard, error) {
	id, err := newID("dashboard")
	if err != nil {
		return Dashboard{}, err
	}
	now := time.Now().UTC()
	d.ID = id
	d.CreatedAt = now
	d.UpdatedAt = now
	d.IsDeleted = false
	d.OwnerType = strings.TrimSpace(d.OwnerType)
	d.OwnerID = strings.TrimSpace(d.OwnerID)
	if d.OwnerType == "" {
		d.OwnerType = "user"
	}
	if d.OwnerID == "" {
		d.OwnerID = "anonymous"
	}
	queryText := fmt.Sprintf(`INSERT INTO %s
		(dashboard_id, name, description, owner_type, owner_id, layout_json, is_deleted, created_at, updated_at)
		VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s)`,
		s.names["insights_dashboards"],
		s.placeholder(1), s.placeholder(2), s.placeholder(3), s.placeholder(4), s.placeholder(5),
		s.placeholder(6), s.placeholder(7), s.placeholder(8), s.placeholder(9))
	_, err = s.db.Exec(queryText,
		d.ID, d.Name, d.Description, d.OwnerType, d.OwnerID, jsonText(d.Layout),
		false, now, now)
	if err != nil {
		return Dashboard{}, err
	}
	d.Widgets = []Widget{}
	return d, nil
}

func (s *SQLStore) List(ownerID string) []Dashboard {
	queryText := fmt.Sprintf(`SELECT dashboard_id, name, description, owner_type, owner_id, layout_json, is_deleted, created_at, updated_at
		FROM %s WHERE is_deleted = %s`, s.names["insights_dashboards"], s.falseValue())
	args := []any{}
	if ownerID != "" {
		queryText += fmt.Sprintf(" AND owner_id = %s", s.placeholder(1))
		args = append(args, ownerID)
	}
	rows, err := s.db.Query(queryText, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := []Dashboard{}
	for rows.Next() {
		var d Dashboard
		var description sql.NullString
		var layout sql.NullString
		var deleted bool
		if s.dialect == "sqlite" {
			var createdAt, updatedAt sql.NullString
			if err := rows.Scan(&d.ID, &d.Name, &description, &d.OwnerType, &d.OwnerID, &layout, &deleted, &createdAt, &updatedAt); err != nil {
				continue
			}
			d.CreatedAt = parseSQLiteTime(createdAt)
			d.UpdatedAt = parseSQLiteTime(updatedAt)
		} else {
			if err := rows.Scan(&d.ID, &d.Name, &description, &d.OwnerType, &d.OwnerID, &layout, &deleted, &d.CreatedAt, &d.UpdatedAt); err != nil {
				continue
			}
		}
		d.Description = description.String
		d.Layout = decodeJSON(layout)
		d.IsDeleted = deleted
		result = append(result, d)
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	rows.Close()
	for i := range result {
		result[i].Widgets = s.widgetsForDashboard(result[i].ID)
	}
	return result
}

func (s *SQLStore) Get(id string) (Dashboard, bool) {
	queryText := fmt.Sprintf(`SELECT dashboard_id, name, description, owner_type, owner_id, layout_json, is_deleted, created_at, updated_at
		FROM %s WHERE dashboard_id = %s AND is_deleted = %s`,
		s.names["insights_dashboards"], s.placeholder(1), s.falseValue())
	var d Dashboard
	var description sql.NullString
	var layout sql.NullString
	var deleted bool
	var err error
	if s.dialect == "sqlite" {
		var createdAt, updatedAt sql.NullString
		err = s.db.QueryRow(queryText, id).Scan(
			&d.ID, &d.Name, &description, &d.OwnerType, &d.OwnerID, &layout, &deleted, &createdAt, &updatedAt)
		d.CreatedAt = parseSQLiteTime(createdAt)
		d.UpdatedAt = parseSQLiteTime(updatedAt)
	} else {
		err = s.db.QueryRow(queryText, id).Scan(
			&d.ID, &d.Name, &description, &d.OwnerType, &d.OwnerID, &layout, &deleted, &d.CreatedAt, &d.UpdatedAt)
	}
	if err != nil {
		return Dashboard{}, false
	}
	d.Description = description.String
	d.Layout = decodeJSON(layout)
	d.IsDeleted = deleted
	d.Widgets = s.widgetsForDashboard(id)
	return d, true
}

func (s *SQLStore) Update(id string, update Dashboard) (Dashboard, bool) {
	existing, ok := s.Get(id)
	if !ok {
		return Dashboard{}, false
	}
	if update.OwnerType == "" {
		update.OwnerType = existing.OwnerType
	}
	if update.OwnerID == "" {
		update.OwnerID = existing.OwnerID
	}
	now := time.Now().UTC()
	queryText := fmt.Sprintf(`UPDATE %s SET name=%s, description=%s, layout_json=%s, owner_type=%s, owner_id=%s, updated_at=%s
		WHERE dashboard_id=%s AND is_deleted=%s`,
		s.names["insights_dashboards"],
		s.placeholder(1), s.placeholder(2), s.placeholder(3), s.placeholder(4), s.placeholder(5),
		s.placeholder(6), s.placeholder(7), s.falseValue())
	result, err := s.db.Exec(queryText,
		update.Name, update.Description, jsonText(update.Layout),
		update.OwnerType, update.OwnerID, now, id)
	if err != nil {
		return Dashboard{}, false
	}
	rows, err := result.RowsAffected()
	if err != nil || rows == 0 {
		return Dashboard{}, false
	}
	return s.Get(id)
}

func (s *SQLStore) Delete(id string) bool {
	queryText := fmt.Sprintf(`UPDATE %s SET is_deleted=%s, updated_at=%s
		WHERE dashboard_id=%s AND is_deleted=%s`,
		s.names["insights_dashboards"], s.trueValue(), s.placeholder(1), s.placeholder(2), s.falseValue())
	result, err := s.db.Exec(queryText, time.Now().UTC(), id)
	if err != nil {
		return false
	}
	rows, err := result.RowsAffected()
	return err == nil && rows > 0
}

func (s *SQLStore) AddWidget(dashboardID string, w Widget) (Widget, error) {
	if _, ok := s.Get(dashboardID); !ok {
		return Widget{}, fmt.Errorf("dashboard not found")
	}
	id, err := newID("widget")
	if err != nil {
		return Widget{}, err
	}
	now := time.Now().UTC()
	w.ID = id
	w.DashboardID = dashboardID
	w.CreatedAt = now
	w.UpdatedAt = now
	w.IsDeleted = false
	queryText := fmt.Sprintf(`INSERT INTO %s
		(widget_id, dashboard_id, name, widget_type, source_id, template_id, configuration_json, layout_json, is_deleted, created_at, updated_at)
		VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)`,
		s.names["insights_widgets"],
		s.placeholder(1), s.placeholder(2), s.placeholder(3), s.placeholder(4), s.placeholder(5),
		s.placeholder(6), s.placeholder(7), s.placeholder(8), s.placeholder(9),
		s.placeholder(10), s.placeholder(11))
	_, err = s.db.Exec(queryText,
		w.ID, w.DashboardID, w.Name, w.WidgetType, w.SourceID, w.TemplateID,
		jsonText(w.Configuration), jsonText(w.Layout), false, now, now)
	if err != nil {
		return Widget{}, err
	}
	return w, nil
}

func (s *SQLStore) widgetsForDashboard(dashboardID string) []Widget {
	queryText := fmt.Sprintf(`SELECT widget_id, dashboard_id, name, widget_type, source_id, template_id,
		configuration_json, layout_json, is_deleted, created_at, updated_at
		FROM %s WHERE dashboard_id=%s AND is_deleted=%s`,
		s.names["insights_widgets"], s.placeholder(1), s.falseValue())
	rows, err := s.db.Query(queryText, dashboardID)
	if err != nil {
		return []Widget{}
	}
	defer rows.Close()
	result := []Widget{}
	for rows.Next() {
		var w Widget
		var sourceID, templateID sql.NullString
		var configuration, layout sql.NullString
		var deleted bool
		if s.dialect == "sqlite" {
			var createdAt, updatedAt sql.NullString
			if err := rows.Scan(&w.ID, &w.DashboardID, &w.Name, &w.WidgetType, &sourceID, &templateID,
				&configuration, &layout, &deleted, &createdAt, &updatedAt); err != nil {
				continue
			}
			w.CreatedAt = parseSQLiteTime(createdAt)
			w.UpdatedAt = parseSQLiteTime(updatedAt)
		} else {
			if err := rows.Scan(&w.ID, &w.DashboardID, &w.Name, &w.WidgetType, &sourceID, &templateID,
				&configuration, &layout, &deleted, &w.CreatedAt, &w.UpdatedAt); err != nil {
				continue
			}
		}
		w.SourceID = sourceID.String
		w.TemplateID = templateID.String
		w.Configuration = decodeJSON(configuration)
		w.Layout = decodeJSON(layout)
		w.IsDeleted = deleted
		result = append(result, w)
	}
	return result
}

func (s *SQLStore) falseValue() string {
	if s.dialect == "postgres" || s.dialect == "sqlite" {
		return "FALSE"
	}
	return "0"
}

func (s *SQLStore) trueValue() string {
	if s.dialect == "postgres" || s.dialect == "sqlite" {
		return "TRUE"
	}
	return "1"
}
