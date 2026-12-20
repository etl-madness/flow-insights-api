# Reporting database migrations

Migrations are ordered and immutable. Apply the dialect-specific `001_initial.sql` migration
before starting the service with a reporting database DSN.

| Dialect | Migration |
|---|---|
| SQL Server/Azure SQL | `sqlserver/001_initial.sql` |
| PostgreSQL | `postgres/001_initial.sql` |
| MySQL/MariaDB | `mysql/001_initial.sql` and `mysql/002_history.sql` |
| SQLite | `sqlite/001_initial.sql` |
| Oracle | `oracle/001_initial.sql` |

The SQLite reporting store may provision its dashboard and widget tables automatically. Production
deployments should still execute and record migrations explicitly.
