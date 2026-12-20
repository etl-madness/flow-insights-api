#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"
FLOW_VERSION=$(resolve_version)
ARCH=$(normalize_goarch "${GOARCH:-${1:-}}")
case "$ARCH" in amd64) DARWIN_ARCH=x86_64 ;; arm64) DARWIN_ARCH=arm64 ;; *) exit 1 ;; esac
STAGE="${BUILD_ROOT}/macos-${ARCH}"
mkdir -p "${STAGE}/opt/flow-insights-api/bin" \
    "${STAGE}/opt/flow-insights-api/share/services/kerberos" \
    "${STAGE}/opt/flow-insights-api/etc" "$DIST_DIR"
compile_flow_insights_binary "darwin" "$ARCH" "${STAGE}/opt/flow-insights-api/bin"
cp "${PACKAGING_DIR}/services/kerberos/flow-insights-api-krb5-refresh.sh" "${STAGE}/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh"
chmod 0755 "${STAGE}/opt/flow-insights-api/share/services/kerberos/flow-insights-api-krb5-refresh.sh"
cp "${PACKAGING_DIR}/etc/flow-insights-api/flow-insights-api.env" "${STAGE}/opt/flow-insights-api/etc/flow-insights-api.env"
if command -v pkgbuild >/dev/null 2>&1; then
    pkgbuild --root "$STAGE" --identifier com.etlmadness.flow-insights-api --version "$FLOW_VERSION" \
        "${DIST_DIR}/${PKG_NAME}-${FLOW_VERSION}-${DARWIN_ARCH}.pkg"
else
    log_err "macOS pkgbuild is required"
    exit 1
fi
