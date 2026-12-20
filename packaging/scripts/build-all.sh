#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "${SCRIPT_DIR}/common.sh"

TARGET="${1:-host}"
ARCH_ARG="${2:-${GOARCH:-}}"

run_target() {
    target="$1"
    if [ -n "$ARCH_ARG" ]; then
        GOARCH="$ARCH_ARG" sh "${SCRIPT_DIR}/build-${target}.sh" "$ARCH_ARG"
    else
        sh "${SCRIPT_DIR}/build-${target}.sh"
    fi
}

case "$TARGET" in
    deb) run_target "deb" ;;
    rpm) run_target "rpm" ;;
    arch|archlinux|pacman) run_target "arch" ;;
    macos|pkg-macos|darwin) run_target "macos-pkg" ;;
    freebsd|pkg-freebsd) run_target "freebsd-pkg" ;;
    openbsd|pkg-openbsd) run_target "openbsd-pkg" ;;
    windows|winget|win) run_target "windows" ;;
    host)
        case "$(uname -s)" in
            Linux)
                if command -v dpkg-deb >/dev/null 2>&1 || command -v nfpm >/dev/null 2>&1; then run_target "deb"
                elif command -v rpmbuild >/dev/null 2>&1 || command -v nfpm >/dev/null 2>&1; then run_target "rpm"
                elif command -v makepkg >/dev/null 2>&1 || command -v nfpm >/dev/null 2>&1; then run_target "arch"
                else log_err "No Linux packager found"; exit 1
                fi
                ;;
            Darwin) run_target "macos-pkg" ;;
            FreeBSD) run_target "freebsd-pkg" ;;
            OpenBSD) run_target "openbsd-pkg" ;;
            *) log_err "Unsupported host OS"; exit 1 ;;
        esac
        ;;
    all)
        if command -v dpkg-deb >/dev/null 2>&1 || command -v nfpm >/dev/null 2>&1; then run_target "deb"; fi
        if command -v rpmbuild >/dev/null 2>&1 || command -v nfpm >/dev/null 2>&1; then run_target "rpm"; fi
        if command -v makepkg >/dev/null 2>&1 || command -v nfpm >/dev/null 2>&1; then run_target "arch"; fi
        if [ "$(uname -s)" = "Darwin" ] && command -v pkgbuild >/dev/null 2>&1; then run_target "macos-pkg"; fi
        if [ "$(uname -s)" = "FreeBSD" ] && command -v pkg >/dev/null 2>&1; then run_target "freebsd-pkg"; fi
        if command -v pkg_create >/dev/null 2>&1; then run_target "openbsd-pkg"; fi
        run_target "windows"
        ;;
    linux) run_target "deb" ;;
    darwin) run_target "macos-pkg" ;;
    freebsd) run_target "freebsd-pkg" ;;
    openbsd) run_target "openbsd-pkg" ;;
    zip) run_target "windows" ;;
    *)
        log_err "Unsupported target: $TARGET"
        exit 1
        ;;
esac
