CREATE TABLE IF NOT EXISTS insights_sources (
    source_id VARCHAR(128) PRIMARY KEY, name VARCHAR(255) NOT NULL,
    source_type VARCHAR(32) NOT NULL, dialect VARCHAR(32), credential_ref VARCHAR(512),
    read_only BOOLEAN NOT NULL DEFAULT TRUE, timeout_seconds INT NOT NULL DEFAULT 30,
    max_rows INT NOT NULL DEFAULT 1000, metadata_json LONGTEXT,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_dashboards (
    dashboard_id VARCHAR(128) PRIMARY KEY, name VARCHAR(255) NOT NULL, description LONGTEXT,
    owner_type VARCHAR(16) NOT NULL, owner_id VARCHAR(255) NOT NULL, layout_json LONGTEXT,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX IX_insights_dashboards_owner_updated(owner_type, owner_id, updated_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_dashboard_sharing (
    dashboard_id VARCHAR(128) NOT NULL, principal_type VARCHAR(16) NOT NULL,
    principal_id VARCHAR(255) NOT NULL, permission VARCHAR(16) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (dashboard_id, principal_type, principal_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_widgets (
    widget_id VARCHAR(128) PRIMARY KEY, dashboard_id VARCHAR(128) NOT NULL,
    name VARCHAR(255) NOT NULL, widget_type VARCHAR(32) NOT NULL,
    source_id VARCHAR(128), template_id VARCHAR(128), configuration_json LONGTEXT,
    layout_json LONGTEXT, is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id),
    INDEX IX_insights_widgets_dashboard(dashboard_id, is_deleted)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_query_templates (
    template_id VARCHAR(128) PRIMARY KEY, name VARCHAR(255) NOT NULL,
    source_id VARCHAR(128) NOT NULL, dialect VARCHAR(32), query_text LONGTEXT NOT NULL,
    parameter_schema_json LONGTEXT, result_schema_json LONGTEXT,
    version INT NOT NULL DEFAULT 1, is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY UQ_insights_query_templates_name_version(name, version),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id),
    INDEX IX_insights_templates_source_enabled(source_id, is_enabled)
) ENGINE=InnoDB;
