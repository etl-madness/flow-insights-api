#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"
FLOW_VERSION=$(resolve_version)
ARCH=$(normalize_goarch "${GOARCH:-${1:-}}")
STAGE="${BUILD_ROOT}/openbsd-${ARCH}"
mkdir -p "${STAGE}/opt/flow-insights-api/bin" "${STAGE}/etc/flow-insights-api" "$DIST_DIR"
compile_flow_insights_binary "openbsd" "$ARCH" "${STAGE}/opt/flow-insights-api/bin"
cp "${PACKAGING_DIR}/etc/flow-insights-api/flow-insights-api.env" "${STAGE}/etc/flow-insights-api/flow-insights-api.env"
OUT="${DIST_DIR}/${PKG_NAME}-${FLOW_VERSION}-${ARCH}.tgz"
(cd "$STAGE" && tar -czf "$OUT" .)
log_info "Created OpenBSD cross-bundle ${OUT}"
