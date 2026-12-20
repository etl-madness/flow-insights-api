CREATE TABLE insights_sources (
    source_id VARCHAR2(128) PRIMARY KEY, name VARCHAR2(255) NOT NULL,
    source_type VARCHAR2(32) NOT NULL, dialect VARCHAR2(32),
    credential_ref VARCHAR2(512), read_only NUMBER(1) DEFAULT 1 NOT NULL,
    timeout_seconds NUMBER(10) DEFAULT 30 NOT NULL, max_rows NUMBER(10) DEFAULT 1000 NOT NULL,
    metadata_json CLOB, is_enabled NUMBER(1) DEFAULT 1 NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL
);

CREATE TABLE insights_dashboards (
    dashboard_id VARCHAR2(128) PRIMARY KEY, name VARCHAR2(255) NOT NULL,
    description CLOB, owner_type VARCHAR2(16) NOT NULL, owner_id VARCHAR2(255) NOT NULL,
    layout_json CLOB, is_deleted NUMBER(1) DEFAULT 0 NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL
);

CREATE TABLE insights_dashboard_sharing (
    dashboard_id VARCHAR2(128) NOT NULL,
    principal_type VARCHAR2(16) NOT NULL, principal_id VARCHAR2(255) NOT NULL,
    permission VARCHAR2(16) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    PRIMARY KEY (dashboard_id, principal_type, principal_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id)
);

CREATE TABLE insights_widgets (
    widget_id VARCHAR2(128) PRIMARY KEY, dashboard_id VARCHAR2(128) NOT NULL,
    name VARCHAR2(255) NOT NULL, widget_type VARCHAR2(32) NOT NULL,
    source_id VARCHAR2(128), template_id VARCHAR2(128), configuration_json CLOB,
    layout_json CLOB, is_deleted NUMBER(1) DEFAULT 0 NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE insights_query_templates (
    template_id VARCHAR2(128) PRIMARY KEY, name VARCHAR2(255) NOT NULL,
    source_id VARCHAR2(128) NOT NULL, dialect VARCHAR2(32), query_text CLOB NOT NULL,
    parameter_schema_json CLOB, result_schema_json CLOB,
    version NUMBER(10) DEFAULT 1 NOT NULL, is_enabled NUMBER(1) DEFAULT 1 NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    UNIQUE (name, version),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE insights_refresh_history (
    refresh_id VARCHAR2(128) PRIMARY KEY, dashboard_id VARCHAR2(128),
    widget_id VARCHAR2(128), source_id VARCHAR2(128) NOT NULL, operation_id VARCHAR2(128),
    started_at TIMESTAMP WITH TIME ZONE NOT NULL, finished_at TIMESTAMP WITH TIME ZONE,
    row_count NUMBER(19) DEFAULT 0 NOT NULL, truncated NUMBER(1) DEFAULT 0 NOT NULL,
    source_status VARCHAR2(32), http_status NUMBER(10), error_category VARCHAR2(64),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE insights_audit_events (
    event_id VARCHAR2(128) PRIMARY KEY, occurred_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    auth_identity VARCHAR2(255), effective_permissions CLOB, source_id VARCHAR2(128),
    operation_id VARCHAR2(128), dashboard_id VARCHAR2(128), widget_id VARCHAR2(128),
    started_at TIMESTAMP WITH TIME ZONE, finished_at TIMESTAMP WITH TIME ZONE,
    duration_ms NUMBER(19), row_count NUMBER(19), truncated NUMBER(1) DEFAULT 0 NOT NULL,
    http_status NUMBER(10), source_status VARCHAR2(32), error_category VARCHAR2(64),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id)
);
