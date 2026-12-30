#!/usr/bin/env bash
set -euo pipefail

# Build a macOS DuckLens.app bundle and compressed .dmg installer from a standalone binary.
# Usage: ./packaging/desktop/build-dmg.sh <version> <path-to-ducklens-binary> [output-dir]

VERSION="${1:-}"
BINARY_PATH="${2:-}"
OUTPUT_DIR="${3:-dist}"

if [[ -z "${VERSION}" || -z "${BINARY_PATH}" ]]; then
  echo "Usage: $0 <version> <path-to-ducklens-binary> [output-dir]" >&2
  exit 1
fi

if [[ ! -f "${BINARY_PATH}" ]]; then
  echo "Error: binary not found at ${BINARY_PATH}" >&2
  exit 1
fi

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "Error: build-dmg.sh must be run on macOS (requires hdiutil)." >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
STAGING_DIR="$(mktemp -d)"
trap 'rm -rf "${STAGING_DIR}"' EXIT

APP_DIR="${STAGING_DIR}/DuckLens.app"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources" "${OUTPUT_DIR}"

cp "${BINARY_PATH}" "${APP_DIR}/Contents/MacOS/ducklens"
chmod +x "${APP_DIR}/Contents/MacOS/ducklens"

sed "s/__VERSION__/${VERSION}/g" "${SCRIPT_DIR}/Info.plist.tmpl" > "${APP_DIR}/Contents/Info.plist"

ln -s /Applications "${STAGING_DIR}/Applications"

ARCH="${DMG_ARCH:-$(uname -m)}"
DMG_PATH="${OUTPUT_DIR}/DuckLens-${VERSION}-darwin-${ARCH}.dmg"

hdiutil create \
  -volname "DuckLens ${VERSION}" \
  -srcfolder "${STAGING_DIR}" \
  -ov \
  -format UDZO \
  "${DMG_PATH}"

echo "Built ${DMG_PATH}"
