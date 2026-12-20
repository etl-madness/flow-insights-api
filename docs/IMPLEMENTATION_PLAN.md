# Flow Insights API Implementation Plan

## 1. Goal

Create a standalone read-only API named `flow-insights-api` for:

- SQL reporting
- Dashboard and widget data
- Operational monitoring
- External system integrations
- Telemetry aggregation and derived metrics

The service must not execute, validate, edit, or otherwise expose pipeline functionality.

## 2. Repository identity

Update repository-level naming before the initial implementation commit:

- Repository: `etl-madness/flow-insights-api`
- Go module: `github.com/etl-madness/flow-insights-api`
- Binary: `flow-insights-api`
- Default service name: `flow_insights_api`
- Default API port: `8081`, unless deployment-specific configuration overrides it

Keep the repository independent of `flow-ui`, `flow-api`, and `flow`.

## 3. Separation of duties

`flow-insights-api` owns:

- Reporting authentication and authorization
- Dashboard and widget persistence
- Read-only SQL execution
- SQL source configuration
- External monitoring connectors
- Result normalization
- Query validation
- Result caching and refresh
- Reporting audit events
- Health and diagnostic endpoints

`flow-insights-api` must not include:

- Pipeline XML parsing
- Pipeline artifact CRUD
- Pipeline validation or execution
- Pipeline ACL administration
- Crypto, signing, or encryption operations
- DDL or DML SQL execution
- Arbitrary upstream URL proxying
- FlowAPI user or pipeline administration
- Raw database connection strings or upstream credentials in API responses

FlowAPI remains responsible for pipeline and execution capabilities. FlowUI communicates with both services using its existing authenticated circuit.

## 4. Proposed architecture

```text
FlowUI
  |
  +--> FlowAPI
  |      authentication, pipelines, execution, pipeline ACLs
  |
  +--> flow-insights-api
         read-only dashboards and monitoring
         |
         +--> telemetry database
         +--> registered read-only SQL sources
         +--> AutoSys connector
         +--> generic REST connectors
         +--> Prometheus or other monitoring connectors
```

Recommended Go layout:

```text
cmd/flow-insights-api/main.go
internal/
  app/
  auth/
  config/
  dashboard/
  query/
  source/
  connector/
    sql/
    autosys/
    rest/
  audit/
  cache/
  http/
  storage/
  health/
  telemetry/
docs/
tests/
```

Adapt the existing FlowAPI HTTP server patterns where useful, but do not import or link pipeline execution packages.

## 5. First implementation scope

Implement in this order:

1. Service skeleton and health endpoint.
2. Configuration loading and structured logging.
3. Authentication and reporting authorization.
4. Data-source registry.
5. Read-only SQL validator and bounded executor.
6. Dashboard and widget persistence.
7. Generic normalized query endpoint.
8. Built-in telemetry source.
9. SQL and REST source health checks.
10. AutoSys connector.
11. FlowUI integration.
12. Packaging scripts modeled after `../flow-api/packaging`.
13. Documentation.

## 6. Public API

### Health

```text
GET /api/v1/health
GET /api/v1/ready
```

### Sources

```text
GET  /api/v1/sources
GET  /api/v1/sources/{source_id}
POST /api/v1/sources/{source_id}/test
GET  /api/v1/source-types
```

Source administration endpoints are restricted to reporting source administrators.

### Queries

```text
POST /api/v1/query/validate
POST /api/v1/query/execute
GET  /api/v1/query/templates
POST /api/v1/query/templates/{template_id}/execute
```

SQL execution request:

```json
{
  "source_id": "telemetry",
  "sql": "SELECT status, COUNT(*) AS run_count FROM dbo.flow_pipeline_runs GROUP BY status",
  "parameters": {},
  "limit": 1000,
  "timeout_seconds": 30
}
```

Connector operation request:

```json
{
  "source_id": "autosys-prod",
  "operation": "job_status",
  "parameters": {
    "job_name": "NIGHTLY_FINANCE",
    "limit": 100
  }
}
```

### Dashboards

```text
GET    /api/v1/dashboards
POST   /api/v1/dashboards
GET    /api/v1/dashboards/{dashboard_id}
PUT    /api/v1/dashboards/{dashboard_id}
DELETE /api/v1/dashboards/{dashboard_id}
POST   /api/v1/dashboards/{dashboard_id}/widgets/{widget_id}/refresh
```

### Monitoring

```text
GET /api/v1/monitoring/runs
GET /api/v1/monitoring/runs/{run_id}
GET /api/v1/monitoring/events
GET /api/v1/monitoring/audit
GET /api/v1/monitoring/sources
GET /api/v1/monitoring/jobs
GET /api/v1/monitoring/jobs/{job_name}
GET /api/v1/monitoring/jobs/{job_name}/runs
```

## 7. Normalized response contract

Every tabular result should use a stable shape:

```json
{
  "columns": [
    {
      "name": "status",
      "type": "string"
    },
    {
      "name": "run_count",
      "type": "integer"
    }
  ],
  "rows": [
    {
      "status": "SUCCESS",
      "run_count": 42
    }
  ],
  "row_count": 1,
  "truncated": false,
  "source_id": "telemetry",
  "source_status": "healthy",
  "refreshed_at": "2026-12-20T14:00:00Z",
  "cache_status": "live",
  "duration_ms": 18
}
```

Supported column types:

- string
- integer
- number
- boolean
- datetime
- date
- time
- json
- unknown

Normalize database dialect values, including numeric strings and nulls, before returning JSON.

## 8. Data sources

### SQL sources

Support:

- SQL Server
- PostgreSQL
- MySQL/MariaDB
- SQLite
- Oracle
- Azure SQL
- Trino
- Hive, Impala, and Spark SQL

Source configuration must contain an internal ID and name, dialect, credential reference, read-only flag, timeout,
maximum result rows, and optional metadata filters.

Database source credentials must:

- Exist only in server configuration or a secrets provider.
- Use read-only accounts.
- Never be returned by source-list or source-detail endpoints.

### Flow telemetry source

Expose approved telemetry views rather than unrestricted access to every table.

Initial view groups:

- Pipeline run history
- Node execution events
- API audit events
- Failure summaries
- Duration summaries
- Source health history

### External REST sources

The generic REST connector must support:

- Allow-listed hosts
- GET and approved POST operations
- Bearer, Basic, mTLS, or secret-provider credentials
- JSON response transformation
- Operation allow-lists
- Path parameter and query parameter schemas
- Response caching
- Timeout and retry policies

No generic URL-proxy or arbitrary script endpoint is permitted.

### AutoSys

Start with read-only operations:

- Job status
- Job detail
- Job run history
- Machine/agent status
- Failed-job summary
- Application/group listing
- Recent schedule and status changes

Normalize upstream status values into stable categories:

- running
- success
- failed
- waiting
- inactive
- unknown

AutoSys-specific parsing and authentication belong in `internal/connector/autosys`.

## 9. Security model

### Authentication

Support the existing FlowUI authentication flow:

- Existing Bearer JWT
- Windows Negotiate through a deployment-specific integration
- Basic authentication where explicitly enabled

JWT validation must use the same signing and trust configuration selected for FlowAPI deployment.
Do not accept or generate FlowAPI pipeline authorization tokens as reporting credentials.

### Reporting roles

Use independent reporting permissions:

- `insights_viewer`
- `insights_builder`
- `insights_query_admin`
- `insights_source_admin`
- `insights_admin`

Suggested permissions:

- `insights:dashboard:view`
- `insights:dashboard:create`
- `insights:dashboard:update`
- `insights:dashboard:delete`
- `insights:source:view`
- `insights:source:test`
- `insights:source:admin`
- `insights:query:execute`
- `insights:query:create`
- `insights:export`

Mapping AD/local identities into reporting roles must be independent from FlowAPI pipeline ACLs.

### Query security

For SQL:

- Allow only read statements.
- Permit `SELECT`, `WITH`, `SHOW`, `DESCRIBE`, `PRAGMA`, and `EXPLAIN` only.
- Reject DDL and DML.
- Reject multi-statement input.
- Reject transaction-control statements.
- Reject stored procedure or function execution unless explicitly approved as a named template.
- Bind parameters instead of interpolating request values.
- Apply default and maximum limits.
- Apply statement and HTTP timeouts.
- Set database session properties where supported.
- Use read-only database roles.

Arbitrary SQL is limited to `insights_query_admin`. Standard users execute approved templates or saved widgets.

## 10. Storage

The initial database must persist:

- Dashboards
- Widgets
- Widget data sources
- Query templates
- Dashboard ownership and sharing
- Source registry metadata
- Refresh audit history
- Alert acknowledgements, if enabled

Suggested tables:

```text
insights_dashboards
insights_widgets
insights_sources
insights_query_templates
insights_refresh_history
insights_audit_events
```

Use the existing database abstraction or a separate reporting database.

Use a separate reporting schema or database when possible. Do not store source credentials in the dashboard database.

Track the logical and dialect-specific reporting schema in [SCHEMA.md](./SCHEMA.md). SQL Server/Azure SQL is
the primary implementation and integration target, with PostgreSQL, MySQL/MariaDB, SQLite, and Oracle
as required supported targets. Every schema change requires forward migrations for all supported reporting
dialects, migration tests, and a corresponding `SCHEMA.md` update.

## 11. Reliability

Implement:

- Per-source timeouts
- Retry with bounded backoff
- Circuit breakers
- Positive and negative caching
- Stale-while-revalidate behavior
- Cache key versioning
- Refresh coalescing
- Partial-result responses
- Last-known-good timestamps
- Cancellation propagation
- Request size limits

Every source response should identify freshness and source health.

## 12. Auditing

Record:

- Authenticated identity
- Reporting role or effective permissions
- Source ID
- Operation or template ID
- Dashboard and widget ID
- Query start/end time
- Duration
- Row count
- Truncation status
- HTTP status
- Source status
- Redacted error category

Never log:

- Passwords
- Tokens
- Raw secret values
- Raw connection strings
- Sensitive upstream response fields

## 13. Dashboard data features

Initial widgets:

- KPI
- Table
- Bar
- Line
- Area
- Pie/donut
- Gauge
- Status summary

Later widgets:

- Heatmap
- Timeline
- Dependency graph
- Sankey
- Map
- Custom Vega-style visualization, if a safe embedding format is implemented

Widget configuration should map normalized columns to:

- Label/category
- Series
- Numeric value
- Timestamp
- Status
- Link target
- Drill-down filter

## 14. Monitoring features

Phase one:

- Flow pipeline run health
- Failure and duration trends
- Node event summaries
- External job status
- Source health
- Stale telemetry detection

Later phases:

- SLA tracking
- Alert thresholds and notifications
- Run-duration anomaly detection
- Capacity and throughput forecasting
- Dependency and schedule adherence views
- Snapshot and report scheduling
- CSV, Excel, and PDF export

## 15. Resilience and observability

Expose Prometheus-style metrics for:

- Request count
- Request duration
- Query count
- Query duration
- Query failures
- Source health
- Cache hit/miss ratio
- Cache refresh count
- Circuit-breaker state
- External connector failures
- Authentication failures

Use structured logs and trace IDs consistent with the existing ecosystem.

## 16. Testing

Minimum test coverage:

- SQL read-only validation
- Parameter binding
- SQL timeout
- Result limit and truncation
- Source resolution
- JWT authentication
- Reporting role mapping
- Dashboard CRUD
- Widget refresh
- Source health
- Connector normalization
- AutoSys status normalization
- REST allow-list enforcement
- Audit redaction
- Cache behavior
- Database dialect result conversion

Test target:

```powershell
go test ./...
```

Add integration tests using disposable databases and mock upstream servers.

## 17. Deployment

Support:

- Interactive shell startup
- Linux systemd
- FreeBSD rc.d
- Windows service
- macOS launchd
- Docker and Docker Compose
- TLS
- mTLS
- environment-file configuration
- health probes

Configuration example:

```text
FLOW_INSIGHTS_PORT=8081
FLOW_INSIGHTS_API_SCHEME=http
FLOW_INSIGHTS_AUTH_MODE=ApiBasic
FLOW_INSIGHTS_TELEMETRY_DSN=...
FLOW_INSIGHTS_REPORTING_DB_DSN=...
FLOW_INSIGHTS_JWT_SIGNING_KEY=...
FLOW_INSIGHTS_AUTOSYS_BASE_URL=...
```

Use deployment-specific secrets rather than committing credentials.

## 18. FlowUI integration

Add to `flow-ui`:

- `/insights` or `/dashboard` route
- Reporting API configuration
- Dashboard list and dashboard editor
- Source list
- Widget editor
- Widget preview
- Chart and table components
- Refresh controls
- Source freshness indicators
- Reporting role checks
- Export actions

The UI must call only reporting endpoints. It must not call pipeline execution APIs to retrieve dashboard data.

## 19. Implementation milestones

### Milestone 1: Service foundation

- Repository naming cleanup
- Go module and binary naming
- HTTP server
- Health endpoints
- Config and logging
- Authentication middleware

Exit criteria: authenticated service starts and reports health.

### Milestone 2: Read-only SQL

- Source registry
- SQL validation
- Parameter binding
- Timeout and row limits
- Normalized response contract
- Audit logging

Exit criteria: approved users can query one telemetry database and one test database through named sources.

### Milestone 3: Dashboard persistence

- Dashboard CRUD
- Widget CRUD
- Query templates
- Layout persistence
- Shared/private ownership

Exit criteria: a saved dashboard can be loaded and refreshed.

### Milestone 4: External monitoring

- Generic REST connector
- AutoSys connector
- Source health
- Cache and stale-state handling

Exit criteria: AutoSys and a mock REST source can populate dashboard widgets.

### Milestone 5: FlowUI

- Route and navigation
- Dashboard view
- Widget editor
- Charts and tables
- Permission behavior
- Export basics

Exit criteria: an end-to-end user can build and view a dashboard.

### Milestone 6: Production packaging

- TLS and secrets
- Systemd and FreeBSD service files
- Docker support
- Metrics and logs
- Security review
- Cross-platform packaging scripts modeled after `../flow-api/packaging`
- PowerShell and shell build orchestrators
- Linux, macOS, FreeBSD, OpenBSD, and Windows package targets
- Docker and Compose deployment artifacts
- nfpm and platform-specific package metadata
- Windows MSI/ZIP and WinGet packaging
- Environment, man-page, and service configuration templates

Exit criteria: the service can be built and deployed through repository-owned packaging scripts without
FlowAPI pipeline access.

### Milestone 7: Documentation

- README and repository overview
- Installation and build instructions
- Deployment and service configuration guide
- Docker and Docker Compose guide
- Environment-file reference
- API endpoint reference
- Authentication and reporting-authorization guide
- Database schema and migration guide
- `-tables-config` and `FLOW_INSIGHTS_TABLES_CONFIG` reference
- Service and platform-specific setup documentation
- Generated or source documentation for man pages and Info files
- Operational runbook for health, readiness, metrics, logs, and troubleshooting
- Security and secret-management documentation
- FlowUI integration documentation

Exit criteria: an operator can install, configure, migrate, deploy, monitor, and troubleshoot the service
using repository documentation, and a developer can build or package every documented target.

## 20. Open decisions

Resolve before implementation:

1. JWT trust model: shared signing key, with key-ID/key rollover.
2. Reporting database: selectable at build time, with runtime DSN selection.
3. SQL arbitrary-query audience: reporting query administrators only.
4. Dashboard persistence ownership: personal and team ownership.
5. Initial external source: generic REST with a mock server, followed by explicitly approved POST operations.
6. Real-time refresh: polling.
7. Export format priority: Excel, then CSV.
8. Supported SQL databases: all databases supported by FlowAPI.
9. Basic authentication: enabled and backed by the existing FlowAPI user table.
10. Secrets: environment variables and environment files; secret files are supported for the JWT signing key.
11. Packaging: Docker, Linux, macOS, FreeBSD, OpenBSD, and Windows targets.

## 21. Recommendations

The plan is comprehensive, but the following decisions and controls should be resolved before implementation.

### Security

1. Do not rely on SQL keyword allow-lists alone.

   - Use a dialect-aware parser to verify the statement type and reject stored procedure execution, mutating functions, transaction-control statements, and unsupported statement shapes.
   - Enforce the read-only database role and read-only session or transaction mode.
   - Permit `EXPLAIN` and `PRAGMA` only through approved templates unless their exact behavior is validated for the target dialect.
   - Explicitly prohibit named user-defined functions unless they are allow-listed.
   - Apply statement cancellation, database and HTTP timeouts, session cleanup, and response limits consistently.

2. Add explicit REST and URL security requirements.

   - Enforce host and resolved-address allow-lists before and after DNS resolution.
   - Block redirects outside allow-listed destinations.
   - Add DNS-rebinding and SSRF protections.
   - Restrict retries to safe, idempotent operations.
   - Limit request and response sizes, validate content types, and prevent oversized upstream payloads.
   - Redact credentials and sensitive response fields from logs, errors, audit events, and API responses.

3. Tighten source and cache authorization.

   - Require `insights:source:test` for source-test operations.
   - Never include credentials or connection strings in source responses or test output.
   - Include source ID, normalized operation, parameters, result schema version, authorization scope, and tenant identifier in cache keys.
   - Isolate caches between users or teams where query results can differ by authorization scope.
   - Apply rate limits to arbitrary SQL, source tests, refresh operations, and exports.

### API contract

4. Define a stable HTTP API contract before clients are implemented.

   - Specify a common error envelope.
   - Define pagination, sorting, filtering, and conflict semantics.
   - Document status codes for validation, authorization, source failures, and partial results.
   - Define `request_id` and trace propagation through response headers and logs.
   - Specify response headers and cache-control behavior for live, cached, and stale data.
   - State whether refresh operations are idempotent and how concurrent refresh requests are coalesced.

5. Add lifecycle and authorization fields to the storage model.

   - Persist created and updated timestamps and actors.
   - Define soft-delete and dashboard/widget restoration behavior.
   - Define sharing scope and team ownership clearly.
   - Record schema/template versions and cache invalidation metadata.
   - Document retention for refresh history and audit events.
   - Do not store credentials in the reporting database.

### Telemetry and architecture

6. Define the initial telemetry schema before adding dashboard queries.

   The approved telemetry views should document canonical fields and sample values for:

   - Pipeline runs and run states
   - Node events
   - Source health samples
   - Audit events
   - Failure summaries
   - Duration summaries
   - Retention and partitioning behavior

7. Record the open decisions as implementation defaults.

   Recommended initial choices are:

   - Use a separate reporting database.
   - Support shared JWT issuer/trust configuration only if the deployment trust model is also documented; otherwise use issuer/key exchange.
   - Limit arbitrary SQL to `insights_query_admin`.
   - Support both personal dashboard ownership and optional team ownership.
   - Start with generic REST and mock-server coverage, including explicitly approved POST operations, then add AutoSys.
   - Start with polling; defer SSE/WebSocket.
   - Prioritize Excel, then CSV, for exports.

### Implementation ordering

8. Build one vertical slice before broad feature expansion.

   The first implementation slice should include service startup, health/readiness, authentication, one telemetry source, one approved template, normalized results, and audit logging.

   Recommended subsequent order:

   - SQL validation and query execution
   - Dashboard authorization and persistence
   - Generic mock REST connector
   - AutoSys connector
   - FlowUI integration
   - Export and real-time refresh
   - Production packaging scripts modeled after `../flow-api/packaging`
   - Documentation

   This makes authorization, normalization, and source behavior verifiable before dashboards and UI integration expand the surface area.

### Testing

9. Extend the minimum test matrix beyond the listed happy paths.

   Add coverage for:

   - Cross-user, cross-team, cross-tenant, and cross-dashboard cache isolation
   - SQL injection and mutation attempts in every supported dialect
   - Cancellation and concurrent refresh behavior
   - SSRF, redirect, malformed response, and credential-redaction cases
   - Timeout cleanup and database session cleanup
   - Partial-result, stale-cache, and last-known-good behavior
   - Reporting database migrations and upgrades
   - Large and malformed upstream responses
   - Source credential rotation
   - The authorization matrix for every reporting role
   - Audit-log absence of passwords, tokens, connection strings, and sensitive upstream fields

## 22. Reporting database and schema management

The reporting database is a core implementation dependency, not an incidental deployment detail.

### Database priority

Implement and test the reporting database in this order:

1. Microsoft SQL Server and Azure SQL (`sqlserver`) as the primary supported and deployment-validated target.
2. PostgreSQL (`postgres`) for cross-platform and container deployments.
3. MySQL and MariaDB (`mysql`) using the same dialect implementation where supported.
4. SQLite (`sqlite`) for local and disposable deployments.
5. Oracle (`oracle`) for compatibility with existing FlowAPI deployments.

This is the database support already implemented by `../flow-api`; its canonical dialect aliases are
`sqlserver`/`mssql`/`azuresql`, `postgres`/`postgresql`/`pgx`, `mysql`/`mariadb`, `sqlite`/`sqlite3`,
and `oracle`/`godror`. Use the same canonical dialect names and DSN formats when possible.

SQL Server and Azure SQL must receive the first implementation pass, the strongest integration coverage,
and the canonical DDL examples. PostgreSQL, MySQL/MariaDB, SQLite, and Oracle remain required supported
targets rather than deferred compatibility-only implementations.

Additional external SQL query sources are distinct from reporting database persistence. The source registry
may also support Trino, Hive, Impala, and Spark SQL, subject to source-specific read-only validation and
normalized result conversion.

### Schema source of truth

Create and maintain [SCHEMA.md](./SCHEMA.md) as the human-readable schema reference.

`SCHEMA.md` must be updated for every reporting database schema change and must contain:

- The logical table and column inventory.
- Canonical primary, foreign, unique, and check keys.
- SQL Server/Azure SQL DDL as the primary dialect example.
- Equivalent PostgreSQL, MySQL/MariaDB, SQLite, and Oracle DDL or migration references.
- Schema and table-name configuration behavior.
- Migration version and compatibility requirements.
- Indexes and migration expectations for the initial data volume.
- Data-retention and deletion behavior.
- Credential-separation rules.
- A change log or migration history with applied and superseded schema versions.

Do not treat generated DDL, application structs, or migration tool metadata as the only schema documentation.
The generated implementation and `SCHEMA.md` must describe the same logical schema.

### Schema change procedure

Every database change must follow this procedure:

1. Design the logical change and add or update it in `SCHEMA.md`.
2. Add a forward migration and, where supported, a rollback migration for every supported reporting
   dialect.
3. Generate or review SQL Server/Azure SQL migration SQL first.
4. Generate or review PostgreSQL, MySQL/MariaDB, SQLite, and Oracle migration SQL.
5. Update application structs, query builders, seed data, and test fixtures.
6. Add migration tests using disposable databases or containers.
7. Review the change for source credentials, audit data, and sensitive-field retention.
8. Update the implementation plan exit criteria or milestones only when behavior changes.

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

Migration files should have an ordered, immutable name such as `001_initial.sql` and `002_dashboard_sharing.sql`.
Do not rewrite an applied migration in place. Add a new migration for corrections.

The reporting database startup behavior must be explicit:

- Development and test environments may provision from migrations automatically.
- Production startup must validate the migration version and either apply approved migrations or fail closed.
- SQL Server/Azure SQL remains the baseline for migration design and release validation.

The implementation will use the same schema and table override method as `../flow-api`:

- Build-time overrides use Go linker variables for `DefaultSchema` and each `DefaultTable*` variable.
- Runtime overrides use `-tables-config <path>` or `FLOW_INSIGHTS_TABLES_CONFIG`.
- JSON and YAML files overlay omitted values onto build-time defaults.
- Strict identifier validation rejects invalid schemas and table names before startup.
- SQLite and MySQL/MariaDB resolve qualified table references using the same dialect rules as FlowAPI.
- Runtime startup must apply the table configuration before DDL generation or database access.

Example runtime configuration:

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

Example startup:

```powershell
./flow-insights-api -tables-config tables.json
```

Example environment startup:

```text
FLOW_INSIGHTS_TABLES_CONFIG=/usr/local/etc/flow-insights-api/tables.json
```

### Initial reporting tables

The initial schema must cover at least:

- `insights_dashboards`
- `insights_widgets`
- `insights_sources`
- `insights_query_templates`
- `insights_refresh_history`
- `insights_audit_events`

Dashboard sharing and ownership tables must be added in the same migration as the ownership model, not
added as an undocumented follow-up. The schema must not contain source credentials or raw database
connection strings.

### Telemetry compatibility

The reporting database is separate from approved telemetry views. `SCHEMA.md` must track only reporting
persistence tables unless the implementation deliberately owns a telemetry database schema.

Where the service consumes the existing FlowAPI telemetry tables, document the read-only compatibility
mapping in `SCHEMA.md`, including SQL Server/Azure SQL examples first:

- `pipeline_runs` to the pipeline run history view
- `pipeline_events` to node execution events
- `flow_api_events` to API audit events
- Any summary or health view derived from those tables

The mappings must account for schema/table-name overrides supported by FlowAPI.

## 23. Effective reporting role authorization plan

Authentication and reporting authorization must remain separate. Authentication establishes who the
caller is; reporting authorization determines which reporting permissions that identity has.

### 23.1 Data available from FlowAPI

FlowAPI session Bearer JWTs contain:

- `sub`: authenticated username or AD principal
- `auth_src`: `local` or `ad`
- `groups`: AD group names, for AD identities
- `iss`, `exp`, `nbf`, `iat`, and `jti`

FlowAPI Basic-auth and JWT validation must not trust pipeline ACLs or JWT claims for reporting access.
The reporting service must resolve effective reporting access from:

- The user or group rows in `flow_api_users`
- Optional reporting-role mappings in an independent reporting authorization table
- The reporting permission map in `internal/auth/roles.go`

Pipeline permissions such as `execution-only` or `scoped` must not be inferred as reporting permissions.
The reporting service must use an explicit allow-list mapping.

### 23.2 Reporting principal model

Add an authorization principal to the request context:

```text
identity
authentication_source
effective_roles
effective_permissions
ad_groups
```

Do not expose passwords, password hashes, JWT values, or raw token claims in audit logs or responses.

JWT claims should extend the existing `Claims` type with `AuthSource` and `Groups`.
The validator must reject missing subjects and unsupported issuers or claims where FlowAPI issuance
configuration requires them.

### 23.3 User and AD group resolution

For a JWT principal:

1. Use `sub` as the username candidate.
2. Add every value from the JWT `groups` claim.
3. Optionally query `flow_api_users` for the exact user.
4. Query `flow_api_users` for matching AD groups.
5. Merge direct and group permissions.
6. Apply the highest reporting role or union effective reporting permissions.
7. Store the resolved principal in the request context.

For a Basic-auth principal:

1. Validate the username and bcrypt hash against `flow_api_users`.
2. Read the active FlowAPI permission value for that exact user.
3. Resolve additional reporting roles from local reporting-role mappings or AD group memberships.
4. Store the resolved principal in the request context.

The initial mapping should be explicit:

| FlowAPI permission | Reporting roles |
|---|---|
| `all` / `admin` / `*` | `insights_admin` |
| `write` | `insights_builder` |
| `upload` | `insights_builder` |
| `read-only` / `read` / `viewer` | `insights_viewer` |
| `execution-only` / `scoped` | No reporting role |
| `template-*` | No reporting role unless explicitly mapped |

This mapping must be configurable and documented. It must not change dynamically based on pipeline ACL
authorization or pipeline execution capabilities.

### 23.4 Reporting authorization storage

Add reporting identity/role storage independent of FlowAPI pipeline ACLs:

```text
insights_role_bindings
  principal_type   user | group
  principal_name
  reporting_role
  is_active
  created_at
  updated_at
```

Suggested reporting role names:

- `insights_viewer`
- `insights_builder`
- `insights_query_admin`
- `insights_source_admin`
- `insights_admin`

Resolution precedence:

1. Active direct user role binding
2. Active AD/group role binding
3. FlowAPI permission fallback mapping
4. Default deny

An explicit deny or disabled binding may override a fallback role if deny semantics are implemented.
Keep fallback and override behavior documented and testable.

### 23.5 Endpoint permission matrix

Enforce permissions at the HTTP middleware or route handler:

| Operation | Required permission |
|---|---|
| Health, ready, metrics | Public or deployment-specific unauthenticated policy |
| Dashboard list/view | `insights:dashboard:view` |
| Dashboard create | `insights:dashboard:create` |
| Dashboard update | `insights:dashboard:update` |
| Dashboard delete | `insights:dashboard:delete` |
| Source list/view | `insights:source:view` |
| Source test | `insights:source:test` |
| Source administration | `insights:source:admin` |
| Arbitrary SQL execute | `insights:query:execute` and, for arbitrary SQL, `insights:query:create` |
| Query template create/update | `insights:query:create` |
| Export | `insights:export` |

Return `401` for a missing or invalid identity and `403` for a valid identity lacking the required
permission. Do not return source, query, or dashboard metadata in a failed authorization response.

### 23.6 Dashboard ownership authorization

Add ownership and sharing checks after reporting permissions:

- An owner may view, update, or delete their dashboard.
- A team owner may grant team members view/edit/admin sharing.
- A shared dashboard requires the effective dashboard-sharing permission.
- `insights_admin` may administer dashboards only according to the configured admin policy.
- The SQL store must apply owner/team predicates rather than relying only on HTTP checks.

Avoid authorization checks that are enforced only in the UI.

### 23.7 Refresh and cache authorization

Refresh, cache, and widget execution must use the effective principal:

- Include the principal identity or authorization scope in cache keys.
- Reject cross-user or cross-team refreshes by both permission and dashboard ownership.
- Preserve source authorization rules on cached responses.
- Reject arbitrary SQL for standard users.
- Audit the effective roles and permissions used for each operation.

### 23.8 Implementation sequence

1. Extend JWT claims with `auth_src` and `groups`.
2. Add a reporting authorization package with principal, role, and permission types.
3. Add `flow_api_users` lookup and reporting role-binding lookup helpers.
4. Add identity resolution for JWT and Basic-auth middleware.
5. Add an HTTP route authorization matrix.
6. Apply dashboard owner/team/share checks in the store and handlers.
7. Apply source, query, and export permission checks.
8. Add authorization fields to audit events.
9. Add documentation and configuration for role fallback and deny behavior.

### 23.9 Acceptance tests

Minimum coverage:

- FlowAPI `all` maps to `insights_admin`.
- FlowAPI `read-only` maps to `insights_viewer`.
- FlowAPI pipeline-only permissions do not grant dashboard access.
- JWT AD group bindings grant the mapped reporting role.
- JWT local users can use direct reporting bindings.
- Basic-auth users resolve the same effective permissions as JWT users.
- Missing authentication returns `401`.
- Valid but unauthorized identities return `403`.
- An owner and team member have the expected dashboard permissions.
- An unrelated user cannot view, refresh, update, or delete a private dashboard.
- Arbitrary SQL requires `insights:query:create`.
- Source test and source administration require source permissions.
- Audit events contain effective roles and permissions without secrets or raw tokens.
