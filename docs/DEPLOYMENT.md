# Deployment

## Configuration

## Version

Display the embedded product version without starting the HTTP server:

```powershell
./flow-insights-api --version
./flow-insights-api -v
```

The version is also included in `GET /api/v1/health` for deployed health checks and diagnostics.

```text
FLOW_INSIGHTS_ADDR=:8081
FLOW_INSIGHTS_DSN=<primary telemetry or reporting DSN>
FLOW_INSIGHTS_REPORTING_DSN=<optional reporting DSN>
FLOW_INSIGHTS_AUTH_MODE=ApiBasic
FLOW_INSIGHTS_TLS_CERT=/usr/local/etc/flow-insights-api/tls/server.crt
FLOW_INSIGHTS_TLS_KEY=/usr/local/etc/flow-insights-api/tls/server.key
FLOW_INSIGHT_API_TLS_CLIENT_CA=/usr/local/etc/flow-insights-api/tls/enterprise-ca.crt
FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT=false
FLOW_INSIGHTS_JWT_SIGNING_KEY=<shared JWT signing key>
FLOW_INSIGHTS_JWT_SIGNING_KEY_FILE=<optional signing-key file>
FLOW_INSIGHTS_JWT_KEY_ID=<active key ID>
FLOW_INSIGHTS_JWT_SIGNING_KEYS=<optional JSON key ring>
FLOW_INSIGHTS_JWT_SIGNING_KEYS_FILE=<optional JSON key-ring file>
FLOW_INSIGHTS_TABLES_CONFIG=/usr/local/etc/flow-insights-api/tables.json
FLOW_INSIGHTS_ENV_FILE=/usr/local/etc/flow-insights-api/flow-insights.env
```

Prefer secret files or deployment secrets for credentials. Do not commit DSNs or signing keys.

## Native HTTPS and Mutual TLS

Follow the same certificate and trust conventions used by `../flow-api` and `../flow-ui`:

- Use PEM server certificates and private keys for Linux, macOS, FreeBSD, and OpenBSD.
- Use either PEM or PKCS#12 client/server material where the platform conventions require it.
- Use Server Authentication EKU for service endpoints.
- Use Client Authentication EKU and Digital Signature key usage for mTLS client certificates.
- Run the service with an unprivileged account and restrict private-key files to that account.
- Trust only the enterprise CA/intermediate bundle; do not disable TLS verification in production.

Enable native HTTPS on `flow-insights-api`:

```ini
FLOW_INSIGHTS_ADDR=":8081"
FLOW_INSIGHTS_TLS_CERT="/etc/flow-insights-api/tls/insights-server.crt"
FLOW_INSIGHTS_TLS_KEY="/etc/flow-insights-api/tls/insights-server.key"
```

CLI equivalents:

```powershell
./flow-insights-api -addr ":8081" `
  -tls-cert "/etc/flow-insights-api/tls/insights-server.crt" `
  -tls-key "/etc/flow-insights-api/tls/insights-server.key"
```

The TLS certificate SAN must match the DNS name or IP used by FlowUI and monitoring clients.
Both certificate and key variables or flags must be supplied together.

### Optional versus mandatory client certificates

Use `FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT=false` for normal HTTPS/mTLS-optional deployments.
If `FLOW_INSIGHT_API_TLS_CLIENT_CA` is configured, a client certificate is verified when the client
presents one, but clients without a certificate can still connect.

Set it to `true` to require and verify a client certificate on every HTTPS route:

```ini
FLOW_INSIGHTS_TLS_CERT="/etc/flow-insights-api/tls/insights-server.crt"
FLOW_INSIGHTS_TLS_KEY="/etc/flow-insights-api/tls/insights-server.key"
FLOW_INSIGHT_API_TLS_CLIENT_CA="/etc/flow-insights-api/tls/enterprise-ca.crt"
FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT="true"
```

CLI:

```powershell
./flow-insights-api -tls-cert "/etc/flow-insights-api/tls/insights-server.crt" `
  -tls-key "/etc/flow-insights-api/tls/insights-server.key" `
  -tls-client-ca "/etc/flow-insights-api/tls/enterprise-ca.crt" `
  -tls-require-client-cert
```

Mandatory mTLS fails startup if the client CA is missing or invalid. The default is `false`.

### FlowUI to `flow-insights-api`

For a standard trusted-CA deployment, configure FlowUI with a reporting API URL and trust bundle:

```ini
FLOW_INSIGHTS_API_URL="https://insights.corp.example.com:8081"
FLOW_INSIGHTS_CA_CERT_PATH="/etc/flow-ui/tls/internal-ca.crt"
```

When strict mTLS is required, issue a client certificate for FlowUI and configure it with the same
certificate conventions used for `FLOW_API_CLIENT_CERT_PATH`:

```ini
FLOW_INSIGHTS_CLIENT_CERT_PATH="/etc/flow-ui/tls/flowui-insights-client.crt"
FLOW_INSIGHTS_CLIENT_KEY_PATH="/etc/flow-ui/tls/flowui-insights-client.key"
FLOW_INSIGHTS_CLIENT_CERT_PASSWORD=""
```

PKCS#12 (`.pfx` / `.p12`) is also supported by the FlowUI ecosystem when the client certificate is
the only certificate/key pair required:

```ini
FLOW_INSIGHTS_CLIENT_CERT_PATH="C:\ProgramData\ETL Madness\Flow UI\tls\flowui-insights-client.pfx"
FLOW_INSIGHTS_CLIENT_CERT_PASSWORD="<pfx-password>"
```

Protect private keys and environment files:

```sh
chmod 600 /etc/flow-insights-api/tls/insights-server.key
chown root:flow-insights-api /etc/flow-insights-api/tls/insights-server.key
chmod 0640 /etc/flow-insights-api/flow-insights.env
chown root:flow-insights-api /etc/flow-insights-api/flow-insights.env
```

On Windows, grant read access to the service account only and use the platform certificate store or
restricted NTFS ACLs where applicable.

## Shared JWT trust with FlowAPI

`flow-insights-api` validates Bearer JWTs issued by FlowAPI when `FLOW_INSIGHTS_AUTH_MODE=JWT`.
The supported session-token format is the HS256 token format issued by the current FlowAPI
implementation.

Set the same static signing secret on every FlowAPI and `flow-insights-api` instance:

```ini
# On FlowAPI
FLOW_API_JWT_SECRET="<32-byte-or-longer-random-secret>"

# On flow-insights-api
FLOW_INSIGHTS_AUTH_MODE="JWT"
FLOW_INSIGHTS_JWT_SIGNING_KEY="<the-same-random-secret>"
```

For file-based secret loading, use a secret file instead of an inline environment value:

```ini
FLOW_INSIGHTS_AUTH_MODE="JWT"
FLOW_INSIGHTS_JWT_SIGNING_KEY_FILE="/run/secrets/flow-insights-jwt-signing-key"
FLOW_INSIGHTS_JWT_KEY_ID="primary"
```

The environment key takes precedence when both `FLOW_INSIGHTS_JWT_SIGNING_KEY` and
`FLOW_INSIGHTS_JWT_SIGNING_KEY_FILE` are configured.

Generate separate random values; do not reuse database passwords or TLS private keys:

```sh
openssl rand -base64 48
```

Store the generated value in the deployment secret manager or protected file. Use a new random secret
for each environment (`development`, `test`, `production`) and do not copy production secrets into
source control or migration files.

### JWT key-ID rollover

If a deployment supplies a `kid` in the incoming token header, `flow-insights-api` looks up the key
using `FLOW_INSIGHTS_JWT_KEY_ID`.

Recommended rollover procedure:

1. Deploy the current and next secrets under separate key IDs in the coordinated FlowAPI deployment.
2. Add the next secret before revoking or removing the current secret.
3. Switch FlowAPI token issuance to the next key ID.
4. Keep verification of the previous key active until old tokens expire.
5. Remove the previous secret only after the previous token TTL has elapsed.

Configure the key ring with an environment JSON value or protected file:

```ini
FLOW_INSIGHTS_JWT_SIGNING_KEYS='{"primary":"<current-secret>","next":"<next-secret>"}'
FLOW_INSIGHTS_JWT_KEY_ID="next"
```

Or:

```ini
FLOW_INSIGHTS_JWT_SIGNING_KEYS_FILE="/run/secrets/flow-insights-jwt-signing-keys.json"
FLOW_INSIGHTS_JWT_KEY_ID="next"
```

Example key-ring JSON:

```json
{
  "primary": "<current-secret>",
  "next": "<next-secret>"
}
```

The current implementation validates the HS256 session token signature and expiration. It must be
deployed with the same `FLOW_API_JWT_SECRET` value that FlowAPI uses for issuance. Do not configure
it with the `FLOW_UI_SSO` ECDSA private/public key pair; that key pair signs short-lived UI assertions,
not FlowAPI session Bearer JWTs.

### Basic authentication

Basic authentication is supported independently of JWT trust:

```ini
FLOW_INSIGHTS_AUTH_MODE="ApiBasic"
```

For `ApiBasic`, `flow-insights-api` verifies credentials against the existing FlowAPI
`flow_api_users` table using the configured primary/telemetry DSN:

```text
FLOW_INSIGHTS_DSN=<FlowAPI metadata database>
```

Reporting roles remain independent of FlowAPI pipeline permissions. Pipeline ACLs are not used to grant
reporting access.

## Mapping FlowAPI permissions to dashboard roles

The reporting middleware maps active FlowAPI `flow_api_users.permission` values to reporting roles:

| FlowAPI permission | Effective reporting role |
|---|---|
| `all` / `admin` / `*` | `insights_admin` |
| `write` / `upload` | `insights_builder` |
| `read-only` / `read` / `viewer` | `insights_viewer` |
| `execution-only` / `scoped` / `template-*` | No reporting role |

For JWT authentication, the username in `sub` and AD group names in `groups` are checked against
`flow_api_users`. For Basic authentication, the authenticated username is checked.

Example SQL Server mappings:

```sql
MERGE INTO dbo.flow_api_users AS target
USING (SELECT 'EXAMPLE\svc_flow_insights' AS username) AS source
ON LOWER(target.username) = LOWER(source.username)
WHEN MATCHED THEN
    UPDATE SET password_hash = '__WINDOWS_INTEGRATED__',
               permission = 'all',
               is_active = 1,
               description = 'Flow Insights dashboard administrator',
               updated_at = SYSUTCDATETIME()
WHEN NOT MATCHED THEN
    INSERT (username, password_hash, permission, is_active, description)
    VALUES ('EXAMPLE\svc_flow_insights', '__WINDOWS_INTEGRATED__', 'all', 1,
            'Flow Insights dashboard administrator');

MERGE INTO dbo.flow_api_users AS target
USING (SELECT 'EXAMPLE\Flow_Insights_Admins' AS username) AS source
ON LOWER(target.username) = LOWER(source.username)
WHEN MATCHED THEN
    UPDATE SET password_hash = '__WINDOWS_INTEGRATED__',
               permission = 'all',
               is_active = 1,
               description = 'Flow Insights dashboard administrators',
               updated_at = SYSUTCDATETIME()
WHEN NOT MATCHED THEN
    INSERT (username, password_hash, permission, is_active, description)
    VALUES ('EXAMPLE\Flow_Insights_Admins', '__WINDOWS_INTEGRATED__', 'all', 1,
            'Flow Insights dashboard administrators');
```

The reporting middleware returns `401` for missing/invalid authentication and `403` for a valid
identity without the required dashboard or source permission.

## JWT and FlowUI verification

1. Authenticate through FlowAPI and obtain a Bearer token:

```sh
TOKEN=$(curl -sS --cacert /etc/flow-insights-api/tls/enterprise-ca.crt \
  -X POST "https://flow-api.corp.example.com:8443/api/v1/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"username":"etl_bot","password":"<password>","provider":"local"}' \
  | jq -r '.token')
```

2. Call `flow-insights-api` with the same token:

```sh
curl -sS --cacert /etc/flow-insights-api/tls/enterprise-ca.crt \
  -H "Authorization: Bearer $TOKEN" \
  "https://insights.corp.example.com:8081/api/v1/dashboards"
```

3. For strict client-mTLS deployment, add the client certificate to both verification examples:

```sh
curl -sS --cacert /etc/flow-insights-api/tls/enterprise-ca.crt \
  --cert /etc/flow-insights-api/tls/flowui-insights-client.crt \
  --key /etc/flow-insights-api/tls/flowui-insights-client.key \
  -H "Authorization: Bearer $TOKEN" \
  "https://insights.corp.example.com:8081/api/v1/dashboards"
```

## SQL Server/Azure SQL

The default reporting schema is `dbo`. Use the `etl` schema only by providing `-tables-config` or
the matching build-time linker override. Apply `migrations/sqlserver/001_initial.sql` before enabling
the reporting database.

For Kerberos, Active Directory-integrated SQL Server connections, Linux, FreeBSD, and Docker setup,
see [AD Kerberos and Docker deployment](./AD_KERBEROS_DOCKER.md). Kerberos is not required for JWT,
Basic auth, TLS/mTLS, or SQL Server SQL-login and Azure SQL password authentication.

## Docker

```powershell
docker compose up --build
```

The API listens on port `8081`.

## Health probes

```text
GET /api/v1/health
GET /api/v1/ready
```

Health indicates process liveness. Ready indicates the service can accept reporting requests.

## Table overrides

Runtime JSON or YAML example:

```json
{
  "schema": "dbo",
  "insights_sources": "source_registry",
  "insights_dashboards": "reporting_dashboards"
}
```
