# MewTo (喵呜转) · Video Batch Conversion Tool

**[中文文档](README.zh-CN.md)**

A portable, install-free batch video transcoding tool for Windows: convert videos to MP4, extract audio, export frames as images — with support for 51 input formats. Ships with a built-in FFmpeg engine and works fully offline, ideal for air-gapped and classified environments.

License: GPL-3.0

![Main window](docs/screenshot-main.png)

## Features

- **Batch MP4 conversion**: H.264 / H.265 encoding; dual-mode size targeting (percentage-based) or quality-based (CQ/CRF); automatic NVIDIA / Intel / AMD hardware acceleration
- **Audio extraction**: standalone audio output with selectable bitrate
- **Frame export**: batch JPG / PNG export at 0.5–10 s intervals
- **51 input formats**: common containers (MP4 / AVI / MKV / MOV / FLV / WMV / TS / WEBM …), surveillance formats (Dahua DAV / Hikvision MP4 / DVR / WTV …), GIF, and more
- **Corrupted files are auto-annotated with the reason**; failed conversions never delete the source, and partial outputs are cleaned up automatically
- **Optional auto-delete of source videos after success** — moved to the Recycle Bin, always recoverable
- Recursive subdirectory scanning (output directories auto-skipped); directory selections are stored in SQLite and restored on next launch
- Clear status view: progress, per-file results, and failure reasons at a glance
- **Multi-language UI**: 11 built-in languages, switchable instantly from the dropdown — no restart needed

## Multi-language UI

The interface ships with 11 built-in languages:

| Language | Code | Pack file | Notes |
|---|---|---|---|
| English | `en` | `en.json` | **Default language** |
| 简体中文 (Simplified Chinese) | `zh-CN` | `zh-CN.json` | |
| 繁體中文 (Traditional Chinese) | `zh-TW` | `zh-TW.json` | |
| 日本語 (Japanese) | `ja` | `ja.json` | |
| 한국어 (Korean) | `ko` | `ko.json` | |
| Español (Spanish) | `es` | `es.json` | |
| Português (Brasil) (Brazilian Portuguese) | `pt-BR` | `pt-BR.json` | |
| Français (French) | `fr` | `fr.json` | |
| Deutsch (German) | `de` | `de.json` | |
| Русский (Russian) | `ru` | `ru.json` | |
| Italiano (Italian) | `it` | `it.json` | |

- Pick from the dropdown at the top-right of the main window — **takes effect instantly, no restart**; the choice is remembered across launches
- The **window title follows the UI language** too (e.g. "MewTo Video Converter" in English, 「MewTo喵呜转视频转换工具」in Simplified Chinese)
- Language packs are plain JSON text files under `Module/Lang/` in the package, fully offline; wording can be edited directly
- To add a language: drop a `Module/Lang/<code>.json` file (copy `en.json` as a template) and register the code in the language list in `i18n.go`, then rebuild

## Download & Usage

Grab the **full portable package** (~700 MB archive) from the [Releases](../../releases) page:

1. Extract to any directory
2. Double-click `MewTo.exe` — that's it
3. **No internet needed at all** — the FFmpeg engine and the WebView2 runtime installer ship inside the package
4. If your system lacks WebView2 (some slim Win10 images), the app auto-installs it on first launch — no manual work required

> Why is the full package so big? The main program is only 15 MB; the rest is the bundled FFmpeg engine (~428 MB) and the WebView2 offline installer (~281 MB). Every dependency ships in the package so it works out of the box in offline environments. Do not trim the directory contents.

## Package Layout

```text
MewTo/
├── MewTo.exe                 Main program
├── Module/
│   ├── FFmpeg/               ffmpeg.exe + ffprobe.exe (transcoding engine)
│   ├── Plugins/WebView2/     WebView2 offline installer (auto-installed if missing)
│   ├── Lang/                 UI language packs (11 languages, editable/extensible)
│   └── mewto.db              Config DB (directory memory)
├── Tmp/                      Default output directory
├── MewTo喵呜转视频转换工具操作使用手册.docx   User manual (Chinese)
└── GPLv3/                    License documents & full source code
```

## Building from Source

See [BUILD.md](BUILD.md): requires Go 1.26+, no CGO dependencies — a single `go build` does it.

## License

Released under the [GNU GPL v3](LICENSE). The bundled FFmpeg is a GPLv3+ build (license-compatible); see [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) for all third-party components and their licenses.

Copyright (C) 2026 MewTo (喵呜) · Contact: mewtos@126.com
