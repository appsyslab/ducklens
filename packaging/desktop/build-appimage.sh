#!/usr/bin/env bash
set -euo pipefail

# Build a Linux AppImage for DuckLens from a standalone Linux binary.
# Usage: ./packaging/desktop/build-appimage.sh <version> <arch> <path-to-ducklens-binary> [output-dir]
# Example: ./packaging/desktop/build-appimage.sh 0.4.0 amd64 dist/ducklens dist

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

case "${ARCH}" in
  amd64|x86_64)
    APPIMAGE_ARCH="x86_64"
    ;;
  arm64|aarch64)
    APPIMAGE_ARCH="aarch64"
    ;;
  *)
    APPIMAGE_ARCH="${ARCH}"
    ;;
esac

if ! command -v appimagetool >/dev/null 2>&1; then
  cat >&2 <<EOF
Error: appimagetool is required to package a Linux AppImage, but it was not found in PATH.
Install hint:
  curl -fsSL -o /usr/local/bin/appimagetool \\
    https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-${APPIMAGE_ARCH}.AppImage
  chmod +x /usr/local/bin/appimagetool
(Or set APPIMAGE_EXTRACT_AND_RUN=1 when running inside containers without FUSE.)
EOF
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
STAGING_DIR="$(mktemp -d)"
trap 'rm -rf "${STAGING_DIR}"' EXIT

APPDIR="${STAGING_DIR}/DuckLens.AppDir"
mkdir -p \
  "${APPDIR}/usr/bin" \
  "${APPDIR}/usr/share/applications" \
  "${APPDIR}/usr/share/mime/packages" \
  "${APPDIR}/usr/share/icons/hicolor/scalable/apps" \
  "${OUTPUT_DIR}"

install -m 0755 "${BINARY_PATH}" "${APPDIR}/usr/bin/ducklens"
install -m 0644 "${SCRIPT_DIR}/ducklens.desktop" "${APPDIR}/usr/share/applications/ducklens.desktop"
install -m 0644 "${SCRIPT_DIR}/ducklens-mime.xml" "${APPDIR}/usr/share/mime/packages/ducklens.xml"

# AppImage requires a .desktop entry and icon at the root of the AppDir.
sed 's|^Exec=/usr/bin/ducklens|Exec=ducklens|' "${SCRIPT_DIR}/ducklens.desktop" > "${APPDIR}/ducklens.desktop"
if ! grep -q '^Icon=' "${APPDIR}/ducklens.desktop"; then
  echo 'Icon=ducklens' >> "${APPDIR}/ducklens.desktop"
fi
chmod 0644 "${APPDIR}/ducklens.desktop"

cat > "${APPDIR}/ducklens.svg" <<'EOF'
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64">
  <rect width="64" height="64" rx="14" fill="#18181b"/>
  <circle cx="32" cy="32" r="18" fill="#facc15"/>
  <circle cx="32" cy="32" r="8" fill="#18181b"/>
</svg>
EOF
install -m 0644 "${APPDIR}/ducklens.svg" "${APPDIR}/usr/share/icons/hicolor/scalable/apps/ducklens.svg"

cat > "${APPDIR}/AppRun" <<'EOF'
#!/bin/sh
set -eu
HERE="$(dirname "$(readlink -f "$0")")"
exec "${HERE}/usr/bin/ducklens" "$@"
EOF
chmod 0755 "${APPDIR}/AppRun"

APPIMAGE_PATH="${OUTPUT_DIR}/DuckLens-${VERSION}-linux-${APPIMAGE_ARCH}.AppImage"
ARCH="${APPIMAGE_ARCH}" APPIMAGE_EXTRACT_AND_RUN="${APPIMAGE_EXTRACT_AND_RUN:-1}" \
  appimagetool "${APPDIR}" "${APPIMAGE_PATH}"

echo "Built ${APPIMAGE_PATH}"
