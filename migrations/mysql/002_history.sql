CREATE TABLE IF NOT EXISTS insights_refresh_history (
    refresh_id VARCHAR(128) PRIMARY KEY, dashboard_id VARCHAR(128), widget_id VARCHAR(128),
    source_id VARCHAR(128) NOT NULL, operation_id VARCHAR(128),
    started_at DATETIME NOT NULL, finished_at DATETIME, row_count BIGINT NOT NULL DEFAULT 0,
    truncated BOOLEAN NOT NULL DEFAULT FALSE, source_status VARCHAR(32),
    http_status INT, error_category VARCHAR(64),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id),
    INDEX IX_insights_refresh_source_started(source_id, started_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_audit_events (
    event_id VARCHAR(128) PRIMARY KEY, occurred_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    auth_identity VARCHAR(255), effective_permissions LONGTEXT, source_id VARCHAR(128),
    operation_id VARCHAR(128), dashboard_id VARCHAR(128), widget_id VARCHAR(128),
    started_at DATETIME, finished_at DATETIME, duration_ms BIGINT, row_count BIGINT,
    truncated BOOLEAN NOT NULL DEFAULT FALSE, http_status INT,
    source_status VARCHAR(32), error_category VARCHAR(64),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id),
    INDEX IX_insights_audit_occurred(occurred_at)
) ENGINE=InnoDB;
