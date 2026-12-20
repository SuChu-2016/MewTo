# MewTo 桌面版编译说明

## 环境

- Go 1.26 及以上（以 `desktop/go.mod` 为准）
- Windows 10/11
- 无需 CGO、无需 Wails CLI（前端资源经 go:embed 直接嵌入二进制）

## 编译命令

在本目录（`desktop/`）内执行：

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
  -tags desktop,production -ldflags '-s -w -H windowsgui' \
  -o MewTo.exe .
```

首次编译前拉取依赖：

```bash
go mod download
```

## 源码结构

| 文件 | 说明 |
|------|------|
| `main.go` | 程序入口与窗口/标题配置 |
| `app.go` | 应用主体、目录扫描、SQLite 设置存取 |
| `convert.go` | 转码队列、FFmpeg 参数构建、进度与结果事件 |
| `i18n.go` | 多国语言：语言名单、语言包加载与热切换（语言包位于 `Module/Lang/*.json`，英语 en 为默认兜底） |
| `trash.go` | 回收站删除（SHFileOperationW） |
| `webview2_setup.go` | WebView2 运行时检测与静默安装 |
| `db.go` / `dbtool/` | SQLite 初始化与维护工具 |
| `frontend/` | 前端页面（index.html、css、js；经 `window.go` 调用后端） |
| `icon.ico` / `versioninfo.json` / `rsrc_windows_amd64.syso` | 图标与版本资源（.syso 可由 icon.ico 经 rsrc 工具重新生成） |
| `wails.json` | Wails 项目配置 |

## 运行说明

编译产物 `MewTo.exe` 需与发布包中的 `Module/`（FFmpeg 引擎、WebView2 安装器与界面语言包）配套使用：程序在运行目录下按 `Module\FFmpeg\ffmpeg.exe` 查找引擎，按 `Module\Lang\*.json` 加载界面语言包。自行编译后请复制发布包的 `Module` 目录到 exe 同级目录。

## 验证记录

2026-12-19：本源码独立编译通过，产物与发布版 MewTo.exe 逐字节等大（15,575,040 字节）。

2026-12-20：v0.7.7-beta.1（新增多国语言界面）编译通过，产物 15,589,376 字节。

## 再分发

依据 GPL v3 分发本源码或其编译产物时，须一并提供 `LICENSE`、`COPYRIGHT`、`THIRD-PARTY-NOTICES.txt`。
