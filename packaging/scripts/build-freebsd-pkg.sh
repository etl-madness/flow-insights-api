#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"
FLOW_VERSION=$(resolve_version)
ARCH=$(normalize_goarch "${GOARCH:-${1:-}}")
STAGE="${BUILD_ROOT}/freebsd-${ARCH}"
mkdir -p "${STAGE}/opt/flow-insights-api/bin" "${STAGE}/usr/local/etc/flow-insights-api" "$DIST_DIR"
compile_flow_insights_binary "freebsd" "$ARCH" "${STAGE}/opt/flow-insights-api/bin"
cp "${PACKAGING_DIR}/etc/flow-insights-api/flow-insights-api.env" "${STAGE}/usr/local/etc/flow-insights-api/flow-insights-api.env"
if command -v pkg >/dev/null 2>&1; then
    pkg create -r "$STAGE" -o "$DIST_DIR" -n "${PKG_NAME}-${FLOW_VERSION}" -v "$FLOW_VERSION"
else
    log_err "FreeBSD pkg is required"
    exit 1
fi
