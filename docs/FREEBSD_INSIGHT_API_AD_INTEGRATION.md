# FreeBSD Active Directory and TLS Integration for flow-insights-api

This guide configures `flow-insights-api` on FreeBSD for:

- Enterprise TLS server certificates issued by Windows Server Certificate Authority.
- Optional or mandatory mutual TLS.
- Kerberos-authenticated outbound SQL Server sources.
- Keytab-based unattended ticket renewal.
- Read-only reporting database access.

This guide does not configure FlowAPI, FlowUI browser Negotiate authentication, FlowAPI JWT signing,
FlowAPI pipeline ACLs, or FlowAPI SSO assertions.

`flow-insights-api` has no browser Negotiate/HTTP Kerberos login. It authenticates reporting users with:

- `FLOW_INSIGHTS_AUTH_MODE=JWT`, validating a FlowAPI-issued HS256 Bearer JWT.
- `FLOW_INSIGHTS_AUTH_MODE=ApiBasic`, validating Basic credentials against the FlowAPI user table.

Kerberos is needed only for outbound SQL Server connections using
`Authentication=ActiveDirectoryIntegrated`.

## Package Requirements

`Install MIT Kerberos & OpenLDAP GSSAPI Client on FreeBSD`

FreeBSD includes Heimdal Kerberos in the base system (`/usr/bin/kinit`), but installing MIT `krb5` and OpenLDAP SASL/GSSAPI from `pkg` ensures full compatibility with Active Directory and dynamic nested AD group resolution (`ldapsearch -Y GSSAPI`):

```sh
sudo pkg install krb5 openldap26-client cyrus-sasl-gssapi openssl
```

`Package Development Tools if Building from Source`

If you plan on building `flow-insights-api` from source, install Go and the required build tools:

```sh
sudo pkg install go127
ln -s /usr/local/bin/go127 /usr/local/bin/go
```

## 1. Design and certificate names

Example hosts:

```text
insights.example.com
sql.example.com
dc.example.com
```

Create separate TLS material for the service:

```text
insights-server.crt
insights-server.key
enterprise-ca.crt
flow-insights-client.crt
flow-insights-client.key
```

The server certificate SAN must contain `insights.example.com`.

## 2. Prepare a Windows Enterprise CA template

On the Windows CA:

1. Open `certtmpl.msc`.
2. Duplicate the Web Server template.
3. Set the display name to `Linux-FreeBSD Flow Insights`.
4. Set Compatibility to Windows Server 2016 or later.
5. Select **Supply in the request** for the subject name.
6. Include **Server Authentication** (`1.3.6.1.5.5.7.3.2`).
7. Publish the template and grant enrollment permission.
8. Export the Enterprise Root/Issuing CA as Base-64 PEM and name it `enterprise-ca.cer`.

For a dedicated mTLS client certificate template:

1. Duplicate a suitable User or Web Server template.
2. Set the display name to `Flow Insights Client Auth`.
3. Include **Client Authentication** (`1.3.6.1.5.5.7.3.2`).
4. Publish it for enrollment.
5. Protect private keys under restricted service or workstation storage.

## 3. Generate the server certificate CSR on FreeBSD

Create a restricted directory:

```sh
sudo mkdir -p /usr/local/etc/flow-insights-api/tls
sudo chmod 0750 /usr/local/etc/flow-insights-api/tls
cd /usr/local/etc/flow-insights-api/tls
```

Create `insights-server.cnf`:

```ini
[req]
default_bits       = 2048
prompt             = no
default_md         = sha256
req_extensions     = req_ext
distinguished_name = dn

[dn]
C  = US
ST = NC
L  = Raleigh
O  = EXAMPLE
OU = IT
CN = insights.example.com

[req_ext]
subjectAltName = @alt_names

[alt_names]
DNS.1 = insights.example.com
DNS.2 = insights
```

Generate the key and CSR:

```sh
sudo openssl req -new -nodes \
  -keyout insights-server.key \
  -out insights-server.csr \
  -config insights-server.cnf
sudo chmod 600 insights-server.key
sudo chown root:flow-insights-api insights-server.key
```

Verify the SAN:

```sh
openssl req -text -noout -verify -in insights-server.csr |
  grep -A 2 "Subject Alternative Name"
```

Copy `insights-server.csr` to the Windows CA and issue it. On Windows:

```powershell
certreq -submit -attrib "CertificateTemplate:<InternalTemplateName>" insights-server.csr insights-server.cer
```

Replace `<InternalTemplateName>` with the CA template's internal name. Use `certutil -catemplates`
to verify it.

Copy `insights-server.cer` and `enterprise-ca.cer` to the FreeBSD host.

## 4. Install the server chain

Build a full-chain file if required:

```sh
sudo sh -c 'cat insights-server.cer enterprise-ca.cer > insights-server-fullchain.crt'
sudo certctl rehash
sudo cp enterprise-ca.cer \
  /usr/local/share/certs/enterprise-ca.crt
```

Configure `flow-insights-api`:

```ini
FLOW_INSIGHTS_TLS_CERT=/usr/local/etc/flow-insights-api/tls/insights-server-fullchain.crt
FLOW_INSIGHTS_TLS_KEY=/usr/local/etc/flow-insights-api/tls/insights-server.key
```

Restart `flow-insights-api` after installing or renewing the certificate.

## 5. Configure optional or mandatory mTLS

`flow-insights-api` uses these variables:

```text
FLOW_INSIGHT_API_TLS_CLIENT_CA
FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT
```

Optional client certificates:

```ini
FLOW_INSIGHT_API_TLS_CLIENT_CA=/usr/local/etc/flow-insights-api/tls/enterprise-ca.crt
FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT=false
```

With `false`, a client certificate is verified if presented. Clients without certificates can still
connect.

Mandatory client certificates:

```ini
FLOW_INSIGHT_API_TLS_CLIENT_CA=/usr/local/etc/flow-insights-api/tls/enterprise-ca.crt
FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT=true
```

With `true`, every HTTPS request must present a certificate that verifies against the configured
client CA. Startup fails if the CA is missing or invalid.

CLI equivalents:

```sh
flow-insights-api \
  -tls-cert /usr/local/etc/flow-insights-api/tls/insights-server-fullchain.crt \
  -tls-key /usr/local/etc/flow-insights-api/tls/insights-server.key \
  -tls-client-ca /usr/local/etc/flow-insights-api/tls/enterprise-ca.crt \
  -tls-require-client-cert
```

Client certificates must include:

- Extended Key Usage: Client Authentication (`1.3.6.1.5.5.7.3.2`)
- Key Usage: Digital Signature

## 6. Issue an mTLS client certificate

Create `flow-insights-client.cnf`:

```ini
[req]
default_bits       = 2048
prompt             = no
default_md         = sha256
req_extensions     = req_ext
distinguished_name = dn

[dn]
C  = US
ST = NC
L  = Raleigh
O  = EXAMPLE
OU = IT
CN = flow-insights-client

[req_ext]
keyUsage         = critical, digitalSignature
extendedKeyUsage = clientAuth
```

Generate and sign the CSR:

```sh
openssl req -new -nodes \
  -keyout flow-insights-client.key \
  -out flow-insights-client.csr \
  -config flow-insights-client.cnf

chmod 600 flow-insights-client.key
```

On Windows:

```powershell
certreq -submit -attrib "CertificateTemplate:<FlowInsightsClientTemplate>" flow-insights-client.csr flow-insights-client.cer
```

Bundle a PKCS#12 client certificate when needed:

```sh
openssl pkcs12 -export \
  -inkey flow-insights-client.key \
  -in flow-insights-client.cer \
  -certfile enterprise-ca.cer \
  -out flow-insights-client.pfx
```

Verify an HTTPS call:

```sh
curl --cacert enterprise-ca.crt \
  --cert flow-insights-client.cer \
  --key flow-insights-client.key \
  https://insights.example.com:8081/api/v1/health
```

For optional mTLS, omit `--cert` and `--key`.

## 7. Configure Kerberos for SQL Server

Install Kerberos:

```sh
sudo pkg install krb5
```

Configure `/etc/krb5.conf`:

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

Set the service environment:

```ini
KRB5_CONFIG=/etc/krb5.conf
KRB5CCNAME=FILE:/var/db/flow-insights-api/krb5cc
AD_REALM=EXAMPLE.COM
FLOW_INSIGHTS_DSN=sqlserver://sql.example.com:1433?database=PROTO&Authentication=ActiveDirectoryIntegrated&trustServerCertificate=true
```

### Setup Unattended via Keytab on FreeBSD (`cron`)
  A keytab file stores a pre-derived Kerberos key for `SVC_FLOW_INSIGHTS@EXAMPLE.COM` so `kinit -kt` can acquire tickets without prompting for a password. You can create it in one of two ways:

  1. **Directly on FreeBSD using MIT `ktutil` (run as your normal FreeBSD user or `root`; no AD Domain Admin rights needed):**
     *(Always include `-f` so `ktutil` fetches the exact case-sensitive AES salt from the Active Directory KDC, or add a second `rc4-hmac` entry if AES256 is not enabled on the AD account):*

     ```sh
     /usr/local/bin/ktutil
     ```

     Inside the `ktutil:` prompt, run:

     ```text
     addent -password -p SVC_FLOW_INSIGHTS@EXAMPLE.COM -k 1 -f
     (enter password for SVC_FLOW_INSIGHTS@EXAMPLE.COM)
     addent -password -p SVC_FLOW_INSIGHTS@EXAMPLE.COM -k 1 -e rc4-hmac
     (enter password for SVC_FLOW_INSIGHTS@EXAMPLE.COM)
     wkt ./EXAMPLE.keytab
     quit
     ```

 2. **Setting Permissions**: Once created, install the keytab with `0640` permissions for the `flow-insights-api` user:

  ```sh
  sudo install -o root -g flow-insights-api -m 0640 ./EXAMPLE.keytab /usr/local/etc/flow-insights-api/flow-insights.keytab
  rm -f ./EXAMPLE.keytab
  ```

### Schedule Automatic 4-Hour Ticket Renewal on FreeBSD (`cron`)

FreeBSD `cron(8)` scans `/etc/cron.d` by default, while `/usr/local/etc/cron.d` is not pre-created by the base OS unless a port creates it. You can either place the drop-in file in `/etc/cron.d/flow-insights-api-krb5` (or create `/usr/local/etc/cron.d` first):

```sh
# Option 1: Use FreeBSD's base /etc/cron.d directory (exists out of the box)

0 */4 * * * flow-insights-api FLOW_INSIGHTS_ENV_FILE=/usr/local/etc/flow-insights-api/flow-insights-api.env /opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh --once >/var/log/flow-insights-api/krb5-refresh.log 2>&1 
 
```

```sh
sudo chmod 0644 /etc/cron.d/flow-insights-api-krb5

```
For unattended use, prefer a keytab:

```ini
KRB5_KTNAME=/usr/local/etc/flow-insights-api/flow-insights.keytab
```

The SQL Server hostname must resolve to a server with a valid SPN:

```text
MSSQLSvc/sql.example.com:1433
```

## 8. Acquire and refresh the Kerberos tickets

Password test:

```sh
sudo -u flow-insights-api kinit svc_flow_insights@EXAMPLE.COM
sudo -u flow-insights-api klist -f
```

Keytab:

```sh
sudo -u flow-insights-api kinit -kt \
  /usr/local/etc/flow-insights-api/flow-insights.keytab \
  svc_flow_insights@EXAMPLE.COM
```

Create `/usr/local/sbin/refresh-flow-insights-kerberos`:

```sh
#!/bin/sh
set -eu

export KRB5_CONFIG=/etc/krb5.conf
export KRB5CCNAME=FILE:/var/db/flow-insights-api/krb5cc

if ! kinit -R; then
    kinit -kt /usr/local/etc/flow-insights-api/flow-insights.keytab \
        svc_flow_insights@EXAMPLE.COM
fi

klist -f
```

Restrict the cache and keytab:

```sh
sudo install -d -o flow-insights-api -g flow-insights-api -m 700 \
  /var/db/flow-insights-api
sudo chmod 600 /usr/local/etc/flow-insights-api/flow-insights.keytab
sudo chown root:flow-insights-api \
  /usr/local/etc/flow-insights-api/flow-insights.keytab
```

Schedule renewal every four hours:

```sh
sudo crontab -e
```

```cron
0 */4 * * * /usr/local/sbin/refresh-flow-insights-kerberos
```

Prefer a keytab instead of storing a password in cron or shell scripts.

## 9. Verify Kerberos and SQL Server

Check DNS and Kerberos:

```sh
getent hosts sql.example.com
getent hosts dc.example.com
klist -f
kvno MSSQLSvc/sql.example.com:1433
```

Use a read-only reporting database role, then verify the session:

```sql
SELECT SYSTEM_USER, ORIGINAL_LOGIN(), DB_NAME(), APP_NAME();
```

Test the source through `flow-insights-api`:

```text
POST /api/v1/sources/{source_id}/test
```

An unexpected login indicates a ticket, SQL Server SPN, database permission, or DSN problem.

## 10. Troubleshooting

- **Ticket not found:** set `KRB5CCNAME` and verify `klist -f`.
- **Preauthentication failed:** verify realm, principal, keytab encryption, and clock synchronization.
- **Cannot obtain `MSSQLSvc` ticket:** verify DNS and the SQL Server SPN.
- **Login failed for user:** verify `authenticator=krb5`, cache/keytab, database permission, and DSN.
- **KDC unreachable:** verify `/usr/local/etc/krb5.conf` and TCP/UDP port 88.
- **mTLS handshake fails:** verify the client certificate EKU and CA bundle.
- **Mandatory mTLS startup fails:** set `FLOW_INSIGHT_API_TLS_CLIENT_CA` before enabling
  `FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT=true`.
- **Browser no client certificate prompt:** import a certificate signed by the configured client CA.
