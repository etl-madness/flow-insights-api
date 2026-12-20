#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"
FLOW_VERSION=$(resolve_version)
ARCH=$(normalize_goarch "${GOARCH:-${1:-}}")
if command -v nfpm >/dev/null 2>&1; then
    mkdir -p "${DIST_DIR}"
    STAGE="${BUILD_ROOT}/rpm-${ARCH}"
    mkdir -p "${STAGE}/opt/flow-insights-api/bin"
    compile_flow_insights_binary "linux" "$ARCH" "${STAGE}/opt/flow-insights-api/bin"
    NFPM_ARCH="$ARCH" FLOW_VERSION="$FLOW_VERSION" FLOW_RELEASE="$FLOW_RELEASE" \
        nfpm package --config "${PACKAGING_DIR}/nfpm.yaml" --packager rpm \
        --target "${DIST_DIR}/${PKG_NAME}_${FLOW_VERSION}-${FLOW_RELEASE}_${ARCH}.rpm"
elif command -v rpmbuild >/dev/null 2>&1; then
    log_warn "Native RPM spec support is not bundled; nfpm is recommended."
    exit 1
else
    log_err "nfpm or rpmbuild is required"
    exit 1
fi
