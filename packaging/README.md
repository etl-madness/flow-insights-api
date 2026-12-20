# flow-insights-api Packaging

The packaging layout mirrors `../flow-api/packaging`.

## Supported targets

- Linux: `.deb`, `.rpm`, and Arch `.pkg.tar.zst`
- macOS: `.pkg`
- FreeBSD: `.pkg`
- OpenBSD: `.tgz`
- Windows: `.zip`, `.msi`, and WinGet YAML
- Docker and Docker Compose
- systemd, OpenRC, SysVinit, launchd, FreeBSD rc, OpenBSD rc.d, and Windows SCM
- environment templates, profiles, man pages, and service documentation

## Build targets

```sh
./packaging/scripts/build-all.sh host
./packaging/scripts/build-all.sh all amd64
./packaging/scripts/build-all.sh deb amd64
./packaging/scripts/build-all.sh rpm arm64
./packaging/scripts/build-all.sh arch amd64
./packaging/scripts/build-all.sh macos universal
./packaging/scripts/build-all.sh freebsd amd64
./packaging/scripts/build-all.sh openbsd amd64
./packaging/scripts/build-all.sh windows arm64
```

PowerShell:

```powershell
.\packaging\scripts\Build-Packages.ps1 -Target stage-all -Arch amd64
.\packaging\scripts\Build-Packages.ps1 -Target windows -Arch amd64
.\packaging\scripts\Build-Packages.ps1 -Target msi -Arch amd64
.\packaging\scripts\Build-Packages.ps1 -Target zip -Arch amd64
```

Build-time table/schema overrides may use `FLOW_EXTRA_LDFLAGS`. Runtime overrides use
`-tables-config` or `FLOW_INSIGHTS_TABLES_CONFIG`.

TLS/mTLS environment variables are included in the platform environment templates:

```text
FLOW_INSIGHTS_TLS_CERT
FLOW_INSIGHTS_TLS_KEY
FLOW_INSIGHT_API_TLS_CLIENT_CA
FLOW_INSIGHT_API_TLS_REQUIRE_CLIENT_CERT=false
```

## Kerberos ticket refresh helper

Unix packages bundle `/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh`
for bare-metal/VM Active Directory Kerberos TGT renewal and optional nested AD group lookups:

```sh
# One-shot TGT renewal (for cron, systemd timers, or ExecStartPre):
/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh --once

# Continuous renewal loop (every KRB5_RENEW_INTERVAL_SEC, default 14400s):
/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh --loop
```
