# MewTo Desktop — Build Instructions

## Requirements

- Go 1.26+ (see `desktop/go.mod` for the exact version)
- Windows 10/11
- No CGO, no Wails CLI needed (frontend assets are embedded into the binary via `go:embed`)

## Build

Run inside this directory (`desktop/`):

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
  -tags desktop,production -ldflags '-s -w -H windowsgui' \
  -o MewTo.exe .
```

Fetch dependencies before the first build:

```bash
go mod download
```

## Source Layout

| File | Description |
|------|-------------|
| `main.go` | Entry point; window & title configuration |
| `app.go` | Application core, directory scanning, SQLite-backed settings |
| `convert.go` | Conversion queue, FFmpeg argument building, progress & result events |
| `i18n.go` | Localization: language list, language-pack loading and hot switching (packs live in `Module/Lang/*.json`; English `en` is the default fallback) |
| `trash.go` | Recycle-Bin deletion (SHFileOperationW) |
| `webview2_setup.go` | WebView2 runtime detection and silent install |
| `db.go` / `dbtool/` | SQLite initialization and maintenance tool |
| `frontend/` | Frontend pages (index.html, css, js; backend calls via `window.go`) |
| `icon.ico` / `versioninfo.json` / `rsrc_windows_amd64.syso` | Icon & version resources (.syso can be regenerated from icon.ico with the rsrc tool) |
| `wails.json` | Wails project configuration |

## Runtime Notes

The built `MewTo.exe` is meant to run alongside the `Module/` directory from the release package (FFmpeg engine, WebView2 installer, and UI language packs): at runtime the program looks for the engine at `Module\FFmpeg\ffmpeg.exe` and loads UI language packs from `Module\Lang\*.json`. After building from source, copy the `Module` directory from the release package next to the exe.

## Build Verification Log

2026-12-19: this source tree builds standalone; the output is byte-for-byte the same size as the released MewTo.exe (15,575,040 bytes).

2026-12-20: v0.7.7-beta.1 (multilingual UI + localized window title) builds fine, output 15,590,400 bytes.

## Redistribution

When distributing this source or its binaries under GPL v3, you must include `LICENSE`, `COPYRIGHT` and `THIRD-PARTY-NOTICES.txt`.
