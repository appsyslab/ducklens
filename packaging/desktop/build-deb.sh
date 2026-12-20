#!/usr/bin/env bash
set -euo pipefail

# Build a Debian/Ubuntu .deb package for DuckLens from a standalone Linux binary.
# Usage: ./packaging/desktop/build-deb.sh <version> <arch> <path-to-ducklens-binary> [output-dir]
# Example: ./packaging/desktop/build-deb.sh 0.4.0 amd64 dist/ducklens dist

VERSION="${1:-}"
ARCH="${2:-}"
BINARY_PATH="${3:-}"
OUTPUT_DIR="${4:-dist}"

if [[ -z "${VERSION}" || -z "${ARCH}" || -z "${BINARY_PATH}" ]]; then
  echo "Usage: $0 <version> <arch> <path-to-ducklens-binary> [output-dir]" >&2
  exit 1
fi

if [[ ! -f "${BINARY_PATH}" ]]; then
  echo "Error: binary not found at ${BINARY_PATH}" >&2
  exit 1
fi

if ! command -v dpkg-deb >/dev/null 2>&1; then
  echo "Error: dpkg-deb is required to build .deb packages." >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
STAGING_DIR="$(mktemp -d)"
trap 'rm -rf "${STAGING_DIR}"' EXIT

PKG_ROOT="${STAGING_DIR}/ducklens_${VERSION}_${ARCH}"
mkdir -p \
  "${PKG_ROOT}/DEBIAN" \
  "${PKG_ROOT}/usr/bin" \
  "${PKG_ROOT}/usr/share/applications" \
  "${PKG_ROOT}/usr/share/mime/packages" \
  "${OUTPUT_DIR}"

install -m 0755 "${BINARY_PATH}" "${PKG_ROOT}/usr/bin/ducklens"
install -m 0644 "${SCRIPT_DIR}/ducklens.desktop" "${PKG_ROOT}/usr/share/applications/ducklens.desktop"
install -m 0644 "${SCRIPT_DIR}/ducklens-mime.xml" "${PKG_ROOT}/usr/share/mime/packages/ducklens.xml"

cat > "${PKG_ROOT}/DEBIAN/control" <<EOF
Package: ducklens
Version: ${VERSION}
Section: database
Priority: optional
Architecture: ${ARCH}
Maintainer: AppSysLab <support@appsyslab.com>
Homepage: https://github.com/appsyslab/ducklens
Description: Local-first visual SQL workbench and notebook environment for DuckDB
 DuckLens lets you inspect Parquet, CSV, JSON, NDJSON, Excel, DuckDB, and SQLite
 files locally with SQL, profiling, charts, notebooks, and data contracts.
EOF

cat > "${PKG_ROOT}/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if command -v update-mime-database >/dev/null 2>&1; then
  update-mime-database /usr/share/mime || true
fi
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database /usr/share/applications || true
fi
EOF
chmod 0755 "${PKG_ROOT}/DEBIAN/postinst"

cat > "${PKG_ROOT}/DEBIAN/postrm" <<'EOF'
#!/bin/sh
set -e
if command -v update-mime-database >/dev/null 2>&1; then
  update-mime-database /usr/share/mime || true
fi
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database /usr/share/applications || true
fi
EOF
chmod 0755 "${PKG_ROOT}/DEBIAN/postrm"

DEB_PATH="${OUTPUT_DIR}/ducklens_${VERSION}_${ARCH}.deb"
dpkg-deb --build --root-owner-group "${PKG_ROOT}" "${DEB_PATH}"

echo "Built ${DEB_PATH}"
