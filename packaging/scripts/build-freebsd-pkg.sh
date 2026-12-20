#!/bin/sh
# Builds a FreeBSD (.pkg) package for ETL Madness flow-insights-api.
# Installs binary (flow-insights-api), man pages, SQL migrations, and docs
# under /opt/flow-insights-api, plus FreeBSD rc.d service script
# (/usr/local/etc/rc.d/flow_insights_api), environment sample
# (/usr/local/etc/flow-insights-api/flow-insights-api.env.sample),
# and PATH/MANPATH drop-ins.

set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=packaging/scripts/common.sh
. "${SCRIPT_DIR}/common.sh"

if ! command -v pkg >/dev/null 2>&1; then
    log_err "FreeBSD 'pkg' utility is required (run this script on FreeBSD)."
    exit 1
fi

RAW_VERSION=$(resolve_version)
# FreeBSD pkg-version(8) treats '-' as revision separator; normalize pre-releases.
FLOW_VERSION=$(printf '%s' "$RAW_VERSION" | tr '-' '.')
GOARCH_TARGET=$(normalize_goarch "${GOARCH:-${1:-}}")
if [ -z "${FREEBSD_MAJOR:-}" ]; then
    if [ "$(uname -s)" = "FreeBSD" ]; then
        FREEBSD_MAJOR=$(uname -r | cut -d. -f1)
    else
        FREEBSD_MAJOR="14"
    fi
fi

case "$GOARCH_TARGET" in
    amd64) FBSD_ARCH="amd64" ;;
    arm64) FBSD_ARCH="aarch64" ;;
    *)
        log_err "Unsupported FreeBSD architecture: $GOARCH_TARGET"
        exit 1
        ;;
esac

FBSD_ABI="FreeBSD:${FREEBSD_MAJOR}:${FBSD_ARCH}"
WORK_DIR="${BUILD_ROOT}/freebsd-${FBSD_ARCH}"
STAGE_DIR="${WORK_DIR}/stage"
META_DIR="${WORK_DIR}/meta"
PLIST_FILE="${WORK_DIR}/pkg-plist"

rm -rf "$WORK_DIR"
mkdir -p \
    "${STAGE_DIR}/opt/flow-insights-api/bin" \
    "${STAGE_DIR}/opt/flow-insights-api/share/man/man1" \
    "${STAGE_DIR}/opt/flow-insights-api/share/man/man5" \
    "${STAGE_DIR}/opt/flow-insights-api/share/sql" \
    "${STAGE_DIR}/opt/flow-insights-api/share/doc" \
    "${STAGE_DIR}/opt/flow-insights-api/share/services/freebsd" \
    "${STAGE_DIR}/opt/flow-insights-api/share/services/kerberos" \
    "${STAGE_DIR}/opt/flow-insights-api/share/licenses" \
    "${STAGE_DIR}/usr/local/etc/rc.d" \
    "${STAGE_DIR}/usr/local/etc/flow-insights-api" \
    "${STAGE_DIR}/usr/local/etc/profile.d" \
    "${STAGE_DIR}/usr/local/etc/man.d" \
    "$META_DIR" \
    "$DIST_DIR"

compile_flow_insights_binary "freebsd" "$GOARCH_TARGET" "${STAGE_DIR}/opt/flow-insights-api/bin"

gzip -cn "${PACKAGING_DIR}/man/man1/flow-insights-api.1" > "${STAGE_DIR}/opt/flow-insights-api/share/man/man1/flow-insights-api.1.gz"
gzip -cn "${PACKAGING_DIR}/man/man5/flow-insights-api.env.5" > "${STAGE_DIR}/opt/flow-insights-api/share/man/man5/flow-insights-api.env.5.gz"

cp "${REPO_ROOT}/migrations/sqlserver/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/sqlserver-001_initial.sql"
cp "${REPO_ROOT}/migrations/postgres/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/postgres-001_initial.sql"
cp "${REPO_ROOT}/migrations/sqlite/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/sqlite-001_initial.sql"
cp "${REPO_ROOT}/migrations/mysql/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/mysql-001_initial.sql"
cp "${REPO_ROOT}/migrations/mysql/002_history.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/mysql-002_history.sql"
cp "${REPO_ROOT}/migrations/oracle/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/oracle-001_initial.sql"

cp "${REPO_ROOT}/docs/"*.md "${STAGE_DIR}/opt/flow-insights-api/share/doc/"

cp "${PACKAGING_DIR}/services/freebsd/flow_insights_api" "${STAGE_DIR}/opt/flow-insights-api/share/services/freebsd/flow_insights_api"
cp "${PACKAGING_DIR}/services/kerberos/flow-insights-api-krb5-refresh.sh" "${STAGE_DIR}/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh"
cp "${PACKAGING_DIR}/services/freebsd/flow_insights_api" "${STAGE_DIR}/usr/local/etc/rc.d/flow_insights_api"
sed 's|/var/lib/flow-insights-api|/var/db/flow-insights-api|g' \
    "${PACKAGING_DIR}/etc/flow-insights-api/flow-insights-api.env" > "${STAGE_DIR}/usr/local/etc/flow-insights-api/flow-insights-api.env.sample"

cp "${REPO_ROOT}/LICENSE" "${STAGE_DIR}/opt/flow-insights-api/share/licenses/LICENSE"
cp "${PACKAGING_DIR}/etc/profile.d/flow-insights-api.sh" "${STAGE_DIR}/usr/local/etc/profile.d/flow-insights-api.sh"
printf 'MANPATH /opt/flow-insights-api/share/man\n' > "${STAGE_DIR}/usr/local/etc/man.d/flow-insights-api.conf"

chmod 0755 \
    "${STAGE_DIR}/opt/flow-insights-api/share/services/freebsd/flow_insights_api" \
    "${STAGE_DIR}/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh" \
    "${STAGE_DIR}/usr/local/etc/rc.d/flow_insights_api"

chmod 0640 "${STAGE_DIR}/usr/local/etc/flow-insights-api/flow-insights-api.env.sample"

chmod 0644 \
    "${STAGE_DIR}/opt/flow-insights-api/share/man/man1/"*.1.gz \
    "${STAGE_DIR}/opt/flow-insights-api/share/man/man5/"*.5.gz \
    "${STAGE_DIR}/opt/flow-insights-api/share/sql/"*.sql \
    "${STAGE_DIR}/opt/flow-insights-api/share/doc/"*.md \
    "${STAGE_DIR}/opt/flow-insights-api/share/licenses/LICENSE" \
    "${STAGE_DIR}/usr/local/etc/profile.d/flow-insights-api.sh" \
    "${STAGE_DIR}/usr/local/etc/man.d/flow-insights-api.conf"

SIZE_KB=$(du -sk "${STAGE_DIR}/opt/flow-insights-api" "${STAGE_DIR}/usr/local/etc" | awk '{s+=$1} END {print s}')
FLATSIZE=$((SIZE_KB * 1024))

sed \
    -e "s/__VERSION__/${FLOW_VERSION}/g" \
    -e "s/__ABI__/${FBSD_ABI}/g" \
    -e "s/__FLATSIZE__/${FLATSIZE}/g" \
    "${PACKAGING_DIR}/freebsd/+MANIFEST.tmpl" > "${META_DIR}/+MANIFEST"

cp "${PACKAGING_DIR}/freebsd/+POST_INSTALL" "${META_DIR}/+POST_INSTALL"
cp "${PACKAGING_DIR}/freebsd/+PRE_DEINSTALL" "${META_DIR}/+PRE_DEINSTALL"
chmod 0755 "${META_DIR}/+POST_INSTALL" "${META_DIR}/+PRE_DEINSTALL"

{
    find "${STAGE_DIR}/opt/flow-insights-api" -type f | sed "s|^${STAGE_DIR}||" | LC_ALL=C sort
    printf '%s\n' \
        '/usr/local/etc/rc.d/flow_insights_api' \
        '/usr/local/etc/flow-insights-api/flow-insights-api.env.sample' \
        '@config /usr/local/etc/profile.d/flow-insights-api.sh' \
        '@config /usr/local/etc/man.d/flow-insights-api.conf'
} > "$PLIST_FILE"

PKG_TMP_OUT="${WORK_DIR}/pkg-out"
mkdir -p "$PKG_TMP_OUT"

log_info "Building FreeBSD package (${FBSD_ABI})..."
pkg create \
    -m "$META_DIR" \
    -p "$PLIST_FILE" \
    -r "$STAGE_DIR" \
    -o "$PKG_TMP_OUT"

BUILT_PKG=$(find "$PKG_TMP_OUT" -name '*.pkg' -o -name '*.txz' -o -name '*.tzst' | head -n 1)
if [ -z "$BUILT_PKG" ]; then
    log_err "pkg create completed but no package archive was found in ${PKG_TMP_OUT}"
    exit 1
fi

OUT_PKG="${DIST_DIR}/${PKG_NAME}-${FLOW_VERSION}-freebsd-${FBSD_ARCH}.pkg"
cp "$BUILT_PKG" "$OUT_PKG"

log_info "Created FreeBSD package: ${OUT_PKG}"
