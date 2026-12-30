#!/usr/bin/env bash
set -euo pipefail

# Combine arm64 and amd64 macOS DuckLens binaries with lipo and build a universal .dmg installer.
# Usage: ./packaging/desktop/build-universal-dmg.sh <version> <arm64-binary> <amd64-binary> [output-dir]
# Example: ./packaging/desktop/build-universal-dmg.sh 0.4.0 dist/ducklens-arm64 dist/ducklens-amd64 dist

VERSION="${1:-}"
ARM64_BINARY="${2:-}"
AMD64_BINARY="${3:-}"
OUTPUT_DIR="${4:-dist}"

if [[ -z "${VERSION}" || -z "${ARM64_BINARY}" || -z "${AMD64_BINARY}" ]]; then
  echo "Usage: $0 <version> <arm64-binary> <amd64-binary> [output-dir]" >&2
  exit 1
fi

if [[ ! -f "${ARM64_BINARY}" ]]; then
  echo "Error: arm64 binary not found at ${ARM64_BINARY}" >&2
  exit 1
fi

if [[ ! -f "${AMD64_BINARY}" ]]; then
  echo "Error: amd64 binary not found at ${AMD64_BINARY}" >&2
  exit 1
fi

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "Error: build-universal-dmg.sh must be run on macOS (requires lipo and hdiutil)." >&2
  exit 1
fi

if ! command -v lipo >/dev/null 2>&1; then
  echo "Error: lipo is required to create a universal macOS binary (install Xcode Command Line Tools)." >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
STAGING_DIR="$(mktemp -d)"
trap 'rm -rf "${STAGING_DIR}"' EXIT

UNIVERSAL_BINARY="${STAGING_DIR}/ducklens"
lipo -create -output "${UNIVERSAL_BINARY}" "${ARM64_BINARY}" "${AMD64_BINARY}"
chmod +x "${UNIVERSAL_BINARY}"

DMG_ARCH="universal" bash "${SCRIPT_DIR}/build-dmg.sh" "${VERSION}" "${UNIVERSAL_BINARY}" "${OUTPUT_DIR}"
