# MewTo喵呜转 · 视频批量转换工具 | Video Batch Conversion Tool

[English](#english) | [简体中文](#简体中文)

---

## English

A portable, install-free batch video transcoding tool for Windows: convert videos to MP4, extract audio, export frames as images — with support for 51 input formats. Ships with a built-in FFmpeg engine and works fully offline, ideal for air-gapped and classified environments.

License: GPL-3.0

![Main window](docs/screenshot-main.png)

### Features

- **Batch MP4 conversion**: H.264 / H.265 encoding; dual-mode size targeting (percentage-based) or quality-based (CQ/CRF); automatic NVIDIA / Intel / AMD hardware acceleration
- **Audio extraction**: standalone audio output with selectable bitrate
- **Frame export**: batch JPG / PNG export at 0.5–10 s intervals
- **51 input formats**: common containers (MP4 / AVI / MKV / MOV / FLV / WMV / TS / WEBM …), surveillance formats (Dahua DAV / Hikvision MP4 / DVR / WTV …), GIF, and more
- **Corrupted files are auto-annotated with the reason**; failed conversions never delete the source, and partial outputs are cleaned up automatically
- **Optional auto-delete of source videos after success** — moved to the Recycle Bin, always recoverable
- Recursive subdirectory scanning (output directories auto-skipped); directory selections are stored in SQLite and restored on next launch
- Clear status view: progress, per-file results, and failure reasons at a glance
- **Multi-language UI**: 11 built-in languages, switchable instantly from the dropdown — no restart needed

### Multi-language UI

The interface ships with 11 languages: English (default), 简体中文, 繁體中文, 日本語, 한국어, Español, Português (Brasil), Français, Deutsch, Русский, Italiano.

- Pick from the dropdown at the top-right of the main window — **takes effect instantly, no restart**; the choice is remembered across launches
- Language packs are plain JSON text files under `Module/Lang/` in the package, fully offline; wording can be edited directly
- To add a language: drop a `Module/Lang/<code>.json` file (copy `en.json` as a template) and register the code in the language list in `i18n.go`, then rebuild

### Download & Usage

Grab the **full portable package** (~700 MB archive) from the [Releases](../../releases) page:

1. Extract to any directory
2. Double-click `MewTo.exe` — that's it
3. **No internet needed at all** — the FFmpeg engine and the WebView2 runtime installer ship inside the package
4. If your system lacks WebView2 (some slim Win10 images), the app auto-installs it on first launch — no manual work required

> Why is the full package so big? The main program is only 15 MB; the rest is the bundled FFmpeg engine (~428 MB) and the WebView2 offline installer (~281 MB). Every dependency ships in the package so it works out of the box in offline environments. Do not trim the directory contents.

### Package Layout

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

### Building from Source

See [BUILD.md](BUILD.md): requires Go 1.26+, no CGO dependencies — a single `go build` does it.

### License

Released under the [GNU GPL v3](LICENSE). The bundled FFmpeg is a GPLv3+ build (license-compatible); see [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) for all third-party components and their licenses.

Copyright (C) 2026 MewTo (喵呜) · Contact: mewtos@126.com

---

## 简体中文

绿色免安装的 Windows 视频批量转码工具：视频转 MP4、提取音频、抽帧导出图片，支持 51 种输入格式。内置 FFmpeg 转码引擎，全程离线可用，适用于涉密与网络隔离环境。

License: GPL-3.0

![主界面](docs/screenshot-main.png)

### 功能特性

- **批量转 MP4**：H.264 / H.265 编码；压缩模式（按目标体积百分比）与画质模式（CQ/CRF）双轨；自动调用 NVIDIA / Intel / AMD 硬件加速
- **提取音频**：独立音频文件输出，码率可选
- **抽帧导出图片**：0.5–10 秒间隔批量导出 JPG / PNG
- **51 种输入格式**：常见视频容器（MP4 / AVI / MKV / MOV / FLV / WMV / TS / WEBM …）、监控专有格式（大华 DAV / 海康 MP4 / DVR / WTV …）、GIF 等
- **损坏文件自动标注原因**，转换失败不删除原文件、自动清理半成品
- **转换成功后可自动删除原视频**——移入系统回收站，随时可还原
- 递归扫描子目录（自动跳过输出目录防重复转换）；目录选择即存 SQLite，下次启动自动恢复
- 界面状态、转换进度、失败原因一目了然
- **多国语言界面**：内置 11 种语言，右上角下拉即时切换，无需重启

### 多国语言界面

界面语言内置 11 种：English（默认）、简体中文、繁體中文、日本語、한국어、Español、Português (Brasil)、Français、Deutsch、Русский、Italiano。

- 主界面右上角下拉框选择，**即时生效、无需重启**；选择自动记忆，下次启动保持
- 语言包为发布包 `Module/Lang/` 下的 JSON 文本文件，离线可用，可直接修改译法
- 新增语言：按语言代码放置 `Module/Lang/<code>.json`（可复制 `en.json` 作模板翻译），并在源码 `i18n.go` 的语言名单中登记后重新编译

### 下载与使用

到 [Releases](../../releases) 页下载**完整绿色包**（约 700MB 压缩包）：

1. 解压到任意目录
2. 双击 `MewTo.exe` 即用
3. **全程无需联网**——FFmpeg 引擎与 WebView2 运行时安装器全部随包自带
4. 若系统缺少 WebView2（部分精简版 Win10），首次运行会引导自动安装，无需手动处理

> 完整包为何这么大？主程序仅 15MB，其余为随包直接分发的 FFmpeg 转码引擎（约 428MB）与 WebView2 离线安装器（约 281MB）。所有依赖随包配齐，才能保证脱网环境开箱即用。请勿删减目录内容。

### 目录结构（发布包）

```text
MewTo/
├── MewTo.exe                 主程序
├── Module/
│   ├── FFmpeg/               ffmpeg.exe + ffprobe.exe（转码引擎）
│   ├── Plugins/WebView2/     WebView2 离线安装器（系统缺失时自动安装）
│   ├── Lang/                 界面语言包（11 种语言 JSON，可自行修改或扩展）
│   └── mewto.db              配置库（目录记忆）
├── Tmp/                      默认输出目录
├── MewTo喵呜转视频转换工具操作使用手册.docx
└── GPLv3/                    开源法律文件与完整源码
```

### 从源码编译

见 [BUILD.md](BUILD.md)：需要 Go 1.26+，无 CGO 依赖，一条 `go build` 即可完成编译。

### 许可证

本项目以 [GNU GPL v3](LICENSE) 开源发布。随包分发的 FFmpeg 为 GPLv3+ 构建，许可兼容；全部第三方组件及其许可声明见 [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt)。

版权所有 (C) 2026 喵呜 · 问题反馈：mewtos@126.com
