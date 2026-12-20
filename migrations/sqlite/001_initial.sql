CREATE TABLE IF NOT EXISTS insights_sources (
    source_id TEXT PRIMARY KEY, name TEXT NOT NULL, source_type TEXT NOT NULL,
    dialect TEXT, credential_ref TEXT, read_only INTEGER NOT NULL DEFAULT 1,
    timeout_seconds INTEGER NOT NULL DEFAULT 30, max_rows INTEGER NOT NULL DEFAULT 1000,
    metadata_json TEXT, is_enabled INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS insights_dashboards (
    dashboard_id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT,
    owner_type TEXT NOT NULL, owner_id TEXT NOT NULL, layout_json TEXT,
    is_deleted INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS insights_dashboard_sharing (
    dashboard_id TEXT NOT NULL, principal_type TEXT NOT NULL, principal_id TEXT NOT NULL,
    permission TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
    PRIMARY KEY (dashboard_id, principal_type, principal_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id)
);

CREATE TABLE IF NOT EXISTS insights_widgets (
    widget_id TEXT PRIMARY KEY, dashboard_id TEXT NOT NULL, name TEXT NOT NULL,
    widget_type TEXT NOT NULL, source_id TEXT, template_id TEXT,
    configuration_json TEXT, layout_json TEXT, is_deleted INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE IF NOT EXISTS insights_query_templates (
    template_id TEXT PRIMARY KEY, name TEXT NOT NULL, source_id TEXT NOT NULL,
    dialect TEXT, query_text TEXT NOT NULL, parameter_schema_json TEXT,
    result_schema_json TEXT, version INTEGER NOT NULL DEFAULT 1,
    is_enabled INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
    UNIQUE (name, version),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE IF NOT EXISTS insights_refresh_history (
    refresh_id TEXT PRIMARY KEY, dashboard_id TEXT, widget_id TEXT, source_id TEXT NOT NULL,
    operation_id TEXT, started_at TEXT NOT NULL, finished_at TEXT,
    row_count INTEGER NOT NULL DEFAULT 0, truncated INTEGER NOT NULL DEFAULT 0,
    source_status TEXT, http_status INTEGER, error_category TEXT,
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE IF NOT EXISTS insights_audit_events (
    event_id TEXT PRIMARY KEY, occurred_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    auth_identity TEXT, effective_permissions TEXT, source_id TEXT, operation_id TEXT,
    dashboard_id TEXT, widget_id TEXT, started_at TEXT, finished_at TEXT,
    duration_ms INTEGER, row_count INTEGER, truncated INTEGER NOT NULL DEFAULT 0,
    http_status INTEGER, source_status TEXT, error_category TEXT,
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id)
);

CREATE INDEX IF NOT EXISTS IX_insights_dashboards_owner_updated ON insights_dashboards(owner_type, owner_id, updated_at);
CREATE INDEX IF NOT EXISTS IX_insights_widgets_dashboard ON insights_widgets(dashboard_id, is_deleted);
CREATE INDEX IF NOT EXISTS IX_insights_templates_source_enabled ON insights_query_templates(source_id, is_enabled);
CREATE INDEX IF NOT EXISTS IX_insights_refresh_source_started ON insights_refresh_history(source_id, started_at DESC);
CREATE INDEX IF NOT EXISTS IX_insights_audit_occurred ON insights_audit_events(occurred_at DESC);
