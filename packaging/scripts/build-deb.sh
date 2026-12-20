#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"
FLOW_VERSION=$(resolve_version)
GOARCH_TARGET=$(normalize_goarch "${GOARCH:-${1:-}}")
case "$GOARCH_TARGET" in amd64) DEB_ARCH=amd64 ;; arm64) DEB_ARCH=arm64 ;; *) exit 1 ;; esac
WORK_DIR="${BUILD_ROOT}/deb-${DEB_ARCH}"
STAGE_DIR="${WORK_DIR}/root"
OUT_DEB="${DIST_DIR}/${PKG_NAME}_${FLOW_VERSION}-${FLOW_RELEASE}_${DEB_ARCH}.deb"
rm -rf "$WORK_DIR"
mkdir -p "${STAGE_DIR}/DEBIAN" "${STAGE_DIR}/opt/flow-insights-api/bin" \
    "${STAGE_DIR}/opt/flow-insights-api/share/doc" "${STAGE_DIR}/opt/flow-insights-api/share/sql" \
    "${STAGE_DIR}/opt/flow-insights-api/share/services/kerberos" \
    "${STAGE_DIR}/usr/lib/systemd/system" "${STAGE_DIR}/etc/flow-insights-api" \
    "${STAGE_DIR}/etc/profile.d" "${STAGE_DIR}/var/lib/flow-insights-api" \
    "${STAGE_DIR}/var/log/flow-insights-api" "$DIST_DIR"
compile_flow_insights_binary "linux" "$GOARCH_TARGET" "${STAGE_DIR}/opt/flow-insights-api/bin"
cp "${REPO_ROOT}/docs/"*.md "${STAGE_DIR}/opt/flow-insights-api/share/doc/"
cp "${REPO_ROOT}/migrations/sqlserver/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/sqlserver-001_initial.sql"
cp "${REPO_ROOT}/migrations/postgres/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/postgres-001_initial.sql"
cp "${REPO_ROOT}/migrations/sqlite/001_initial.sql" "${STAGE_DIR}/opt/flow-insights-api/share/sql/sqlite-001_initial.sql"
cp "${PACKAGING_DIR}/services/systemd/flow-insights-api.service" "${STAGE_DIR}/usr/lib/systemd/system/flow-insights-api.service"
cp "${PACKAGING_DIR}/services/kerberos/flow-insights-api-krb5-refresh.sh" "${STAGE_DIR}/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh"
cp "${PACKAGING_DIR}/etc/flow-insights-api/flow-insights-api.env" "${STAGE_DIR}/etc/flow-insights-api/flow-insights-api.env"
cp "${PACKAGING_DIR}/etc/profile.d/flow-insights-api.sh" "${STAGE_DIR}/etc/profile.d/flow-insights-api.sh"
cp "${REPO_ROOT}/LICENSE" "${STAGE_DIR}/opt/flow-insights-api/LICENSE"
chmod 0755 \
    "${STAGE_DIR}/opt/flow-insights-api/bin/flow-insights-api" \
    "${STAGE_DIR}/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh"
chmod 0640 "${STAGE_DIR}/etc/flow-insights-api/flow-insights-api.env"
cat > "${STAGE_DIR}/DEBIAN/control" <<EOF
Package: ${PKG_NAME}
Version: ${FLOW_VERSION}-${FLOW_RELEASE}
Section: net
Priority: optional
Architecture: ${DEB_ARCH}
Maintainer: ${MAINTAINER}
Homepage: ${HOMEPAGE}
Description: ETL Madness reporting, monitoring, and dashboard API
EOF
cat > "${STAGE_DIR}/DEBIAN/conffiles" <<EOF
/etc/flow-insights-api/flow-insights-api.env
/etc/profile.d/flow-insights-api.sh
EOF
if command -v dpkg-deb >/dev/null 2>&1; then
    dpkg-deb --root-owner-group -Zgzip --build "$STAGE_DIR" "$OUT_DEB"
elif command -v nfpm >/dev/null 2>&1; then
    log_err "nfpm deb fallback requires nfpm.yaml configuration"
    exit 1
else
    log_err "Neither dpkg-deb nor nfpm is installed"; exit 1
fi
log_info "Created ${OUT_DEB}"
