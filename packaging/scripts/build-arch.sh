#!/bin/sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"
FLOW_VERSION=$(resolve_version)
ARCH=$(normalize_goarch "${GOARCH:-${1:-}}")
if ! command -v nfpm >/dev/null 2>&1; then
    log_err "nfpm is required for Arch package generation"
    exit 1
fi
STAGE="${BUILD_ROOT}/arch-${ARCH}"
mkdir -p "${STAGE}/opt/flow-insights-api/bin"
compile_flow_insights_binary "linux" "$ARCH" "${STAGE}/opt/flow-insights-api/bin"
NFPM_ARCH="$ARCH" FLOW_VERSION="$FLOW_VERSION" FLOW_RELEASE="$FLOW_RELEASE" \
    nfpm package --config "${PACKAGING_DIR}/nfpm.yaml" --packager archlinux \
    --target "${DIST_DIR}/${PKG_NAME}_${FLOW_VERSION}-${FLOW_RELEASE}_${ARCH}.pkg.tar.zst"
