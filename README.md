# flow-insights-api

Read-only reporting, monitoring, and dashboard API for the ETL Madness ecosystem.

See [the implementation plan](docs/IMPLEMENTATION_PLAN.md) for the repository structure,
service contract, security model, rollout phases, and integration requirements.

See [the database schema reference](docs/SCHEMA.md) for reporting database tables,
dialect support, migrations, and telemetry compatibility mappings.

## Development

```powershell
go test ./...
go run ./cmd/flow-insights-api
```

Display version information:

```powershell
go run ./cmd/flow-insights-api --version
```

## SonarQube

Generate test and coverage reports and run the local SonarQube scanner:

```powershell
$env:SONAR_TOKEN="<scanner-token>"
.\run-sonarqube.ps1
```

Use `-SonarHostUrl http://host.docker.internal:9000` to override the SonarQube server URL.

The default listen address is `:8081`. Use `FLOW_INSIGHTS_ADDR`, `FLOW_INSIGHTS_DSN`,
`FLOW_INSIGHTS_REPORTING_DSN`, `FLOW_INSIGHTS_TABLES_CONFIG`, and `FLOW_INSIGHTS_ENV_FILE` for deployment
configuration.

## Documentation

- [Implementation plan](docs/IMPLEMENTATION_PLAN.md)
- [Database schema](docs/SCHEMA.md)
- [AD Kerberos and Docker deployment](docs/AD_KERBEROS_DOCKER.md)
- [FreeBSD Active Directory and certificate deployment](docs/FREEBSD_INSIGHT_API_AD_INTEGRATION.md)
- [API reference](docs/API.md)
- [Shared JWT / Bearer authentication guide](docs/SHARED_JWT_BEARER_AUTH.md)
- [Deployment guide](docs/DEPLOYMENT.md)
- [Packaging guide](packaging/README.md)