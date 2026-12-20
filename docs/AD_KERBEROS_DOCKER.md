# Active Directory and Kerberos Deployment

This guide covers Unix, Linux, FreeBSD, and Docker deployments that connect `flow-insights-api` to
Microsoft SQL Server or Azure SQL using Active Directory/Kerberos authentication.

## Do you need this setup?

| Deployment or authentication mode | Kerberos sidecar/tickets required? |
|---|---|
| HTTP API with JWT or Basic auth | No |
| PostgreSQL, MySQL/MariaDB, SQLite, or Oracle | No |
| SQL Server with SQL username/password | No |
| SQL Server/Azure SQL with Windows token on Windows | No |
| SQL Server with `Authentication=ActiveDirectoryIntegrated` on Linux/Docker | Yes, usually |
| SQL Server with `fedauth=ActiveDirectoryManagedIdentity` or service identity | No Kerberos ticket sidecar; use the Azure/managed identity mechanism |

The service does not currently implement browser Negotiate, Kerberos HTTP login, or Windows HTTP
authentication. FlowUI users authenticate to FlowAPI, and `flow-insights-api` validates the resulting
FlowAPI HS256 Bearer JWT or verifies Basic auth against the FlowAPI user table.

Kerberos is relevant only to outbound SQL Server database connections that require an AD-integrated
identity. It is not needed for TLS certificates or JWT validation.

## Linux and FreeBSD

Install the Kerberos client packages and configure `/etc/krb5.conf`:

```ini
[libdefaults]
  default_realm = EXAMPLE.COM
  dns_lookup_realm = true
  dns_lookup_kdc = true

[realms]
  EXAMPLE.COM = {
    kdc = dc.example.com
    admin_server = dc.example.com
  }

[domain_realm]
  .example.com = EXAMPLE.COM
  example.com = EXAMPLE.COM
```

Acquire a ticket cache or keytab:

```sh
# Password-based, interactive
kinit svc_flow_insights@EXAMPLE.COM

# Verify
klist -f
```

Or use a keytab for unattended service startup:

```sh
kinit -kt /etc/krb5.keytab svc_flow_insights@EXAMPLE.COM
```

Configure the environment:

```ini
KRB5_CONFIG=/etc/krb5.conf
KRB5CCNAME=/tmp/krb5cc_1000
# Or:
KRB5_KTNAME=/etc/krb5.keytab
AD_REALM=EXAMPLE.COM
FLOW_INSIGHTS_DSN=sqlserver://sql.example.com:1433?database=PROTO&Authentication=ActiveDirectoryIntegrated&trustServerCertificate=true
```

The ADO-style `Authentication=ActiveDirectoryIntegrated` option is recognized for on-premises SQL
Server. The service also supports explicit `authenticator=krb5` where the driver accepts it. Do not place
domain passwords in the DSN.

Keep the service account, ticket cache, keytab, and `krb5.conf` permissions restricted:

```sh
chmod 600 /etc/krb5.keytab
chown root:flow-insights-api /etc/krb5.keytab
chmod 700 /var/lib/flow-insights-api
```

Renew or re-acquire tickets on a schedule. A keytab service can be renewed with `kinit -R` or re-run
`kinit -kt`.

## How to refresh tickets

### Keytab: Linux systemd timer

Create `/usr/local/sbin/refresh-flow-insights-kerberos`:

```sh
#!/bin/sh
set -eu

export KRB5_CONFIG=/etc/krb5.conf
export KRB5CCNAME=FILE:/var/lib/flow-insights-api/krb5cc

install -d -o flow-insights-api -g flow-insights-api -m 700 /var/lib/flow-insights-api

# Prefer renewal. Re-authenticate from the keytab if renewal is not possible.
if ! runuser -u flow-insights-api -- kinit -R; then
    runuser -u flow-insights-api -- kinit -kt /etc/krb5.keytab \
        svc_flow_insights@EXAMPLE.COM
fi

runuser -u flow-insights-api -- klist -f
```

Restrict and execute it under the service identity:

```sh
chmod 0755 /usr/local/sbin/refresh-flow-insights-kerberos
chown root:root /usr/local/sbin/refresh-flow-insights-kerberos
chown -R flow-insights-api:flow-insights-api /var/lib/flow-insights-api
```

Create `/etc/systemd/system/flow-insights-kerberos.service`:

```ini
[Unit]
Description=Refresh flow-insights-api Kerberos ticket

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/refresh-flow-insights-kerberos
User=root
```

Create `/etc/systemd/system/flow-insights-kerberos.timer`:

```ini
[Unit]
Description=Refresh flow-insights-api Kerberos ticket every four hours

[Timer]
OnBootSec=1min
OnUnitActiveSec=4h
Persistent=true
Unit=flow-insights-kerberos.service

[Install]
WantedBy=timers.target
```

Enable and verify it:

```sh
systemctl daemon-reload
systemctl enable --now flow-insights-kerberos.timer
systemctl status flow-insights-kerberos.timer
systemctl start flow-insights-kerberos.service
journalctl -u flow-insights-kerberos.service
```

Configure `flow-insights-api` to use the same cache:

```ini
KRB5_CONFIG=/etc/krb5.conf
KRB5CCNAME=/var/lib/flow-insights-api/krb5cc
```

### Password: Linux cron or systemd

Password-based renewal should be avoided for unattended deployments. If it is temporarily required,
do not place the password in a shell script or cron line.

Use a root-readable credential file with a mode such as `0600`, and have a service account wrapper
read it securely:

```sh
printf '%s\n' 'YourActiveDirectoryPassword' |
  runuser -u flow-insights-api -- kinit svc_flow_insights@EXAMPLE.COM
```

For cron, invoke a protected script every four hours:

```sh
sudo -u flow-insights-api crontab -e
```

```cron
0 */4 * * * /usr/local/sbin/refresh-flow-insights-kerberos >/dev/null 2>&1
```

The script should read the password from a protected file or secret manager and should not write the
password to logs or process arguments. Replace password-based renewal with a keytab as soon as
the keytab has been generated and validated.

### FreeBSD cron

Install the Kerberos tools and run the same refresh script under the `flow-insights-api` account:

```sh
sudo -u flow-insights-api kinit -kt /usr/local/etc/flow-insights-api/flow-insights.keytab \
  svc_flow_insights@EXAMPLE.COM
```

Add an entry to the service account's cron table:

```sh
crontab -u flow-insights-api -e
```

```cron
0 */4 * * * /usr/local/bin/refresh-flow-insights-kerberos
```

Example `/usr/local/bin/refresh-flow-insights-kerberos`:

```sh
#!/bin/sh
set -eu

export KRB5_CONFIG=/usr/local/etc/krb5.conf
export KRB5CCNAME=FILE:/var/db/flow-insights-api/krb5cc

if ! kinit -R; then
    kinit -kt /usr/local/etc/flow-insights-api/flow-insights.keytab \
        svc_flow_insights@EXAMPLE.COM
fi
klist -f
```

Create the cache directory and restrict it:

```sh
install -d -o flow-insights-api -g flow-insights-api -m 700 \
  /var/db/flow-insights-api
chmod 600 /usr/local/etc/flow-insights-api/flow-insights.keytab
chown root:flow-insights-api \
  /usr/local/etc/flow-insights-api/flow-insights.keytab
```

### Docker sidecar

The included `docker-compose.ad-sidecar.yml` already performs renewal every four hours. It:

1. Acquires the ticket with a mounted keytab or `AD_PASSWORD`.
2. Writes `KRB5CCNAME=/krb5cache/krb5cc_1000`.
3. Runs `kinit -R` in a loop.
4. Re-acquires from the keytab or password if renewal fails.

For a keytab-only deployment, mount the keytab and remove `AD_PASSWORD`:

```yaml
services:
  krb5-sidecar:
    environment:
      AD_PASSWORD: ""
    volumes:
      - ./docker/flow-insights.keytab:/etc/krb5.keytab:ro
```

No external cron is needed for the Docker sidecar itself. Health and renewal logs should be monitored:

```sh
docker compose -f docker-compose.ad-sidecar.yml ps
docker compose -f docker-compose.ad-sidecar.yml logs --tail 100 krb5-sidecar
docker compose -f docker-compose.ad-sidecar.yml exec krb5-sidecar klist -f
```

If the sidecar container restarts, it acquires a new ticket on startup.

## Docker

Docker containers do not inherit the Windows host login or ticket cache. A Linux container needs one of:

- a shared Kerberos ticket cache from a sidecar,
- a mounted keytab,
- or a SQL username/password DSN.

The recommended unattended pattern is a Kerberos sidecar that acquires and renews a keytab/TGT and
writes the credential cache to an in-memory shared volume.

Example compose variables:

```ini
AD_DOMAIN=EXAMPLE
AD_REALM=EXAMPLE.COM
AD_USER=svc_flow_insights
AD_PASSWORD=
AD_DC_HOST=dc.example.com
FLOW_INSIGHTS_DSN=sqlserver://sql.example.com:1433?database=PROTO&Authentication=ActiveDirectoryIntegrated&trustServerCertificate=true
```

The sidecar mounts `krb5.conf` and `/krb5cache`, and the API mounts the same cache read-only:

```yaml
services:
  krb5-sidecar:
    image: alpine:3.21
    environment:
      AD_REALM: "${AD_REALM:-EXAMPLE.COM}"
      AD_USER: "${AD_USER:-svc_flow_insights}"
      AD_PASSWORD: "${AD_PASSWORD:-}"
      KRB5CCNAME: "/krb5cache/krb5cc_1000"
    volumes:
      - ./docker/krb5.conf:/etc/krb5.conf:ro
      - krb5_cache:/krb5cache

  flow-insights-api:
    environment:
      KRB5CCNAME: "/krb5cache/krb5cc_1000"
      KRB5_CONFIG: "/etc/krb5.conf"
      AD_REALM: "${AD_REALM:-EXAMPLE.COM}"
      FLOW_INSIGHTS_DSN: "${FLOW_INSIGHTS_DSN}"
    volumes:
      - ./docker/krb5.conf:/etc/krb5.conf:ro
      - krb5_cache:/krb5cache:ro

volumes:
  krb5_cache:
    driver: local
    driver_opts:
      type: tmpfs
      device: tmpfs
      o: "size=16m,mode=1777"
```

Use an optional keytab mount in the sidecar instead of `AD_PASSWORD`:

```yaml
volumes:
  - ./docker/flow-insights.keytab:/etc/krb5.keytab:ro
```

Generate the keytab from an appropriate domain-joined administration host or KDC and protect it:

```powershell
chmod 600 docker/flow-insights.keytab
```

## SQL Server SPN and DNS

The SQL Server hostname must resolve to a server with a valid `MSSQLSvc` SPN:

```text
MSSQLSvc/sql.example.com:1433
```

Verify with domain tools:

```powershell
setspn -L <sql-service-account-or-computer>
```

The Linux container must resolve the AD domain controller and KDC. Verify:

```sh
getent hosts dc.example.com
klist -f
```

Use literal hostnames and a valid server SPN. Avoid host-gateway mappings for the domain controller
unless the domain controller truly runs at that address.

## Verification

Inside the sidecar:

```sh
klist -f
kvno MSSQLSvc/sql.example.com:1433
```

Inside or through `flow-insights-api`, test the source:

```text
POST /api/v1/sources/{source_id}/test
```

For a direct SQL check, use a read-only named source and query:

```sql
SELECT SYSTEM_USER, ORIGINAL_LOGIN(), DB_NAME(), APP_NAME();
```

`SYSTEM_USER` should show the SQL login identity associated with the Kerberos principal. An empty or
unexpected login indicates that the ticket, SPN, realm, DSN, or database role is misconfigured.

## Troubleshooting

- **Ticket not found:** set `KRB5CCNAME` and verify `klist -f`.
- **Preauthentication failed:** verify the principal, realm, password/keytab encryption, and clock sync.
- **Cannot obtain service ticket:** verify the `MSSQLSvc` SPN and SQL Server hostname/DNS.
- **Login failed for user:** check `authenticator=krb5`, ticket cache/keytab, and SQL Server permissions.
- **KDC unreachable:** verify TCP/UDP 88 reachability and `/etc/krb5.conf`.
- **Sidecar cache not visible:** verify the tmpfs mount and `KRB5CCNAME` paths match exactly.
- **Windows host ticket not visible in Docker:** KRB5 tickets are not inherited; acquire tickets inside the sidecar or mount a keytab.

## Security recommendations

- Prefer keytabs or managed identities over passwords.
- Never put `AD_PASSWORD` or a keytab in source control.
- Use read-only SQL accounts for reporting.
- Restrict the Kerberos cache and keytab to the service identity.
- Renew tickets or keytab sessions automatically.
- Use TLS/mTLS between clients and `flow-insights-api`.
- Set `FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT=true` only when every HTTPS client must present a
  verified enterprise client certificate.
