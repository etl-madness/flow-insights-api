IF SCHEMA_ID(N'dbo') IS NULL
BEGIN
    EXEC(N'CREATE SCHEMA dbo');
END;
GO

IF OBJECT_ID(N'dbo.insights_sources', N'U') IS NULL
CREATE TABLE dbo.insights_sources (
    source_id NVARCHAR(128) NOT NULL,
    name NVARCHAR(255) NOT NULL,
    source_type NVARCHAR(32) NOT NULL,
    dialect NVARCHAR(32) NULL,
    credential_ref NVARCHAR(512) NULL,
    read_only BIT NOT NULL CONSTRAINT DF_insights_sources_read_only DEFAULT (1),
    timeout_seconds INT NOT NULL CONSTRAINT DF_insights_sources_timeout DEFAULT (30),
    max_rows INT NOT NULL CONSTRAINT DF_insights_sources_max_rows DEFAULT (1000),
    metadata_json NVARCHAR(MAX) NULL,
    is_enabled BIT NOT NULL CONSTRAINT DF_insights_sources_enabled DEFAULT (1),
    created_at DATETIME2 NOT NULL CONSTRAINT DF_insights_sources_created DEFAULT SYSUTCDATETIME(),
    updated_at DATETIME2 NOT NULL CONSTRAINT DF_insights_sources_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_sources PRIMARY KEY (source_id),
    CONSTRAINT CK_insights_sources_type CHECK (source_type IN (N'sql', N'rest', N'autosys', N'telemetry')),
    CONSTRAINT CK_insights_sources_timeout CHECK (timeout_seconds > 0),
    CONSTRAINT CK_insights_sources_max_rows CHECK (max_rows > 0)
);
GO

IF OBJECT_ID(N'dbo.insights_dashboards', N'U') IS NULL
CREATE TABLE dbo.insights_dashboards (
    dashboard_id NVARCHAR(128) NOT NULL,
    name NVARCHAR(255) NOT NULL,
    description NVARCHAR(MAX) NULL,
    owner_type NVARCHAR(16) NOT NULL,
    owner_id NVARCHAR(255) NOT NULL,
    layout_json NVARCHAR(MAX) NULL,
    is_deleted BIT NOT NULL CONSTRAINT DF_insights_dashboards_deleted DEFAULT (0),
    created_at DATETIME2 NOT NULL CONSTRAINT DF_insights_dashboards_created DEFAULT SYSUTCDATETIME(),
    updated_at DATETIME2 NOT NULL CONSTRAINT DF_insights_dashboards_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_dashboards PRIMARY KEY (dashboard_id),
    CONSTRAINT CK_insights_dashboards_owner_type CHECK (owner_type IN (N'user', N'team')),
    CONSTRAINT CK_insights_dashboards_owner_id CHECK (LEN(owner_id) > 0)
);
GO

IF OBJECT_ID(N'dbo.insights_dashboard_sharing', N'U') IS NULL
CREATE TABLE dbo.insights_dashboard_sharing (
    dashboard_id NVARCHAR(128) NOT NULL,
    principal_type NVARCHAR(16) NOT NULL,
    principal_id NVARCHAR(255) NOT NULL,
    permission NVARCHAR(16) NOT NULL,
    created_at DATETIME2 NOT NULL CONSTRAINT DF_insights_sharing_created DEFAULT SYSUTCDATETIME(),
    updated_at DATETIME2 NOT NULL CONSTRAINT DF_insights_sharing_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_dashboard_sharing PRIMARY KEY (dashboard_id, principal_type, principal_id),
    CONSTRAINT FK_insights_sharing_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES dbo.insights_dashboards(dashboard_id),
    CONSTRAINT CK_insights_sharing_principal_type CHECK (principal_type IN (N'user', N'team')),
    CONSTRAINT CK_insights_sharing_permission CHECK (permission IN (N'view', N'edit', N'admin'))
);
GO

IF OBJECT_ID(N'dbo.insights_widgets', N'U') IS NULL
CREATE TABLE dbo.insights_widgets (
    widget_id NVARCHAR(128) NOT NULL,
    dashboard_id NVARCHAR(128) NOT NULL,
    name NVARCHAR(255) NOT NULL,
    widget_type NVARCHAR(32) NOT NULL,
    source_id NVARCHAR(128) NULL,
    template_id NVARCHAR(128) NULL,
    configuration_json NVARCHAR(MAX) NULL,
    layout_json NVARCHAR(MAX) NULL,
    is_deleted BIT NOT NULL CONSTRAINT DF_insights_widgets_deleted DEFAULT (0),
    created_at DATETIME2 NOT NULL CONSTRAINT DF_insights_widgets_created DEFAULT SYSUTCDATETIME(),
    updated_at DATETIME2 NOT NULL CONSTRAINT DF_insights_widgets_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_widgets PRIMARY KEY (widget_id),
    CONSTRAINT FK_insights_widgets_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES dbo.insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_widgets_source FOREIGN KEY (source_id)
        REFERENCES dbo.insights_sources(source_id)
);
GO

IF OBJECT_ID(N'dbo.insights_query_templates', N'U') IS NULL
CREATE TABLE dbo.insights_query_templates (
    template_id NVARCHAR(128) NOT NULL,
    name NVARCHAR(255) NOT NULL,
    source_id NVARCHAR(128) NOT NULL,
    dialect NVARCHAR(32) NULL,
    query_text NVARCHAR(MAX) NOT NULL,
    parameter_schema_json NVARCHAR(MAX) NULL,
    result_schema_json NVARCHAR(MAX) NULL,
    version INT NOT NULL CONSTRAINT DF_insights_templates_version DEFAULT (1),
    is_enabled BIT NOT NULL CONSTRAINT DF_insights_templates_enabled DEFAULT (1),
    created_at DATETIME2 NOT NULL CONSTRAINT DF_insights_templates_created DEFAULT SYSUTCDATETIME(),
    updated_at DATETIME2 NOT NULL CONSTRAINT DF_insights_templates_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_query_templates PRIMARY KEY (template_id),
    CONSTRAINT UQ_insights_query_templates_name_version UNIQUE (name, version),
    CONSTRAINT FK_insights_templates_source FOREIGN KEY (source_id)
        REFERENCES dbo.insights_sources(source_id),
    CONSTRAINT CK_insights_templates_version CHECK (version > 0)
);
GO

IF OBJECT_ID(N'dbo.insights_refresh_history', N'U') IS NULL
CREATE TABLE dbo.insights_refresh_history (
    refresh_id NVARCHAR(128) NOT NULL,
    dashboard_id NVARCHAR(128) NULL,
    widget_id NVARCHAR(128) NULL,
    source_id NVARCHAR(128) NOT NULL,
    operation_id NVARCHAR(128) NULL,
    started_at DATETIME2 NOT NULL,
    finished_at DATETIME2 NULL,
    row_count BIGINT NOT NULL CONSTRAINT DF_insights_refresh_rows DEFAULT (0),
    truncated BIT NOT NULL CONSTRAINT DF_insights_refresh_truncated DEFAULT (0),
    source_status NVARCHAR(32) NULL,
    http_status INT NULL,
    error_category NVARCHAR(64) NULL,
    CONSTRAINT PK_insights_refresh_history PRIMARY KEY (refresh_id),
    CONSTRAINT FK_insights_refresh_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES dbo.insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_refresh_widget FOREIGN KEY (widget_id)
        REFERENCES dbo.insights_widgets(widget_id),
    CONSTRAINT FK_insights_refresh_source FOREIGN KEY (source_id)
        REFERENCES dbo.insights_sources(source_id),
    CONSTRAINT CK_insights_refresh_row_count CHECK (row_count >= 0)
);
GO

IF OBJECT_ID(N'dbo.insights_audit_events', N'U') IS NULL
CREATE TABLE dbo.insights_audit_events (
    event_id NVARCHAR(128) NOT NULL,
    occurred_at DATETIME2 NOT NULL CONSTRAINT DF_insights_audit_occurred DEFAULT SYSUTCDATETIME(),
    auth_identity NVARCHAR(255) NULL,
    effective_permissions NVARCHAR(MAX) NULL,
    source_id NVARCHAR(128) NULL,
    operation_id NVARCHAR(128) NULL,
    dashboard_id NVARCHAR(128) NULL,
    widget_id NVARCHAR(128) NULL,
    started_at DATETIME2 NULL,
    finished_at DATETIME2 NULL,
    duration_ms BIGINT NULL,
    row_count BIGINT NULL,
    truncated BIT NOT NULL CONSTRAINT DF_insights_audit_truncated DEFAULT (0),
    http_status INT NULL,
    source_status NVARCHAR(32) NULL,
    error_category NVARCHAR(64) NULL,
    CONSTRAINT PK_insights_audit_events PRIMARY KEY (event_id),
    CONSTRAINT FK_insights_audit_source FOREIGN KEY (source_id)
        REFERENCES dbo.insights_sources(source_id),
    CONSTRAINT FK_insights_audit_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES dbo.insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_audit_widget FOREIGN KEY (widget_id)
        REFERENCES dbo.insights_widgets(widget_id),
    CONSTRAINT CK_insights_audit_duration CHECK (duration_ms IS NULL OR duration_ms >= 0),
    CONSTRAINT CK_insights_audit_rows CHECK (row_count IS NULL OR row_count >= 0)
);
GO

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_dashboards_owner_updated' AND object_id = OBJECT_ID(N'dbo.insights_dashboards'))
CREATE INDEX IX_insights_dashboards_owner_updated ON dbo.insights_dashboards(owner_type, owner_id, updated_at);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_widgets_dashboard' AND object_id = OBJECT_ID(N'dbo.insights_widgets'))
CREATE INDEX IX_insights_widgets_dashboard ON dbo.insights_widgets(dashboard_id, is_deleted);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_templates_source_enabled' AND object_id = OBJECT_ID(N'dbo.insights_query_templates'))
CREATE INDEX IX_insights_templates_source_enabled ON dbo.insights_query_templates(source_id, is_enabled);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_refresh_source_started' AND object_id = OBJECT_ID(N'dbo.insights_refresh_history'))
CREATE INDEX IX_insights_refresh_source_started ON dbo.insights_refresh_history(source_id, started_at DESC);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_audit_occurred' AND object_id = OBJECT_ID(N'dbo.insights_audit_events'))
CREATE INDEX IX_insights_audit_occurred ON dbo.insights_audit_events(occurred_at DESC);
GO
