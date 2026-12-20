# flow-insights-api API Reference

## Health

```text
GET /api/v1/health
GET /api/v1/ready
```

## Sources

```text
GET /api/v1/sources
POST /api/v1/sources
POST /api/v1/sources/{source_id}/test
GET /api/v1/source-types
```

## SQL queries

```text
POST /api/v1/query/validate
POST /api/v1/query/execute
```

Execute request:

```json
{
  "source_id": "telemetry",
  "sql": "SELECT status, COUNT(*) AS run_count FROM dbo.flow_pipeline_runs GROUP BY status",
  "parameters": {},
  "limit": 1000,
  "timeout_seconds": 30
}
```

Tabular responses use normalized columns and rows, source freshness, source health, and cache status.

## Dashboards

```text
GET    /api/v1/dashboards
POST   /api/v1/dashboards
GET    /api/v1/dashboards/{dashboard_id}
PUT    /api/v1/dashboards/{dashboard_id}
DELETE /api/v1/dashboards/{dashboard_id}
POST   /api/v1/dashboards/{dashboard_id}/widgets
POST   /api/v1/dashboards/{dashboard_id}/widgets/{widget_id}/refresh
```

Create request:

```json
{
  "name": "Operations",
  "description": "Pipeline operations",
  "owner_type": "team",
  "owner_id": "operations",
  "layout": {}
}
```

## Monitoring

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

## Metrics

```text
GET /metrics
```
