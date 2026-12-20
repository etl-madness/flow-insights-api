CREATE SCHEMA IF NOT EXISTS dbo;

CREATE TABLE IF NOT EXISTS dbo.insights_sources (
    source_id VARCHAR(128) PRIMARY KEY, name VARCHAR(255) NOT NULL,
    source_type VARCHAR(32) NOT NULL, dialect VARCHAR(32),
    credential_ref VARCHAR(512), read_only BOOLEAN NOT NULL DEFAULT TRUE,
    timeout_seconds INTEGER NOT NULL DEFAULT 30, max_rows INTEGER NOT NULL DEFAULT 1000,
    metadata_json JSONB, is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS dbo.insights_dashboards (
    dashboard_id VARCHAR(128) PRIMARY KEY, name VARCHAR(255) NOT NULL,
    description TEXT, owner_type VARCHAR(16) NOT NULL, owner_id VARCHAR(255) NOT NULL,
    layout_json JSONB, is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS dbo.insights_dashboard_sharing (
    dashboard_id VARCHAR(128) NOT NULL REFERENCES dbo.insights_dashboards(dashboard_id),
    principal_type VARCHAR(16) NOT NULL, principal_id VARCHAR(255) NOT NULL,
    permission VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (dashboard_id, principal_type, principal_id)
);

CREATE TABLE IF NOT EXISTS dbo.insights_widgets (
    widget_id VARCHAR(128) PRIMARY KEY, dashboard_id VARCHAR(128) NOT NULL REFERENCES dbo.insights_dashboards(dashboard_id),
    name VARCHAR(255) NOT NULL, widget_type VARCHAR(32) NOT NULL,
    source_id VARCHAR(128) REFERENCES dbo.insights_sources(source_id), template_id VARCHAR(128),
    configuration_json JSONB, layout_json JSONB, is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS dbo.insights_query_templates (
    template_id VARCHAR(128) PRIMARY KEY, name VARCHAR(255) NOT NULL,
    source_id VARCHAR(128) NOT NULL REFERENCES dbo.insights_sources(source_id),
    dialect VARCHAR(32), query_text TEXT NOT NULL, parameter_schema_json JSONB,
    result_schema_json JSONB, version INTEGER NOT NULL DEFAULT 1,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (name, version)
);

CREATE TABLE IF NOT EXISTS dbo.insights_refresh_history (
    refresh_id VARCHAR(128) PRIMARY KEY,
    dashboard_id VARCHAR(128) REFERENCES dbo.insights_dashboards(dashboard_id),
    widget_id VARCHAR(128) REFERENCES dbo.insights_widgets(widget_id),
    source_id VARCHAR(128) NOT NULL REFERENCES dbo.insights_sources(source_id),
    operation_id VARCHAR(128), started_at TIMESTAMPTZ NOT NULL, finished_at TIMESTAMPTZ,
    row_count BIGINT NOT NULL DEFAULT 0, truncated BOOLEAN NOT NULL DEFAULT FALSE,
    source_status VARCHAR(32), http_status INTEGER, error_category VARCHAR(64)
);

CREATE TABLE IF NOT EXISTS dbo.insights_audit_events (
    event_id VARCHAR(128) PRIMARY KEY, occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    auth_identity VARCHAR(255), effective_permissions JSONB,
    source_id VARCHAR(128) REFERENCES dbo.insights_sources(source_id),
    operation_id VARCHAR(128),
    dashboard_id VARCHAR(128) REFERENCES dbo.insights_dashboards(dashboard_id),
    widget_id VARCHAR(128) REFERENCES dbo.insights_widgets(widget_id),
    started_at TIMESTAMPTZ, finished_at TIMESTAMPTZ,
    duration_ms BIGINT, row_count BIGINT, truncated BOOLEAN NOT NULL DEFAULT FALSE,
    http_status INTEGER, source_status VARCHAR(32), error_category VARCHAR(64)
);

CREATE INDEX IF NOT EXISTS IX_insights_dashboards_owner_updated ON dbo.insights_dashboards(owner_type, owner_id, updated_at);
CREATE INDEX IF NOT EXISTS IX_insights_widgets_dashboard ON dbo.insights_widgets(dashboard_id, is_deleted);
CREATE INDEX IF NOT EXISTS IX_insights_templates_source_enabled ON dbo.insights_query_templates(source_id, is_enabled);
CREATE INDEX IF NOT EXISTS IX_insights_refresh_source_started ON dbo.insights_refresh_history(source_id, started_at DESC);
CREATE INDEX IF NOT EXISTS IX_insights_audit_occurred ON dbo.insights_audit_events(occurred_at DESC);
