# MewTo喵呜转 · 视频批量转换工具

**[English](README.md)**

绿色免安装的 Windows 视频批量转码工具：视频转 MP4、提取音频、抽帧导出图片，支持 51 种输入格式。内置 FFmpeg 转码引擎，全程离线可用，适用于涉密与网络隔离环境。

License: GPL-3.0

![主界面](docs/screenshot-main-zh.png)

## 功能特性

- **批量转 MP4**：H.264 / H.265 编码；压缩模式（按目标体积百分比）与画质模式（CQ/CRF）双轨；自动调用 NVIDIA / Intel / AMD 硬件加速
- **提取音频**：独立音频文件输出，码率可选
- **抽帧导出图片**：0.5–10 秒间隔批量导出 JPG / PNG
- **51 种输入格式**：常见视频容器（MP4 / AVI / MKV / MOV / FLV / WMV / TS / WEBM …）、监控专有格式（大华 DAV / 海康 MP4 / DVR / WTV …）、GIF 等
- **损坏文件自动标注原因**，转换失败不删除原文件、自动清理半成品
- **转换成功后可自动删除原视频**——移入系统回收站，随时可还原
- 递归扫描子目录（自动跳过输出目录防重复转换）；目录选择即存 SQLite，下次启动自动恢复
- 界面状态、转换进度、失败原因一目了然
- **多国语言界面**：内置 11 种语言，右上角下拉即时切换，无需重启

## 多国语言界面

界面语言内置 11 种：

| 语言 | 代码 | 语言包文件 | 备注 |
|---|---|---|---|
| English（英语） | `en` | `en.json` | **默认语言** |
| 简体中文 | `zh-CN` | `zh-CN.json` | |
| 繁體中文（ Traditional Chinese） | `zh-TW` | `zh-TW.json` | |
| 日本語（日语） | `ja` | `ja.json` | |
| 한국어（韩语） | `ko` | `ko.json` | |
| Español（西班牙语） | `es` | `es.json` | |
| Português (Brasil)（巴西葡萄牙语） | `pt-BR` | `pt-BR.json` | |
| Français（法语） | `fr` | `fr.json` | |
| Deutsch（德语） | `de` | `de.json` | |
| Русский（俄语） | `ru` | `ru.json` | |
| Italiano（意大利语） | `it` | `it.json` | |

- 主界面右上角下拉框选择，**即时生效、无需重启**；选择自动记忆，下次启动保持
- **窗口标题跟随界面语言**：如英文界面显示「MewTo Video Converter」，简体中文界面显示「MewTo喵呜转视频转换工具」
- 语言包为发布包 `Module/Lang/` 下的 JSON 文本文件，离线可用，可直接修改译法
- 新增语言：按语言代码放置 `Module/Lang/<code>.json`（可复制 `en.json` 作模板翻译），并在源码 `i18n.go` 的语言名单中登记后重新编译

## 下载与使用

到 [Releases](../../releases) 页下载**完整绿色包**（约 700MB 压缩包）：

1. 解压到任意目录
2. 双击 `MewTo.exe` 即用
3. **全程无需联网**——FFmpeg 引擎与 WebView2 运行时安装器全部随包自带
4. 若系统缺少 WebView2（部分精简版 Win10），首次运行会引导自动安装，无需手动处理

> 完整包为何这么大？主程序仅 15MB，其余为随包直接分发的 FFmpeg 转码引擎（约 428MB）与 WebView2 离线安装器（约 281MB）。所有依赖随包配齐，才能保证脱网环境开箱即用。请勿删减目录内容。

## 目录结构（发布包）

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

## 从源码编译

见 [BUILD.md](BUILD.md)：需要 Go 1.26+，无 CGO 依赖，一条 `go build` 即可完成编译。

## 许可证

本项目以 [GNU GPL v3](LICENSE) 开源发布。随包分发的 FFmpeg 为 GPLv3+ 构建，许可兼容；全部第三方组件及其许可声明见 [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt)。

版权所有 (C) 2026 喵呜 · 问题反馈：mewtos@126.com
