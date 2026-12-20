#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"
FLOW_VERSION=$(resolve_version)
ARCH=$(normalize_goarch "${GOARCH:-${1:-}}")
STAGE="${BUILD_ROOT}/windows-${ARCH}"
mkdir -p "${STAGE}/app" "${STAGE}/share/services/windows" "$DIST_DIR"
compile_flow_insights_binary "windows" "$ARCH" "${STAGE}/app"
mv "${STAGE}/app/flow-insights-api" "${STAGE}/app/flow-insights-api.exe"
cp "${PACKAGING_DIR}/services/windows/"* "${STAGE}/share/services/windows/" 2>/dev/null || true
mkdir -p "${STAGE}/etc/flow-insights-api"
cp "${PACKAGING_DIR}/etc/flow-insights-api/flow-insights-api.env" \
    "${STAGE}/etc/flow-insights-api/flow-insights-api.env.example"
OUT="${DIST_DIR}/${PKG_NAME}-${FLOW_VERSION}-windows-${ARCH}.zip"
if command -v zip >/dev/null 2>&1; then
    (cd "$STAGE" && zip -qr "$OUT" .)
else
    log_err "zip is required"
    exit 1
fi
