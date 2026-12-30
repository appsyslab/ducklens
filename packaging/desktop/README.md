# DuckLens Desktop Installer Packaging

This directory contains reproducible, additive packaging templates and build scripts for native desktop installers wrapping the standalone `ducklens` release binary.

All installers register OS file associations for:
`.parquet`, `.csv`, `.json`, `.ndjson`, `.xlsx`, `.duckdb`, `.sqlite`.

These scripts are intentionally kept separate from `.github/workflows/release.yml` so existing binary, Homebrew, and Docker releases remain unaffected.

## Prerequisites

First obtain or build the standalone `ducklens` binary for your target platform (with embedded frontend assets in `public/build/`):

```sh
npm run types:check && npm run build
CGO_ENABLED=1 go build -trimpath -o dist/ducklens .
```

## macOS (`.dmg`)

Uses `Info.plist.tmpl` with `CFBundleDocumentTypes` for all supported formats and creates a compressed UDZO `.dmg` containing `DuckLens.app`.

Requires macOS (`hdiutil`).

```sh
./packaging/desktop/build-dmg.sh 0.4.0 dist/ducklens dist
```

Output: `dist/DuckLens-0.4.0-darwin-<arch>.dmg`

### Universal macOS (`.dmg`)

Combines separate `arm64` and `amd64` macOS binaries using `lipo` and invokes `build-dmg.sh` to produce a single universal `.dmg`.

Requires macOS (`lipo` and `hdiutil`).

```sh
./packaging/desktop/build-universal-dmg.sh 0.4.0 dist/ducklens-arm64 dist/ducklens-amd64 dist
```

Output: `dist/DuckLens-0.4.0-darwin-universal.dmg`

## Linux (`.deb`)

Uses `ducklens.desktop` and `ducklens-mime.xml` to install `/usr/bin/ducklens`, the freedesktop menu entry, and shared MIME-info definitions. `postinst`/`postrm` refresh the desktop and MIME databases when available.

Requires `dpkg-deb`.

```sh
./packaging/desktop/build-deb.sh 0.4.0 amd64 dist/ducklens dist
```

Output: `dist/ducklens_0.4.0_amd64.deb`

## Linux (`.AppImage`)

Builds an AppDir containing the binary, `AppRun`, `ducklens.desktop`, `ducklens-mime.xml`, and a scalable icon, then invokes `appimagetool`.

Requires `appimagetool` in `PATH`. If missing, the script exits with an install hint. Set `APPIMAGE_EXTRACT_AND_RUN=1` in environments without FUSE (enabled by default in the script).

```sh
./packaging/desktop/build-appimage.sh 0.4.0 amd64 dist/ducklens dist
```

Output: `dist/DuckLens-0.4.0-linux-x86_64.AppImage`

## Windows (Inno Setup `.exe`)

Uses `ducklens.iss` to register `OpenWithProgids` file associations, Start Menu / optional desktop shortcuts, and an optional `PATH` entry.

Requires Windows with Inno Setup 6+ (`ISCC.exe` in `PATH`).

```powershell
.\packaging\desktop\build-win-installer.ps1 -Version 0.4.0 -BinaryPath .\dist\ducklens.exe -OutputDir .\dist
```

Output: `dist\DuckLens-0.4.0-windows-amd64-setup.exe`
