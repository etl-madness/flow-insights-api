# flow-insights-api Database Schema Reference

This document is the human-readable source of truth for reporting database schema changes.
Update it whenever a migration, table, column, index, constraint, view, or compatibility mapping changes.

## Database support

The reporting database implementation is SQL Server/Azure SQL-first:

| Priority | Canonical dialect | FlowAPI aliases | Initial use |
|---:|---|---|---|
| 1 | `sqlserver` | `mssql`, `azuresql` | Primary design, DDL, integration, and release target |
| 2 | `postgres` | `postgresql`, `pgx`, `pq` | Required cross-platform target |
| 3 | `mysql` | `mariadb` | Required cross-platform target |
| 4 | `sqlite` | `sqlite3` | Local, development, and disposable test target |
| 5 | `oracle` | `ora`, `godror` | Enterprise compatibility target |

Use canonical dialect names in application configuration and preserve FlowAPI-compatible DSN formats.
SQL Server/Azure SQL DDL is the primary reference. Implementations for the other dialects must represent
the same logical constraints and lifecycle.

## Schema location

The reporting database should use a separate reporting database or a dedicated reporting schema when
supported by the deployment. Source credentials must not be stored in these tables.

The schema and table names support the same override model as FlowAPI:

- `DefaultSchema` and `DefaultTable*` package variables can be overridden with Go linker flags.
- `-tables-config <path>` and `FLOW_INSIGHTS_TABLES_CONFIG` can load a JSON or YAML override file.
- Omitted fields inherit build-time defaults.
- Explicit `"schema": ""` removes the default schema prefix.
- Schema and table names are limited to validated SQL identifiers.
- SQLite strips schema prefixes; MySQL/MariaDB strips `dbo.` but preserves explicit custom prefixes.

Runtime configuration keys:

```json
{
  "schema": "reporting",
  "insights_sources": "source_registry",
  "insights_dashboards": "reporting_dashboards",
  "insights_dashboard_sharing": "reporting_dashboard_sharing",
  "insights_widgets": "reporting_widgets",
  "insights_query_templates": "reporting_templates",
  "insights_refresh_history": "reporting_refresh_history",
  "insights_audit_events": "reporting_audit_events"
}
```

Recommended migration layout:

```text
migrations/
  sqlserver/
  postgres/
  mysql/
  sqlite/
  oracle/
  README.md
```

Migration files must use ordered, immutable names. Never rewrite an applied migration; add a correction
migration instead.

## Initial tables

### `insights_sources`

Stores source registry metadata. Credentials are referenced by secret-provider key or deployment
configuration, never stored in this table.

Required logical fields:

| Field | SQL Server type | Purpose |
|---|---|---|
| `source_id` | `NVARCHAR(128)` | Stable unique source identifier |
| `name` | `NVARCHAR(255)` | Display name |
| `source_type` | `NVARCHAR(32)` | SQL, REST, AutoSys, or telemetry |
| `dialect` | `NVARCHAR(32)` | Canonical source dialect, when applicable |
| `credential_ref` | `NVARCHAR(512)` | Secret-provider reference only |
| `read_only` | `BIT` | Source read-only capability |
| `timeout_seconds` | `INT` | Source-specific timeout |
| `max_rows` | `INT` | Maximum returned rows |
| `metadata_json` | `NVARCHAR(MAX)` | Non-secret source metadata |
| `is_enabled` | `BIT` | Registry enablement state |
| `created_at` | `DATETIME2` | UTC creation timestamp |
| `updated_at` | `DATETIME2` | UTC update timestamp |

### `insights_dashboards`

Stores dashboard metadata and ownership.

Required logical fields:

| Field | SQL Server type | Purpose |
|---|---|---|
| `dashboard_id` | `NVARCHAR(128)` | Stable unique dashboard identifier |
| `name` | `NVARCHAR(255)` | Display name |
| `description` | `NVARCHAR(MAX)` | Optional description |
| `owner_type` | `NVARCHAR(16)` | `user` or `team` |
| `owner_id` | `NVARCHAR(255)` | User or team identity |
| `layout_json` | `NVARCHAR(MAX)` | Dashboard layout |
| `is_deleted` | `BIT` | Soft-delete marker |
| `created_at` | `DATETIME2` | UTC creation timestamp |
| `updated_at` | `DATETIME2` | UTC update timestamp |

Optional sharing is represented by an explicit dashboard sharing table or sharing scope migration rather
than by embedding authorization state into `layout_json`.

### `insights_widgets`

Stores widget configuration and layout.

Required logical fields:

| Field | SQL Server type | Purpose |
|---|---|---|
| `widget_id` | `NVARCHAR(128)` | Stable unique widget identifier |
| `dashboard_id` | `NVARCHAR(128)` | Parent dashboard |
| `name` | `NVARCHAR(255)` | Display name |
| `widget_type` | `NVARCHAR(32)` | KPI, table, chart, gauge, or later widget type |
| `source_id` | `NVARCHAR(128)` | Optional configured source |
| `template_id` | `NVARCHAR(128)` | Optional approved query template |
| `configuration_json` | `NVARCHAR(MAX)` | Widget column and refresh configuration |
| `layout_json` | `NVARCHAR(MAX)` | Widget layout |
| `is_deleted` | `BIT` | Soft-delete marker |
| `created_at` | `DATETIME2` | UTC creation timestamp |
| `updated_at` | `DATETIME2` | UTC update timestamp |

### `insights_query_templates`

Stores approved, versioned, parameterized queries.

Required logical fields:

| Field | SQL Server type | Purpose |
|---|---|---|
| `template_id` | `NVARCHAR(128)` | Stable unique template identifier |
| `name` | `NVARCHAR(255)` | Display name |
| `source_id` | `NVARCHAR(128)` | Source used by the template |
| `dialect` | `NVARCHAR(32)` | Template dialect |
| `query_text` | `NVARCHAR(MAX)` | Parameterized query or approved operation reference |
| `parameter_schema_json` | `NVARCHAR(MAX)` | Parameter names, types, and constraints |
| `result_schema_json` | `NVARCHAR(MAX)` | Optional normalized result mapping |
| `version` | `INT` | Template version |
| `is_enabled` | `BIT` | Template enablement state |
| `created_at` | `DATETIME2` | UTC creation timestamp |
| `updated_at` | `DATETIME2` | UTC update timestamp |

### `insights_refresh_history`

Tracks dashboard and widget refreshes. Do not store raw credentials or result payloads.

Required logical fields:

| Field | SQL Server type | Purpose |
|---|---|---|
| `refresh_id` | `NVARCHAR(128)` | Stable refresh identifier |
| `dashboard_id` | `NVARCHAR(128)` | Optional dashboard identifier |
| `widget_id` | `NVARCHAR(128)` | Optional widget identifier |
| `source_id` | `NVARCHAR(128)` | Source identifier |
| `operation_id` | `NVARCHAR(128)` | Operation or template identifier |
| `started_at` | `DATETIME2` | UTC start timestamp |
| `finished_at` | `DATETIME2` | UTC finish timestamp |
| `row_count` | `BIGINT` | Returned row count |
| `truncated` | `BIT` | Result truncation state |
| `source_status` | `NVARCHAR(32)` | Healthy, degraded, stale, or unavailable |
| `http_status` | `INT` | HTTP status |
| `error_category` | `NVARCHAR(64)` | Redacted error category |

### `insights_audit_events`

Stores reporting audit events. Raw queries may be stored only when a separate approved retention policy
permits it and sensitive values are excluded.

Required logical fields:

| Field | SQL Server type | Purpose |
|---|---|---|
| `event_id` | `NVARCHAR(128)` | Stable event identifier |
| `occurred_at` | `DATETIME2` | UTC occurrence timestamp |
| `auth_identity` | `NVARCHAR(255)` | Authenticated reporting identity |
| `effective_permissions` | `NVARCHAR(MAX)` | Effective reporting permissions |
| `source_id` | `NVARCHAR(128)` | Optional source identifier |
| `operation_id` | `NVARCHAR(128)` | Optional operation or template identifier |
| `dashboard_id` | `NVARCHAR(128)` | Optional dashboard identifier |
| `widget_id` | `NVARCHAR(128)` | Optional widget identifier |
| `started_at` | `DATETIME2` | UTC operation start |
| `finished_at` | `DATETIME2` | UTC operation finish |
| `duration_ms` | `BIGINT` | Operation duration |
| `row_count` | `BIGINT` | Returned row count |
| `truncated` | `BIT` | Result truncation state |
| `http_status` | `INT` | HTTP status |
| `source_status` | `NVARCHAR(32)` | Source health status |
| `error_category` | `NVARCHAR(64)` | Redacted error category |

## SQL Server/Azure SQL initial DDL

The following statements are the canonical migration `001_initial.sql` for SQL Server/Azure SQL.
The default reporting schema is `dbo`. Replace `dbo` with another configured reporting schema and replace each `insights_*` name with its
`-tables-config` or linker-flag override before execution.

```sql
IF SCHEMA_ID(N'dbo') IS NULL
BEGIN
    EXEC(N'CREATE SCHEMA dbo');
END;
GO

IF OBJECT_ID(N'dbo.insights_sources', N'U') IS NULL
CREATE TABLE dbo.insights_sources (
    source_id       NVARCHAR(128)  NOT NULL,
    name            NVARCHAR(255)  NOT NULL,
    source_type     NVARCHAR(32)   NOT NULL,
    dialect         NVARCHAR(32)   NULL,
    credential_ref  NVARCHAR(512)  NULL,
    read_only       BIT            NOT NULL CONSTRAINT DF_insights_sources_read_only DEFAULT (1),
    timeout_seconds INT            NOT NULL CONSTRAINT DF_insights_sources_timeout DEFAULT (30),
    max_rows        INT            NOT NULL CONSTRAINT DF_insights_sources_max_rows DEFAULT (1000),
    metadata_json   NVARCHAR(MAX)  NULL,
    is_enabled      BIT            NOT NULL CONSTRAINT DF_insights_sources_enabled DEFAULT (1),
    created_at      DATETIME2      NOT NULL CONSTRAINT DF_insights_sources_created DEFAULT SYSUTCDATETIME(),
    updated_at      DATETIME2      NOT NULL CONSTRAINT DF_insights_sources_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_sources PRIMARY KEY (source_id),
    CONSTRAINT CK_insights_sources_type CHECK (source_type IN (N'sql', N'rest', N'autosys', N'telemetry')),
    CONSTRAINT CK_insights_sources_timeout CHECK (timeout_seconds > 0),
    CONSTRAINT CK_insights_sources_max_rows CHECK (max_rows > 0)
);
GO

IF OBJECT_ID(N'dbo.insights_dashboards', N'U') IS NULL
CREATE TABLE dbo.insights_dashboards (
    dashboard_id NVARCHAR(128) NOT NULL,
    name         NVARCHAR(255) NOT NULL,
    description  NVARCHAR(MAX) NULL,
    owner_type   NVARCHAR(16)  NOT NULL,
    owner_id     NVARCHAR(255) NOT NULL,
    layout_json  NVARCHAR(MAX) NULL,
    is_deleted   BIT           NOT NULL CONSTRAINT DF_insights_dashboards_deleted DEFAULT (0),
    created_at   DATETIME2     NOT NULL CONSTRAINT DF_insights_dashboards_created DEFAULT SYSUTCDATETIME(),
    updated_at   DATETIME2     NOT NULL CONSTRAINT DF_insights_dashboards_updated DEFAULT SYSUTCDATETIME(),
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
    permission   NVARCHAR(16)  NOT NULL,
    created_at   DATETIME2     NOT NULL CONSTRAINT DF_insights_sharing_created DEFAULT SYSUTCDATETIME(),
    updated_at   DATETIME2     NOT NULL CONSTRAINT DF_insights_sharing_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_dashboard_sharing PRIMARY KEY (dashboard_id, principal_type, principal_id),
    CONSTRAINT FK_insights_sharing_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES dbo.insights_dashboards(dashboard_id),
    CONSTRAINT CK_insights_sharing_principal_type CHECK (principal_type IN (N'user', N'team')),
    CONSTRAINT CK_insights_sharing_permission CHECK (permission IN (N'view', N'edit', N'admin'))
);
GO

IF OBJECT_ID(N'dbo.insights_widgets', N'U') IS NULL
CREATE TABLE dbo.insights_widgets (
    widget_id          NVARCHAR(128) NOT NULL,
    dashboard_id       NVARCHAR(128) NOT NULL,
    name               NVARCHAR(255) NOT NULL,
    widget_type        NVARCHAR(32)  NOT NULL,
    source_id          NVARCHAR(128) NULL,
    template_id        NVARCHAR(128) NULL,
    configuration_json NVARCHAR(MAX) NULL,
    layout_json        NVARCHAR(MAX) NULL,
    is_deleted         BIT           NOT NULL CONSTRAINT DF_insights_widgets_deleted DEFAULT (0),
    created_at         DATETIME2     NOT NULL CONSTRAINT DF_insights_widgets_created DEFAULT SYSUTCDATETIME(),
    updated_at         DATETIME2     NOT NULL CONSTRAINT DF_insights_widgets_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_widgets PRIMARY KEY (widget_id),
    CONSTRAINT FK_insights_widgets_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES dbo.insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_widgets_source FOREIGN KEY (source_id)
        REFERENCES dbo.insights_sources(source_id)
);
GO

IF OBJECT_ID(N'dbo.insights_query_templates', N'U') IS NULL
CREATE TABLE dbo.insights_query_templates (
    template_id          NVARCHAR(128) NOT NULL,
    name                 NVARCHAR(255) NOT NULL,
    source_id            NVARCHAR(128) NOT NULL,
    dialect              NVARCHAR(32)  NULL,
    query_text           NVARCHAR(MAX) NOT NULL,
    parameter_schema_json NVARCHAR(MAX) NULL,
    result_schema_json   NVARCHAR(MAX) NULL,
    version              INT           NOT NULL CONSTRAINT DF_insights_templates_version DEFAULT (1),
    is_enabled           BIT           NOT NULL CONSTRAINT DF_insights_templates_enabled DEFAULT (1),
    created_at           DATETIME2     NOT NULL CONSTRAINT DF_insights_templates_created DEFAULT SYSUTCDATETIME(),
    updated_at           DATETIME2     NOT NULL CONSTRAINT DF_insights_templates_updated DEFAULT SYSUTCDATETIME(),
    CONSTRAINT PK_insights_query_templates PRIMARY KEY (template_id),
    CONSTRAINT UQ_insights_query_templates_name_version UNIQUE (name, version),
    CONSTRAINT FK_insights_templates_source FOREIGN KEY (source_id)
        REFERENCES dbo.insights_sources(source_id),
    CONSTRAINT CK_insights_templates_version CHECK (version > 0)
);
GO

IF OBJECT_ID(N'dbo.insights_refresh_history', N'U') IS NULL
CREATE TABLE dbo.insights_refresh_history (
    refresh_id     NVARCHAR(128) NOT NULL,
    dashboard_id   NVARCHAR(128) NULL,
    widget_id      NVARCHAR(128) NULL,
    source_id      NVARCHAR(128) NOT NULL,
    operation_id   NVARCHAR(128) NULL,
    started_at     DATETIME2     NOT NULL,
    finished_at    DATETIME2     NULL,
    row_count      BIGINT        NOT NULL CONSTRAINT DF_insights_refresh_rows DEFAULT (0),
    truncated      BIT           NOT NULL CONSTRAINT DF_insights_refresh_truncated DEFAULT (0),
    source_status  NVARCHAR(32)  NULL,
    http_status    INT           NULL,
    error_category NVARCHAR(64)  NULL,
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
    event_id             NVARCHAR(128) NOT NULL,
    occurred_at          DATETIME2     NOT NULL CONSTRAINT DF_insights_audit_occurred DEFAULT SYSUTCDATETIME(),
    auth_identity        NVARCHAR(255) NULL,
    effective_permissions NVARCHAR(MAX) NULL,
    source_id            NVARCHAR(128) NULL,
    operation_id         NVARCHAR(128) NULL,
    dashboard_id         NVARCHAR(128) NULL,
    widget_id            NVARCHAR(128) NULL,
    started_at           DATETIME2     NULL,
    finished_at          DATETIME2     NULL,
    duration_ms          BIGINT        NULL,
    row_count            BIGINT        NULL,
    truncated            BIT           NOT NULL CONSTRAINT DF_insights_audit_truncated DEFAULT (0),
    http_status          INT           NULL,
    source_status        NVARCHAR(32)  NULL,
    error_category       NVARCHAR(64)  NULL,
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
CREATE INDEX IX_insights_dashboards_owner_updated
    ON dbo.insights_dashboards(owner_type, owner_id, updated_at);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_widgets_dashboard' AND object_id = OBJECT_ID(N'dbo.insights_widgets'))
CREATE INDEX IX_insights_widgets_dashboard
    ON dbo.insights_widgets(dashboard_id, is_deleted);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_templates_source_enabled' AND object_id = OBJECT_ID(N'dbo.insights_query_templates'))
CREATE INDEX IX_insights_templates_source_enabled
    ON dbo.insights_query_templates(source_id, is_enabled);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_refresh_source_started' AND object_id = OBJECT_ID(N'dbo.insights_refresh_history'))
CREATE INDEX IX_insights_refresh_source_started
    ON dbo.insights_refresh_history(source_id, started_at DESC);

IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'IX_insights_audit_occurred' AND object_id = OBJECT_ID(N'dbo.insights_audit_events'))
CREATE INDEX IX_insights_audit_occurred
    ON dbo.insights_audit_events(occurred_at DESC);
GO
```

## PostgreSQL initial DDL

```sql
CREATE SCHEMA IF NOT EXISTS reporting;

CREATE TABLE IF NOT EXISTS reporting.insights_sources (
    source_id VARCHAR(128) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    source_type VARCHAR(32) NOT NULL CHECK (source_type IN ('sql', 'rest', 'autosys', 'telemetry')),
    dialect VARCHAR(32),
    credential_ref VARCHAR(512),
    read_only BOOLEAN NOT NULL DEFAULT TRUE,
    timeout_seconds INTEGER NOT NULL DEFAULT 30 CHECK (timeout_seconds > 0),
    max_rows INTEGER NOT NULL DEFAULT 1000 CHECK (max_rows > 0),
    metadata_json JSONB,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS reporting.insights_dashboards (
    dashboard_id VARCHAR(128) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    owner_type VARCHAR(16) NOT NULL CHECK (owner_type IN ('user', 'team')),
    owner_id VARCHAR(255) NOT NULL CHECK (owner_id <> ''),
    layout_json JSONB,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS reporting.insights_dashboard_sharing (
    dashboard_id VARCHAR(128) NOT NULL REFERENCES reporting.insights_dashboards(dashboard_id),
    principal_type VARCHAR(16) NOT NULL CHECK (principal_type IN ('user', 'team')),
    principal_id VARCHAR(255) NOT NULL,
    permission VARCHAR(16) NOT NULL CHECK (permission IN ('view', 'edit', 'admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (dashboard_id, principal_type, principal_id)
);

CREATE TABLE IF NOT EXISTS reporting.insights_widgets (
    widget_id VARCHAR(128) PRIMARY KEY,
    dashboard_id VARCHAR(128) NOT NULL REFERENCES reporting.insights_dashboards(dashboard_id),
    name VARCHAR(255) NOT NULL,
    widget_type VARCHAR(32) NOT NULL,
    source_id VARCHAR(128) REFERENCES reporting.insights_sources(source_id),
    template_id VARCHAR(128),
    configuration_json JSONB,
    layout_json JSONB,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS reporting.insights_query_templates (
    template_id VARCHAR(128) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    source_id VARCHAR(128) NOT NULL REFERENCES reporting.insights_sources(source_id),
    dialect VARCHAR(32),
    query_text TEXT NOT NULL,
    parameter_schema_json JSONB,
    result_schema_json JSONB,
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (name, version)
);

CREATE TABLE IF NOT EXISTS reporting.insights_refresh_history (
    refresh_id VARCHAR(128) PRIMARY KEY,
    dashboard_id VARCHAR(128) REFERENCES reporting.insights_dashboards(dashboard_id),
    widget_id VARCHAR(128) REFERENCES reporting.insights_widgets(widget_id),
    source_id VARCHAR(128) NOT NULL REFERENCES reporting.insights_sources(source_id),
    operation_id VARCHAR(128),
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    row_count BIGINT NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    truncated BOOLEAN NOT NULL DEFAULT FALSE,
    source_status VARCHAR(32),
    http_status INTEGER,
    error_category VARCHAR(64)
);

CREATE TABLE IF NOT EXISTS reporting.insights_audit_events (
    event_id VARCHAR(128) PRIMARY KEY,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    auth_identity VARCHAR(255),
    effective_permissions JSONB,
    source_id VARCHAR(128) REFERENCES reporting.insights_sources(source_id),
    operation_id VARCHAR(128),
    dashboard_id VARCHAR(128) REFERENCES reporting.insights_dashboards(dashboard_id),
    widget_id VARCHAR(128) REFERENCES reporting.insights_widgets(widget_id),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    duration_ms BIGINT CHECK (duration_ms IS NULL OR duration_ms >= 0),
    row_count BIGINT CHECK (row_count IS NULL OR row_count >= 0),
    truncated BOOLEAN NOT NULL DEFAULT FALSE,
    http_status INTEGER,
    source_status VARCHAR(32),
    error_category VARCHAR(64)
);

CREATE INDEX IF NOT EXISTS IX_insights_dashboards_owner_updated
    ON reporting.insights_dashboards(owner_type, owner_id, updated_at);
CREATE INDEX IF NOT EXISTS IX_insights_widgets_dashboard
    ON reporting.insights_widgets(dashboard_id, is_deleted);
CREATE INDEX IF NOT EXISTS IX_insights_templates_source_enabled
    ON reporting.insights_query_templates(source_id, is_enabled);
CREATE INDEX IF NOT EXISTS IX_insights_refresh_source_started
    ON reporting.insights_refresh_history(source_id, started_at DESC);
CREATE INDEX IF NOT EXISTS IX_insights_audit_occurred
    ON reporting.insights_audit_events(occurred_at DESC);
```

## MySQL/MariaDB initial DDL

For a dedicated database, create the database and select it first. For the default schema behavior,
table names are not schema-qualified. With a custom `schema` value, the `flow-api` override behavior
uses it as a database/schema prefix where supported.

```sql
CREATE TABLE IF NOT EXISTS insights_sources (
    source_id VARCHAR(128) NOT NULL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    source_type VARCHAR(32) NOT NULL,
    dialect VARCHAR(32) NULL,
    credential_ref VARCHAR(512) NULL,
    read_only BOOLEAN NOT NULL DEFAULT TRUE,
    timeout_seconds INT NOT NULL DEFAULT 30,
    max_rows INT NOT NULL DEFAULT 1000,
    metadata_json LONGTEXT NULL,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT CK_insights_sources_type CHECK (source_type IN ('sql', 'rest', 'autosys', 'telemetry')),
    CONSTRAINT CK_insights_sources_timeout CHECK (timeout_seconds > 0),
    CONSTRAINT CK_insights_sources_max_rows CHECK (max_rows > 0)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_dashboards (
    dashboard_id VARCHAR(128) NOT NULL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description LONGTEXT NULL,
    owner_type VARCHAR(16) NOT NULL,
    owner_id VARCHAR(255) NOT NULL,
    layout_json LONGTEXT NULL,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT CK_insights_dashboards_owner_type CHECK (owner_type IN ('user', 'team')),
    INDEX IX_insights_dashboards_owner_updated (owner_type, owner_id, updated_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_dashboard_sharing (
    dashboard_id VARCHAR(128) NOT NULL,
    principal_type VARCHAR(16) NOT NULL,
    principal_id VARCHAR(255) NOT NULL,
    permission VARCHAR(16) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (dashboard_id, principal_type, principal_id),
    CONSTRAINT FK_insights_sharing_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES insights_dashboards(dashboard_id),
    CONSTRAINT CK_insights_sharing_principal_type CHECK (principal_type IN ('user', 'team')),
    CONSTRAINT CK_insights_sharing_permission CHECK (permission IN ('view', 'edit', 'admin'))
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_widgets (
    widget_id VARCHAR(128) NOT NULL PRIMARY KEY,
    dashboard_id VARCHAR(128) NOT NULL,
    name VARCHAR(255) NOT NULL,
    widget_type VARCHAR(32) NOT NULL,
    source_id VARCHAR(128) NULL,
    template_id VARCHAR(128) NULL,
    configuration_json LONGTEXT NULL,
    layout_json LONGTEXT NULL,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT FK_insights_widgets_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_widgets_source FOREIGN KEY (source_id)
        REFERENCES insights_sources(source_id),
    INDEX IX_insights_widgets_dashboard (dashboard_id, is_deleted)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_query_templates (
    template_id VARCHAR(128) NOT NULL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    source_id VARCHAR(128) NOT NULL,
    dialect VARCHAR(32) NULL,
    query_text LONGTEXT NOT NULL,
    parameter_schema_json LONGTEXT NULL,
    result_schema_json LONGTEXT NULL,
    version INT NOT NULL DEFAULT 1,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY UQ_insights_query_templates_name_version (name, version),
    CONSTRAINT FK_insights_templates_source FOREIGN KEY (source_id)
        REFERENCES insights_sources(source_id),
    CONSTRAINT CK_insights_templates_version CHECK (version > 0),
    INDEX IX_insights_templates_source_enabled (source_id, is_enabled)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_refresh_history (
    refresh_id VARCHAR(128) NOT NULL PRIMARY KEY,
    dashboard_id VARCHAR(128) NULL,
    widget_id VARCHAR(128) NULL,
    source_id VARCHAR(128) NOT NULL,
    operation_id VARCHAR(128) NULL,
    started_at DATETIME NOT NULL,
    finished_at DATETIME NULL,
    row_count BIGINT NOT NULL DEFAULT 0,
    truncated BOOLEAN NOT NULL DEFAULT FALSE,
    source_status VARCHAR(32) NULL,
    http_status INT NULL,
    error_category VARCHAR(64) NULL,
    CONSTRAINT FK_insights_refresh_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_refresh_widget FOREIGN KEY (widget_id)
        REFERENCES insights_widgets(widget_id),
    CONSTRAINT FK_insights_refresh_source FOREIGN KEY (source_id)
        REFERENCES insights_sources(source_id),
    CONSTRAINT CK_insights_refresh_row_count CHECK (row_count >= 0),
    INDEX IX_insights_refresh_source_started (source_id, started_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS insights_audit_events (
    event_id VARCHAR(128) NOT NULL PRIMARY KEY,
    occurred_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    auth_identity VARCHAR(255) NULL,
    effective_permissions LONGTEXT NULL,
    source_id VARCHAR(128) NULL,
    operation_id VARCHAR(128) NULL,
    dashboard_id VARCHAR(128) NULL,
    widget_id VARCHAR(128) NULL,
    started_at DATETIME NULL,
    finished_at DATETIME NULL,
    duration_ms BIGINT NULL,
    row_count BIGINT NULL,
    truncated BOOLEAN NOT NULL DEFAULT FALSE,
    http_status INT NULL,
    source_status VARCHAR(32) NULL,
    error_category VARCHAR(64) NULL,
    CONSTRAINT FK_insights_audit_source FOREIGN KEY (source_id)
        REFERENCES insights_sources(source_id),
    CONSTRAINT FK_insights_audit_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_audit_widget FOREIGN KEY (widget_id)
        REFERENCES insights_widgets(widget_id),
    CONSTRAINT CK_insights_audit_duration CHECK (duration_ms IS NULL OR duration_ms >= 0),
    CONSTRAINT CK_insights_audit_rows CHECK (row_count IS NULL OR row_count >= 0),
    INDEX IX_insights_audit_occurred (occurred_at)
) ENGINE=InnoDB;
```

## SQLite initial DDL

SQLite has no separate schema namespace. Schema-qualified names are stripped during dialect
resolution, and custom table names are written as unqualified table names.

```sql
CREATE TABLE IF NOT EXISTS insights_sources (
    source_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('sql', 'rest', 'autosys', 'telemetry')),
    dialect TEXT,
    credential_ref TEXT,
    read_only INTEGER NOT NULL DEFAULT 1 CHECK (read_only IN (0, 1)),
    timeout_seconds INTEGER NOT NULL DEFAULT 30 CHECK (timeout_seconds > 0),
    max_rows INTEGER NOT NULL DEFAULT 1000 CHECK (max_rows > 0),
    metadata_json TEXT,
    is_enabled INTEGER NOT NULL DEFAULT 1 CHECK (is_enabled IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS insights_dashboards (
    dashboard_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT,
    owner_type TEXT NOT NULL CHECK (owner_type IN ('user', 'team')),
    owner_id TEXT NOT NULL CHECK (length(owner_id) > 0),
    layout_json TEXT,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS insights_dashboard_sharing (
    dashboard_id TEXT NOT NULL,
    principal_type TEXT NOT NULL CHECK (principal_type IN ('user', 'team')),
    principal_id TEXT NOT NULL,
    permission TEXT NOT NULL CHECK (permission IN ('view', 'edit', 'admin')),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (dashboard_id, principal_type, principal_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id)
);

CREATE TABLE IF NOT EXISTS insights_widgets (
    widget_id TEXT PRIMARY KEY,
    dashboard_id TEXT NOT NULL,
    name TEXT NOT NULL,
    widget_type TEXT NOT NULL,
    source_id TEXT,
    template_id TEXT,
    configuration_json TEXT,
    layout_json TEXT,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE IF NOT EXISTS insights_query_templates (
    template_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    source_id TEXT NOT NULL,
    dialect TEXT,
    query_text TEXT NOT NULL,
    parameter_schema_json TEXT,
    result_schema_json TEXT,
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    is_enabled INTEGER NOT NULL DEFAULT 1 CHECK (is_enabled IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (name, version),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE IF NOT EXISTS insights_refresh_history (
    refresh_id TEXT PRIMARY KEY,
    dashboard_id TEXT,
    widget_id TEXT,
    source_id TEXT NOT NULL,
    operation_id TEXT,
    started_at TEXT NOT NULL,
    finished_at TEXT,
    row_count INTEGER NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    truncated INTEGER NOT NULL DEFAULT 0 CHECK (truncated IN (0, 1)),
    source_status TEXT,
    http_status INTEGER,
    error_category TEXT,
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id),
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id)
);

CREATE TABLE IF NOT EXISTS insights_audit_events (
    event_id TEXT PRIMARY KEY,
    occurred_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    auth_identity TEXT,
    effective_permissions TEXT,
    source_id TEXT,
    operation_id TEXT,
    dashboard_id TEXT,
    widget_id TEXT,
    started_at TEXT,
    finished_at TEXT,
    duration_ms INTEGER CHECK (duration_ms IS NULL OR duration_ms >= 0),
    row_count INTEGER CHECK (row_count IS NULL OR row_count >= 0),
    truncated INTEGER NOT NULL DEFAULT 0 CHECK (truncated IN (0, 1)),
    http_status INTEGER,
    source_status TEXT,
    error_category TEXT,
    FOREIGN KEY (source_id) REFERENCES insights_sources(source_id),
    FOREIGN KEY (dashboard_id) REFERENCES insights_dashboards(dashboard_id),
    FOREIGN KEY (widget_id) REFERENCES insights_widgets(widget_id)
);

CREATE INDEX IF NOT EXISTS IX_insights_dashboards_owner_updated
    ON insights_dashboards(owner_type, owner_id, updated_at);
CREATE INDEX IF NOT EXISTS IX_insights_widgets_dashboard
    ON insights_widgets(dashboard_id, is_deleted);
CREATE INDEX IF NOT EXISTS IX_insights_templates_source_enabled
    ON insights_query_templates(source_id, is_enabled);
CREATE INDEX IF NOT EXISTS IX_insights_refresh_source_started
    ON insights_refresh_history(source_id, started_at DESC);
CREATE INDEX IF NOT EXISTS IX_insights_audit_occurred
    ON insights_audit_events(occurred_at DESC);
```

## Oracle initial DDL

Oracle 12c or later supports identity columns and `TIMESTAMP WITH TIME ZONE`. Use the configured
schema owner as the default or replace `reporting` below with the configured reporting schema.

```sql
CREATE TABLE reporting.insights_sources (
    source_id VARCHAR2(128) PRIMARY KEY,
    name VARCHAR2(255) NOT NULL,
    source_type VARCHAR2(32) NOT NULL
        CONSTRAINT CK_insights_sources_type CHECK (source_type IN ('sql', 'rest', 'autosys', 'telemetry')),
    dialect VARCHAR2(32),
    credential_ref VARCHAR2(512),
    read_only NUMBER(1) DEFAULT 1 NOT NULL
        CONSTRAINT CK_insights_sources_read_only CHECK (read_only IN (0, 1)),
    timeout_seconds NUMBER(10) DEFAULT 30 NOT NULL
        CONSTRAINT CK_insights_sources_timeout CHECK (timeout_seconds > 0),
    max_rows NUMBER(10) DEFAULT 1000 NOT NULL
        CONSTRAINT CK_insights_sources_max_rows CHECK (max_rows > 0),
    metadata_json CLOB,
    is_enabled NUMBER(1) DEFAULT 1 NOT NULL
        CONSTRAINT CK_insights_sources_enabled CHECK (is_enabled IN (0, 1)),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL
);

CREATE TABLE reporting.insights_dashboards (
    dashboard_id VARCHAR2(128) PRIMARY KEY,
    name VARCHAR2(255) NOT NULL,
    description CLOB,
    owner_type VARCHAR2(16) NOT NULL
        CONSTRAINT CK_insights_dashboards_owner_type CHECK (owner_type IN ('user', 'team')),
    owner_id VARCHAR2(255) NOT NULL
        CONSTRAINT CK_insights_dashboards_owner_id CHECK (length(owner_id) > 0),
    layout_json CLOB,
    is_deleted NUMBER(1) DEFAULT 0 NOT NULL
        CONSTRAINT CK_insights_dashboards_deleted CHECK (is_deleted IN (0, 1)),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL
);

CREATE TABLE reporting.insights_dashboard_sharing (
    dashboard_id VARCHAR2(128) NOT NULL,
    principal_type VARCHAR2(16) NOT NULL
        CONSTRAINT CK_insights_sharing_principal_type CHECK (principal_type IN ('user', 'team')),
    principal_id VARCHAR2(255) NOT NULL,
    permission VARCHAR2(16) NOT NULL
        CONSTRAINT CK_insights_sharing_permission CHECK (permission IN ('view', 'edit', 'admin')),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    CONSTRAINT PK_insights_dashboard_sharing PRIMARY KEY (dashboard_id, principal_type, principal_id),
    CONSTRAINT FK_insights_sharing_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES reporting.insights_dashboards(dashboard_id)
);

CREATE TABLE reporting.insights_widgets (
    widget_id VARCHAR2(128) PRIMARY KEY,
    dashboard_id VARCHAR2(128) NOT NULL,
    name VARCHAR2(255) NOT NULL,
    widget_type VARCHAR2(32) NOT NULL,
    source_id VARCHAR2(128),
    template_id VARCHAR2(128),
    configuration_json CLOB,
    layout_json CLOB,
    is_deleted NUMBER(1) DEFAULT 0 NOT NULL
        CONSTRAINT CK_insights_widgets_deleted CHECK (is_deleted IN (0, 1)),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    CONSTRAINT FK_insights_widgets_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES reporting.insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_widgets_source FOREIGN KEY (source_id)
        REFERENCES reporting.insights_sources(source_id)
);

CREATE TABLE reporting.insights_query_templates (
    template_id VARCHAR2(128) PRIMARY KEY,
    name VARCHAR2(255) NOT NULL,
    source_id VARCHAR2(128) NOT NULL,
    dialect VARCHAR2(32),
    query_text CLOB NOT NULL,
    parameter_schema_json CLOB,
    result_schema_json CLOB,
    version NUMBER(10) DEFAULT 1 NOT NULL
        CONSTRAINT CK_insights_templates_version CHECK (version > 0),
    is_enabled NUMBER(1) DEFAULT 1 NOT NULL
        CONSTRAINT CK_insights_templates_enabled CHECK (is_enabled IN (0, 1)),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    CONSTRAINT UQ_insights_templates_name_version UNIQUE (name, version),
    CONSTRAINT FK_insights_templates_source FOREIGN KEY (source_id)
        REFERENCES reporting.insights_sources(source_id)
);

CREATE TABLE reporting.insights_refresh_history (
    refresh_id VARCHAR2(128) PRIMARY KEY,
    dashboard_id VARCHAR2(128),
    widget_id VARCHAR2(128),
    source_id VARCHAR2(128) NOT NULL,
    operation_id VARCHAR2(128),
    started_at TIMESTAMP WITH TIME ZONE NOT NULL,
    finished_at TIMESTAMP WITH TIME ZONE,
    row_count NUMBER(19) DEFAULT 0 NOT NULL
        CONSTRAINT CK_insights_refresh_rows CHECK (row_count >= 0),
    truncated NUMBER(1) DEFAULT 0 NOT NULL
        CONSTRAINT CK_insights_refresh_truncated CHECK (truncated IN (0, 1)),
    source_status VARCHAR2(32),
    http_status NUMBER(10),
    error_category VARCHAR2(64),
    CONSTRAINT FK_insights_refresh_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES reporting.insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_refresh_widget FOREIGN KEY (widget_id)
        REFERENCES reporting.insights_widgets(widget_id),
    CONSTRAINT FK_insights_refresh_source FOREIGN KEY (source_id)
        REFERENCES reporting.insights_sources(source_id)
);

CREATE TABLE reporting.insights_audit_events (
    event_id VARCHAR2(128) PRIMARY KEY,
    occurred_at TIMESTAMP WITH TIME ZONE DEFAULT SYSTIMESTAMP NOT NULL,
    auth_identity VARCHAR2(255),
    effective_permissions CLOB,
    source_id VARCHAR2(128),
    operation_id VARCHAR2(128),
    dashboard_id VARCHAR2(128),
    widget_id VARCHAR2(128),
    started_at TIMESTAMP WITH TIME ZONE,
    finished_at TIMESTAMP WITH TIME ZONE,
    duration_ms NUMBER(19),
    row_count NUMBER(19),
    truncated NUMBER(1) DEFAULT 0 NOT NULL
        CONSTRAINT CK_insights_audit_truncated CHECK (truncated IN (0, 1)),
    http_status NUMBER(10),
    source_status VARCHAR2(32),
    error_category VARCHAR2(64),
    CONSTRAINT CK_insights_audit_duration CHECK (duration_ms IS NULL OR duration_ms >= 0),
    CONSTRAINT CK_insights_audit_rows CHECK (row_count IS NULL OR row_count >= 0),
    CONSTRAINT FK_insights_audit_source FOREIGN KEY (source_id)
        REFERENCES reporting.insights_sources(source_id),
    CONSTRAINT FK_insights_audit_dashboard FOREIGN KEY (dashboard_id)
        REFERENCES reporting.insights_dashboards(dashboard_id),
    CONSTRAINT FK_insights_audit_widget FOREIGN KEY (widget_id)
        REFERENCES reporting.insights_widgets(widget_id)
);

CREATE INDEX IX_insights_dashboards_owner_updated
    ON reporting.insights_dashboards(owner_type, owner_id, updated_at);
CREATE INDEX IX_insights_widgets_dashboard
    ON reporting.insights_widgets(dashboard_id, is_deleted);
CREATE INDEX IX_insights_templates_source_enabled
    ON reporting.insights_query_templates(source_id, is_enabled);
CREATE INDEX IX_insights_refresh_source_started
    ON reporting.insights_refresh_history(source_id, started_at DESC);
CREATE INDEX IX_insights_audit_occurred
    ON reporting.insights_audit_events(occurred_at DESC);
```

## Migration rules

1. Add one new migration per logical schema change.
2. Apply SQL Server/Azure SQL migrations as the first integration target.
3. Add equivalent migrations for PostgreSQL, MySQL/MariaDB, SQLite, and Oracle before release.
4. Keep migration files immutable after they have been applied.
5. Record the migration version in schema documentation and deployment artifacts.
6. Validate migrations against disposable databases or containers.
7. Production startup must validate the migration version and fail closed if migrations are unavailable.
8. Never add source credentials or raw connection strings to any migration or seed script.

## FlowAPI telemetry compatibility

The service consumes approved telemetry views rather than unrestricted access to every FlowAPI table.
Document table-name overrides and the canonical read-only mapping:

| FlowAPI table | Canonical report use |
|---|---|
| `pipeline_runs` | Pipeline run history |
| `pipeline_events` | Node execution events |
| `flow_api_events` | API audit events |
| Summary views | Failure, duration, source-health, and stale-telemetry summaries |

The canonical mapping must work for SQL Server/Azure SQL and remain compatible with the
PostgreSQL, MySQL/MariaDB, SQLite, and Oracle table-resolution behavior used by FlowAPI.

## Schema change log

| Version | Status | Change |
|---|---|---|
| 001 | Added | Create the initial reporting source, dashboard, sharing, widget, template, refresh-history, and audit tables in the `dbo` schema. SQL Server migration: `migrations/sqlserver/001_initial.sql`. |
