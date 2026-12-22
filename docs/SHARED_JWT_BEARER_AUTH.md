# Shared JWT / Bearer Authentication Guide (`flow-api`, `flow-insights-api`, `flow-ui`)

This guide explains how **`flow-api`**, **`flow-insights-api`**, and **`flow-ui`** share a single `Authorization: Bearer` JWT authentication flow so users sign in once in FlowUI and seamlessly access both Pipeline Studio (`flow-api`) and Flow Insights (`flow-insights-api`).

---

## 1. Architecture Overview

- **`flow-api`** is the **token issuer** and primary pipeline API. It authenticates users via local credentials (`POST /api/v1/auth/login`), Active Directory credentials (`POST /api/v1/auth/login`), or Browser Windows Negotiate SSO assertions (`POST /api/v1/auth/sso-exchange`), mints signed HS256 Bearer JWTs, refreshes them (`POST /api/v1/auth/refresh`), and revokes them on logout (`POST /api/v1/auth/logout`).
- **`flow-insights-api`** is a **resource server**. It validates the exact same Bearer JWT using the shared signing key(s), checks token revocation in the shared `flow_api_token_state` table, and maps the user's (or AD group's) FlowAPI permission in `flow_api_users` to Insights reporting roles.
- **`flow-ui`** stores the active Bearer JWT and expiration timestamp in a circuit-scoped `AuthSessionStore`. A shared `FlowAuthHeaderHandler` automatically attaches `Authorization: Bearer <token>` to both `FlowApiClient` and `FlowInsightsClient`, proactively refreshes tokens before expiry, retries once on `401`, and clears credentials on logout.

```mermaid
sequenceDiagram
    participant User as Browser / User
    participant UI as flow-ui (AuthSessionStore + FlowAuthHeaderHandler)
    participant API as flow-api (Issuer)
    participant Insights as flow-insights-api (Resource)
    participant DB as Shared Auth DB (flow_api_users, flow_api_token_state)

    User->>UI: Sign in (Local / AD / Browser Negotiate SSO)
    UI->>API: POST /api/v1/auth/login or /api/v1/auth/sso-exchange
    API->>DB: Verify user / AD group permission
    API-->>UI: { token (HS256 JWT), expires_at }
    UI->>UI: Save Bearer JWT + expires_at in AuthSessionStore

    UI->>API: Pipeline Studio request (Authorization: Bearer <jwt>)
    API-->>UI: 200 OK

    UI->>Insights: Insights request (Authorization: Bearer <jwt>)
    Insights->>DB: Check jti revocation & resolve reporting roles
    Insights-->>UI: 200 OK

    Note over UI,API: Within 5m of exp (or on 401): POST /api/v1/auth/refresh
    User->>UI: Logout
    UI->>API: POST /api/v1/auth/logout
    API->>DB: Insert jti (token_kind='jwt_revoke')
    UI->>UI: Clear AuthSessionStore
```

---

## 2. Shared JWT Contract

| Field | Value / Rule |
|---|---|
| **HTTP Header** | `Authorization: Bearer <jwt>` (scheme matched case-insensitively) |
| **Signing Algorithm** | `HS256` |
| **Header `kid`** | Active key ID (default: `"primary"`). Used to look up the verification key during rotation. |
| **Issuer (`iss`)** | `"FlowAPI"` |
| **Audience (`aud`)** | `["flow-api", "flow-insights-api"]` (omitted `aud` is accepted for backward compatibility with older `flow-api` binaries) |
| **Subject (`sub`)** | Canonical username (local username or `DOMAIN\user`) |
| **Token ID (`jti`)** | Unique random ID used for logout revocation in `flow_api_token_state` |
| **Timestamps (`iat`, `nbf`, `exp`)** | `exp` is required (default TTL `1h`). Both `nbf` and `exp` allow `30s` clock-skew leeway. |
| **Custom Claims** | `auth_src` (`"local"` or `"ad"`), `groups` (AD group memberships when `auth_src == "ad"`) |

### FlowAPI Permission to Insights Role Mapping

`flow-insights-api` resolves the highest-ranked active permission for the token's `sub` and `groups` from `flow_api_users`:

| `flow_api_users.permission` | Insights Role | Capabilities |
|---|---|---|
| `all`, `admin`, `*` | `insights_admin` | Full dashboard, source, query, and export access |
| `write`, `read-write`, `upload` | `insights_builder` | View/create/update dashboards, execute queries, export |
| `read-only`, `read`, `viewer`, `template-viewer`, `template-admin` | `insights_viewer` | View dashboards and sources |
| `execution-only`, `scoped`, `granular`, `acl` | *(none)* | Pipeline-only; `flow-insights-api` returns `403 Forbidden` |

---

## 3. Shared Signing Key & Key Rotation

Both `flow-api` and `flow-insights-api` support the exact same `FLOW_JWT_*` environment variables (with service-specific legacy fallbacks):

| Variable | Purpose | Legacy Fallback |
|---|---|---|
| `FLOW_JWT_SIGNING_KEY` | Single shared HS256 secret (minimum 32 random bytes recommended) | `flow-api`: `FLOW_API_JWT_SECRET`<br>`flow-insights-api`: `FLOW_INSIGHTS_JWT_SIGNING_KEY` |
| `FLOW_JWT_SIGNING_KEY_FILE` | Path to a `0640`/`0600` file containing the HS256 secret | `flow-api`: `FLOW_API_JWT_SECRET_FILE`<br>`flow-insights-api`: `FLOW_INSIGHTS_JWT_SIGNING_KEY_FILE` |
| `FLOW_JWT_KEY_ID` | Active `kid` used when signing (default: `primary`) | `flow-api`: `FLOW_API_JWT_KEY_ID`<br>`flow-insights-api`: `FLOW_INSIGHTS_JWT_KEY_ID` |
| `FLOW_JWT_SIGNING_KEYS` | JSON object mapping `kid` -> secret (e.g. `{"k1":"...","k2":"..."}`) | `flow-insights-api`: `FLOW_INSIGHTS_JWT_SIGNING_KEYS` |
| `FLOW_JWT_SIGNING_KEYS_FILE` | Path to a `0640`/`0600` JSON file containing the `kid` -> secret map | `flow-insights-api`: `FLOW_INSIGHTS_JWT_SIGNING_KEYS_FILE` |

> **Important:** If no signing key is configured on `flow-api`, it generates an ephemeral per-process secret at startup. `flow-insights-api` **cannot** validate tokens signed with an ephemeral secret. Always configure a shared `FLOW_JWT_SIGNING_KEY` (or key file/ring) on both APIs.

### Generating a Shared Secret

Linux / macOS / FreeBSD:

```sh
openssl rand -base64 48 > /etc/flow-shared/jwt.key
chmod 0640 /etc/flow-shared/jwt.key
```

PowerShell (Windows):

```powershell
$bytes = New-Object byte[] 48
[System.Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
[Convert]::ToBase64String($bytes)
```

### Zero-Downtime Key Rotation

1. Add the new key (`k2`) to `FLOW_JWT_SIGNING_KEYS_FILE` (keeping `k1` present) on **both** `flow-insights-api` and `flow-api`, while keeping `FLOW_JWT_KEY_ID=k1`:
   ```json
   {
     "k1": "<old-secret>",
     "k2": "<new-secret>"
   }
   ```
2. Restart/reload `flow-insights-api` first so it recognizes `k2`, then switch `FLOW_JWT_KEY_ID=k2` on `flow-api` and restart it. New tokens are now signed with `kid: "k2"` while existing `k1` tokens continue to validate.
3. After `FLOW_API_TOKEN_TTL` (default `1h`) has elapsed, remove `k1` from the key ring on both services.

---

## 4. Setup: `flow-api`

Configure `/etc/flow-api/flow-api.env` (or `/usr/local/etc/flow-api/flow-api.env` on BSD):

```ini
FLOW_API_ADDR=":8080"
FLOW_API_DSN="sqlserver://sql.example.com:1433?database=FLOW_DB&Authentication=ActiveDirectoryIntegrated&trustServerCertificate=true"

# Shared JWT signing configuration (must match flow-insights-api)
FLOW_JWT_SIGNING_KEY_FILE="/etc/flow-api/jwt.key"
FLOW_JWT_KEY_ID="primary"
FLOW_API_TOKEN_TTL="1h"

# Optional: Enable Browser Negotiate SSO assertion exchange with FlowUI
# Generate with: FlowAPI -gen-sso-keys
# FLOW_UI_SSO_PUBLIC_KEY_FILE="/etc/flow-api/tls/sso-public.pem"
```

Ensure the `flow_api_token_state` table exists in `FLOW_API_DSN` so logout revocations are persisted and visible to `flow-insights-api` (run `FlowAPI -print-ddl <dialect>` if upgrading an older database).

---

## 5. Setup: `flow-insights-api`

Configure `/etc/flow-insights-api/flow-insights-api.env` (or `/usr/local/etc/flow-insights-api/flow-insights-api.env` on BSD):

```ini
FLOW_INSIGHTS_ADDR=":8081"

# Must point to the same database containing flow_api_users and flow_api_token_state
FLOW_INSIGHTS_DSN="sqlserver://sql.example.com:1433?database=FLOW_DB&Authentication=ActiveDirectoryIntegrated&trustServerCertificate=true"
FLOW_INSIGHTS_REPORTING_DSN=""

# Hybrid mode: accepts both Authorization: Bearer (FlowUI JWT) and HTTP Basic Auth
# Use "JWT" to allow Bearer JWTs only, or "ApiBasic" for Basic Auth only.
FLOW_INSIGHTS_AUTH_MODE="Auto"

# Shared JWT signing configuration (must match flow-api)
FLOW_JWT_SIGNING_KEY_FILE="/etc/flow-insights-api/jwt.key"
FLOW_JWT_KEY_ID="primary"
```

### Auth Mode Behavior

| `FLOW_INSIGHTS_AUTH_MODE` | Behavior |
|---|---|
| `Auto` *(recommended default)* | Accepts `Authorization: Bearer <jwt>` first, or `Authorization: Basic` if no Bearer token is sent. Matches `flow-api`. |
| `JWT` (or `Bearer`) | Strictly requires a valid Bearer JWT issued by `flow-api`. |
| `ApiBasic` (or `Basic`) | Strictly requires HTTP Basic credentials verified against `flow_api_users`. |

---

## 6. Setup: `flow-ui`

Configure `flow-ui`'s environment file (e.g. `/etc/flow-ui/flow-ui.env` or Windows service environment):

```ini
# Backend API endpoints
FLOW_API_URL="https://api.example.com:8080"
FLOW_INSIGHTS_API_URL="https://insights.example.com:8081"

# UI authentication mode:
#   ApiBasic           -> Local username/password (POST /api/v1/auth/login -> Bearer JWT)
#   Windows            -> Browser Negotiate SSO (POST /api/v1/auth/sso-exchange -> Bearer JWT)
#   WindowsCredentials -> Interactive AD credentials (POST /api/v1/auth/login -> Bearer JWT)
FLOW_UI_AUTH_MODE="ApiBasic"

# Required only when using Browser Negotiate SSO (FLOW_UI_AUTH_MODE=Windows):
# FLOW_UI_NEGOTIATE_SSO="true"
# FLOW_UI_SSO_PRIVATE_KEY_FILE="/etc/flow-ui/tls/sso-private.pem"

# Optional TLS / mTLS for outbound calls to flow-api and flow-insights-api:
# FLOW_API_CA_CERT_PATH="/etc/flow-ui/tls/enterprise-ca.crt"
# FLOW_API_CLIENT_CERT_PATH="/etc/flow-ui/tls/flow-ui-client.pfx"
# FLOW_INSIGHTS_CA_CERT_PATH="/etc/flow-ui/tls/enterprise-ca.crt"
# FLOW_INSIGHTS_CLIENT_CERT_PATH="/etc/flow-ui/tls/flow-insights-client.pfx"
```

`flow-ui` **never needs** `FLOW_JWT_SIGNING_KEY`—it treats the Bearer JWT as an opaque token issued by `flow-api`.

### How FlowUI Shares and Refreshes the Token

1. When a user signs in (via local login, AD credentials, or Browser Negotiate SSO), `flow-api` returns `{ token, expires_at, authenticated_as, permission, groups }`.
2. `flow-ui` saves `token` and `expires_at` in the circuit-scoped `AuthSessionStore`.
3. Every request made by `FlowApiClient` (`FLOW_API_URL`) and `FlowInsightsClient` (`FLOW_INSIGHTS_API_URL`) passes through `FlowAuthHeaderHandler`, which:
   - Attaches `Authorization: Bearer <token>` automatically.
   - Proactively calls `POST /api/v1/auth/refresh` on `flow-api` when `< 5 minutes` remain before `expires_at` (coalescing concurrent requests behind a lock).
   - On `401 Unauthorized`, attempts a single refresh and retries safe requests once; if refresh fails with `401`, clears the session.
4. Navigating directly to `/insights` (or `/dashboard`) automatically triggers `TryAutoLoginAsync()` for Windows SSO and loads dashboards as soon as authentication succeeds.
5. Clicking **Logout** calls `POST /api/v1/auth/logout` on `flow-api` (recording the `jti` in `flow_api_token_state`) and clears `AuthSessionStore`, immediately invalidating access to both APIs.

---

## 7. Docker Compose Example

```yaml
services:
  flow-api:
    image: flow-api:latest
    ports:
      - "8080:8080"
    environment:
      FLOW_API_DSN: "${SHARED_AUTH_DSN}"
      FLOW_JWT_SIGNING_KEY: "${FLOW_JWT_SIGNING_KEY}"
      FLOW_JWT_KEY_ID: "primary"
      FLOW_API_TOKEN_TTL: "1h"

  flow-insights-api:
    image: flow-insights-api:latest
    ports:
      - "8081:8081"
    environment:
      FLOW_INSIGHTS_DSN: "${SHARED_AUTH_DSN}"
      FLOW_INSIGHTS_AUTH_MODE: "Auto"
      FLOW_JWT_SIGNING_KEY: "${FLOW_JWT_SIGNING_KEY}"
      FLOW_JWT_KEY_ID: "primary"

  flow-ui:
    image: flow-ui:latest
    ports:
      - "5185:5185"
    environment:
      FLOW_API_URL: "http://flow-api:8080"
      FLOW_INSIGHTS_API_URL: "http://flow-insights-api:8081"
      FLOW_UI_AUTH_MODE: "ApiBasic"
```

---

## 8. End-to-End Verification (`curl`)

Set your TLS/mTLS certificate paths (omit `--cert` and `--key` if client certificates are not required):

```sh
CA_CERT="/etc/flow-ui/tls/enterprise-ca.crt"
CLIENT_CERT="/etc/flow-ui/tls/flow-ui-client.crt"
CLIENT_KEY="/etc/flow-ui/tls/flow-ui-client.key"
FLOW_API_URL="https://api.example.com:8080"
FLOW_INSIGHTS_URL="https://insights.example.com:8081"
```

1. **Acquire a Bearer JWT from `flow-api`:**
   ```sh
   TOKEN=$(curl -fsS --cacert "$CA_CERT" --cert "$CLIENT_CERT" --key "$CLIENT_KEY" \
     -X POST "${FLOW_API_URL}/api/v1/auth/login" \
     -H "Content-Type: application/json" \
     -d '{"username":"admin","password":"YourPassword","provider":"local"}' \
     | jq -r '.token')
   ```

2. **Verify identity on `flow-api`:**
   ```sh
   curl -fsS --cacert "$CA_CERT" --cert "$CLIENT_CERT" --key "$CLIENT_KEY" \
     "${FLOW_API_URL}/api/v1/auth/me" \
     -H "Authorization: Bearer $TOKEN"
   ```

3. **Verify the same token on `flow-insights-api`:**
   ```sh
   curl -fsS --cacert "$CA_CERT" --cert "$CLIENT_CERT" --key "$CLIENT_KEY" \
     "${FLOW_INSIGHTS_URL}/api/v1/auth/me" \
     -H "Authorization: Bearer $TOKEN"

   curl -fsS --cacert "$CA_CERT" --cert "$CLIENT_CERT" --key "$CLIENT_KEY" \
     "${FLOW_INSIGHTS_URL}/api/v1/dashboards" \
     -H "Authorization: Bearer $TOKEN"
   ```

4. **Test token refresh:**
   ```sh
   NEW_TOKEN=$(curl -fsS --cacert "$CA_CERT" --cert "$CLIENT_CERT" --key "$CLIENT_KEY" \
     -X POST "${FLOW_API_URL}/api/v1/auth/refresh" \
     -H "Authorization: Bearer $TOKEN" | jq -r '.token')
   ```

5. **Verify cross-service logout revocation:**
   ```sh
   curl -fsS --cacert "$CA_CERT" --cert "$CLIENT_CERT" --key "$CLIENT_KEY" \
     -X POST "${FLOW_API_URL}/api/v1/auth/logout" \
     -H "Authorization: Bearer $NEW_TOKEN"

   # Must return 401 Unauthorized on flow-insights-api as well:
   curl -i --cacert "$CA_CERT" --cert "$CLIENT_CERT" --key "$CLIENT_KEY" \
     "${FLOW_INSIGHTS_URL}/api/v1/dashboards" \
     -H "Authorization: Bearer $NEW_TOKEN"
   ```

---

## 9. Troubleshooting

| Symptom | Likely Cause | Fix |
|---|---|---|
| `flow-api` accepts JWT, but `flow-insights-api` returns `401` | Mismatched signing keys, or `flow-api` is using an ephemeral random secret | Set the exact same `FLOW_JWT_SIGNING_KEY` (or key file/ring) and `FLOW_JWT_KEY_ID` on both services. |
| `flow-insights-api` returns `401` on Bearer token when Basic Auth works | `FLOW_INSIGHTS_AUTH_MODE` is set to `ApiBasic` | Set `FLOW_INSIGHTS_AUTH_MODE=Auto` (or `JWT`). |
| `flow-insights-api` returns `403 Forbidden` (`no reporting role is assigned`) | User has a pipeline-only role (`execution-only`, `scoped`) or is missing from `flow_api_users` | Grant `read-only`, `write`, or `all` to the user or one of their AD groups in `flow_api_users`. |
| `unknown JWT key ID` error during rotation | `flow-api` switched `FLOW_JWT_KEY_ID` before `flow-insights-api` loaded the new key | Add the new key to `FLOW_JWT_SIGNING_KEYS(_FILE)` on `flow-insights-api` before activating it on `flow-api`. |
| Logged-out JWT still accepted by `flow-insights-api` | `flow-insights-api` points to a different database than `flow-api`, or `flow_api_token_state` table is missing | Point `FLOW_INSIGHTS_DSN` to the same auth DB as `FLOW_API_DSN` and ensure `flow_api_token_state` exists. |
| Token rejected immediately after issuance | Host clock drift exceeding `30s` between `flow-api` and `flow-insights-api` | Synchronize host clocks with NTP / Chrony. |
