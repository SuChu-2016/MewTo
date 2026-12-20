package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// hiddenCmd 创建不弹出控制台窗口的子进程（GUI 程序调用 ffmpeg/ffprobe 必需）
func hiddenCmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	var cmd *exec.Cmd
	if ctx != nil {
		cmd = exec.CommandContext(ctx, name, args...)
	} else {
		cmd = exec.Command(name, args...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

// FileInfo 单个待转换文件（ffprobe 探测结果）
type FileInfo struct {
	Path     string  `json:"path"`
	Name     string  `json:"name"`
	Size     int64   `json:"size"`
	VCodec   string  `json:"vcodec"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	FPS      float64 `json:"fps"`
	Duration float64 `json:"duration"`
	BitRate  int64   `json:"bitRate"` // 源总码率 bps（无则按 大小/时长 估算）
	HasAudio bool    `json:"hasAudio"`
	ACodec   string  `json:"acodec"`
	// Err 非空表示该文件无法读取（损坏/不完整/非视频），只用于在列表中提示，不参与转换
	Err string `json:"err"`
}

// Settings 转换参数（前端可查看与修改）
type Settings struct {
	Encoder       string `json:"encoder"`      // auto/nvenc/qsv/amf/cpu
	VideoCodec    string `json:"videoCodec"`   // h264/hevc
	Quality       int    `json:"quality"`      // cq/crf 值
	Preset        string `json:"preset"`       // fast/balanced/quality/slow
	AudioMode     string `json:"audioMode"`    // aac/copy
	AudioBitrate  int    `json:"audioBitrate"` // kbps
	Mode          string `json:"mode"`         // smaller=保证更小 / quality=定画质
	TargetPct     int    `json:"targetPct"`    // smaller 模式：目标码率为源码率百分比
	OutputDir     string `json:"outputDir"`
	Recursive     bool   `json:"recursive"`
	DeleteAfter   bool    `json:"deleteAfter"`   // 转换完成后删除原文件
	AudioOnly     bool    `json:"audioOnly"`     // 只导出音频为 MP3
	ImageOnly     bool    `json:"imageOnly"`     // 导出 JPG 抽帧
	FrameInterval float64 `json:"frameInterval"` // 抽帧间隔（秒），默认 1.0
	ImageMaxWidth int     `json:"imageMaxWidth"` // JPG 最大宽度（0=保持原宽）
	ImageQuality  int     `json:"imageQuality"`  // JPG 质量 1-31（越小越好，ffmpeg q:v）
	LastSourceDir string `json:"lastSourceDir"`
	Lang          string `json:"lang"` // 界面语言（en 为默认，见 i18n.go langList）
}

// InitInfo 启动时返回给前端的信息
type InitInfo struct {
	FfmpegPath  string   `json:"ffmpegPath"`
	FfprobePath string   `json:"ffprobePath"`
	DbOk        bool     `json:"dbOk"`
	Settings    Settings `json:"settings"`
}

// App 应用主体
type App struct {
	ctx      context.Context
	ffmpeg   string
	ffprobe  string
	db       *DB
	mu       sync.Mutex
	running  bool
	stopFlag bool
	curCmd   *exec.Cmd
	settings Settings
	// crashCodecs 记录已知会让 GPU 编码器崩溃的源视频编码格式，
	// 后续同格式文件直接走 CPU，避免每个文件都白跑一遍崩溃
	crashCodecs map[string]bool
	// langDict 当前语言文案字典（i18n），启动与切换语言时重载
	langDict map[string]string
}

// NewApp 创建应用（默认建议参数）
func NewApp() *App {
	return &App{
		crashCodecs: map[string]bool{},
		langDict:    map[string]string{},
		settings: Settings{
			Mode:          "smaller",
			Lang:          "en",
			TargetPct:     75,
			DeleteAfter:   true,
			AudioOnly:     false,
			ImageOnly:     false,
			FrameInterval: 1.0,
			ImageMaxWidth: 0, // 0 = 保持原宽
			ImageQuality:  8,  // ffmpeg q:v，值越小质量越好（1=最高，31=最低），8 ≈ 80% 画质
			Encoder:       "auto",
			VideoCodec:    "h264",
			Quality:       23,
			Preset:        "balanced",
			AudioMode:     "aac",
			AudioBitrate:  128,
		},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.ffmpeg = findTool("ffmpeg.exe")
	a.ffprobe = findTool("ffprobe.exe")
	// 数据库优先放 Module 子目录（离线部署时和 ffmpeg 一起）；没有 Module 则用 exe 同目录
	if dbPath := moduleDBPath(); dbPath != "" {
		if db, err := OpenDB(dbPath); err == nil {
			a.db = db
		}
	}
	if s, ok := a.db.LoadSettings(); ok {
		a.settings = s
	}
	if a.settings.Lang == "" {
		a.settings.Lang = "en"
	}
	a.loadLang()
	a.applyTitle()
}

func (a *App) shutdown(ctx context.Context) {
	a.Stop()
	a.db.Close()
}

// GetInitInfo 启动信息（ffmpeg 路径、数据库状态、已保存的设置）
func (a *App) GetInitInfo() InitInfo {
	return InitInfo{
		FfmpegPath:  a.ffmpeg,
		FfprobePath: a.ffprobe,
		DbOk:        a.db != nil,
		Settings:    a.settings,
	}
}

// SaveDirs 即时保存扫描目录与输出目录到 SQLite（选目录时自动调用，下次启动自动恢复）
func (a *App) SaveDirs(scanDir, outputDir string) {
	a.db.SaveDirs(scanDir, outputDir)
}

// DetectGPU 探测可用的 GPU 编码器，返回 ["nvenc","qsv","amf"] 子集
func (a *App) DetectGPU() []string {
	if a.ffmpeg == "" {
		return nil
	}
	var ok []string
	tests := []struct{ key, enc string }{
		{"nvenc", "h264_nvenc"},
		{"qsv", "h264_qsv"},
		{"amf", "h264_amf"},
	}
	for _, t := range tests {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cmd := hiddenCmd(ctx, a.ffmpeg, "-hide_banner", "-v", "error",
			"-f", "lavfi", "-i", "color=c=black:s=256x256:r=10:d=0.3",
			"-frames:v", "3", "-c:v", t.enc, "-f", "null", "-")
		err := cmd.Run()
		cancel()
		if err == nil {
			ok = append(ok, t.key)
		}
	}
	if len(ok) > 0 {
		a.log("info", "", a.Lf("log.gpu.ok", strings.Join(ok, ", ")))
	} else {
		a.log("info", "", a.L("log.gpu.none"))
	}
	return ok
}

// PickFolder 弹出系统目录选择框
func (a *App) PickFolder() (string, error) {
	return wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{Title: "选择目录"})
}

// videoExts 支持的源视频扩展名
var videoExts = map[string]bool{
	// 传统视频格式
	".avi": true, ".divx": true, ".dat": true, ".vdat": true,
	// Windows / Real 系
	".wmv": true, ".asf": true, ".rm": true, ".rmvb": true, ".ram": true,
	// Apple / MP4 系
	".mov": true, ".mp4": true, ".m4v": true, ".3gp": true, ".3g2": true, ".3gp2": true, ".m2v": true,
	".qt": true, ".3gpp": true, ".3gpp2": true,
	// MPEG / VCD / DVD / MPEG-TS 系
	".mpeg": true, ".mpg": true, ".vob": true,
	".ts": true, ".m2ts": true, ".m2t": true, ".trp": true, ".mts": true,
	".mpe": true, ".m1v": true, ".m2p": true, ".tts": true,
	// Windows 媒体中心 / 机顶盒录像
	".wtv": true, ".dvr-ms": true, ".dvr": true,
	// Flash / 流媒体系
	".flv": true, ".f4v": true, ".swf": true,
	// Web / 开源系（含 GIF 动图）
	".webm": true, ".mkv": true, ".ogv": true, ".gif": true,
	// 专业 / 摄像机 / 监控
	".mxf": true, ".mod": true, ".tod": true, ".dav": true, ".dv": true, ".amv": true,
	// 裸码流
	".h264": true, ".264": true, ".h265": true, ".265": true, ".hevc": true,
}

// ScanDir 扫描目录下的视频文件并逐个探测信息
func (a *App) ScanDir(dir string, recursive bool) ([]FileInfo, error) {
	if a.ffprobe == "" {
		return nil, fmt.Errorf("未找到 ffprobe.exe，无法读取视频信息")
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("目录无效：%s", dir)
	}
	var paths []string
	skippedTmp := false
	if recursive {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			// 跳过默认输出目录 Tmp，避免把转换成品再扫进来造成重复转换
			if d.IsDir() {
				if p != dir && d.Name() == "Tmp" {
					skippedTmp = true
					return fs.SkipDir
				}
				return nil
			}
			if videoExts[strings.ToLower(filepath.Ext(d.Name()))] {
				paths = append(paths, p)
			}
			return nil
		})
	} else {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range ents {
			if !e.IsDir() && videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
				paths = append(paths, filepath.Join(dir, e.Name()))
			}
		}
	}
	sort.Strings(paths)
	out := make([]FileInfo, 0, len(paths))
	badCount := 0
	for _, p := range paths {
		fi, err := a.probe(p)
		if err != nil {
			// 读不了的文件同样列出并标注原因，避免用户以为文件"消失"了
			bad := FileInfo{Path: p, Name: filepath.Base(p), Err: err.Error()}
			if st, e := os.Stat(p); e == nil {
				bad.Size = st.Size()
			}
			out = append(out, bad)
			badCount++
			continue
		}
		out = append(out, fi)
		a.db.UpsertFile(fi)
	}
	if recursive {
		a.log("info", "", a.Lf("log.scan.rec", dir, len(out), badCount))
	} else {
		a.log("info", "", a.Lf("log.scan.norec", dir, len(out), badCount))
	}
	if skippedTmp {
		a.log("info", "", a.L("log.skip.tmp"))
	}
	return out, nil
}

// probe 用 ffprobe 读取单个文件信息
func (a *App) probe(path string) (FileInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := hiddenCmd(ctx, a.ffprobe, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", path)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return FileInfo{}, fmt.Errorf("%s", simplifyProbeErr(errb.String(), err))
	}
	var d probeData
	if json.Unmarshal([]byte(out.String()), &d) != nil {
		return FileInfo{}, fmt.Errorf("视频信息解析失败")
	}
	fi := FileInfo{Path: path, Name: filepath.Base(path)}
	var v *probeStream
	for i := range d.Streams {
		s := &d.Streams[i]
		// 跳过封面缩略图流（attached_pic，如 WMV 的 mjpeg 封面），只认主视频
		if s.CodecType == "video" && v == nil && s.Disposition.AttachedPic == 0 {
			v = s
		} else if s.CodecType == "audio" && fi.ACodec == "" {
			fi.ACodec = s.CodecName
			fi.HasAudio = true
		}
	}
	if v == nil {
		return FileInfo{}, fmt.Errorf("文件中没有视频流")
	}
	fi.VCodec = v.CodecName
	fi.Width = v.Width
	fi.Height = v.Height
	fi.FPS = parseRate(v.AvgFrameRate)
	if f, err := strconv.ParseFloat(d.Format.Duration, 64); err == nil {
		fi.Duration = f
	}
	if br, err := strconv.ParseInt(d.Format.BitRate, 10, 64); err == nil && br > 0 {
		fi.BitRate = br
	} else if fi.Duration > 0 && fi.Size > 0 {
		fi.BitRate = int64(float64(fi.Size) * 8 / fi.Duration)
	}
	if s, err := strconv.ParseInt(d.Format.Size, 10, 64); err == nil {
		fi.Size = s
	} else if st, err := os.Stat(path); err == nil {
		fi.Size = st.Size()
	}
	return fi, nil
}

// simplifyProbeErr 把 ffprobe 的原始报错转成用户能看懂的原因
func simplifyProbeErr(stderr string, err error) string {
	msg := strings.TrimSpace(stderr)
	switch {
	case strings.Contains(msg, "moov atom not found"):
		return "文件不完整（缺少索引 moov，多为传输/录制中断）"
	case strings.Contains(msg, "Invalid data found"):
		return "文件损坏或不是有效视频（无法识别格式）"
	case strings.Contains(msg, "No such file"):
		return "文件不存在或无法访问"
	case strings.Contains(msg, "Permission denied"):
		return "没有读取权限"
	}
	if msg == "" {
		return "无法读取：" + err.Error()
	}
	// 取最后一行原始报错，去掉文件路径前缀
	if i := strings.LastIndex(msg, "\n"); i >= 0 {
		msg = msg[i+1:]
	}
	if len(msg) > 120 {
		msg = msg[:120] + "…"
	}
	return "无法读取：" + msg
}

// GetHistory 查询转换历史（SQLite）
func (a *App) GetHistory() []FileRecord {
	return a.db.GetHistory(300)
}

// GetLogs 查询运行日志（SQLite）
func (a *App) GetLogs(limit int) []LogRecord {
	return a.db.GetLogs(limit)
}

// ClearHistory 清空转换记录（含运行中被删 DB 的自愈重建）
func (a *App) ClearHistory() {
	a.db.ClearFiles()
	a.log("info", "", a.L("log.hist.clear"))
}

// ClearLogs 清空运行日志
func (a *App) ClearLogs() {
	a.db.ClearLogs()
	if a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "logsCleared", nil)
	}
	a.log("info", "", a.L("log.logs.clear"))
}

// codecCrashed 该源视频编码格式是否已知会导致 GPU 编码器崩溃
func (a *App) codecCrashed(codec string) bool {
	if codec == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.crashCodecs[codec]
}

// markCodecCrash 记录会导致 GPU 编码器崩溃的源视频编码格式
func (a *App) markCodecCrash(codec string) {
	if codec == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.crashCodecs[codec] = true
}

// IsRunning 是否有转换任务进行中
func (a *App) IsRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running
}

// log 写入 SQLite 并推送给前端日志面板
func (a *App) log(level, file, msg string) {
	ts := time.Now().Format("2006-01-02 15:04:05")
	a.db.InsertLog(ts, level, file, msg)
	if a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "log", map[string]interface{}{
			"ts": ts, "level": level, "file": file, "msg": msg,
		})
	}
}

// findTool 依次在 exe\Module\FFmpeg / exe\FFmpeg / exe\bin / exe 本身 / PATH 中查找工具
func findTool(exe string) string {
	if p, err := os.Executable(); err == nil {
		base := filepath.Dir(p)
		for _, c := range []string{
			filepath.Join(base, "Module", "FFmpeg", exe),  // 新布局：exe\Module\FFmpeg\ffmpeg.exe
			filepath.Join(base, "FFmpeg", exe),             // 旧布局：exe\FFmpeg\ffmpeg.exe
			filepath.Join(base, "bin", exe),                // Run\AVI2MP4.exe -> bin\ffmpeg.exe
			filepath.Join(filepath.Dir(base), "bin", exe),  // exe 上级目录的 bin（兼容）
			filepath.Join(base, exe),                       // 同目录
		} {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	}
	if p, err := exec.LookPath(exe); err == nil {
		if abs, err2 := filepath.Abs(p); err2 == nil {
			return abs
		}
		return p
	}
	return ""
}

// moduleDBPath 返回 Module 子目录下的 DB 路径（若 Module 不存在则用 exe 同目录）
func moduleDBPath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	base := filepath.Dir(p)
	module := filepath.Join(base, "Module")
	if info, err := os.Stat(module); err == nil && info.IsDir() {
		return filepath.Join(module, "mewto.db")
	}
	return filepath.Join(base, "mewto.db")
}

// probeData ffprobe JSON 输出结构
type probeStream struct {
	CodecType    string `json:"codec_type"`
	CodecName    string `json:"codec_name"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	AvgFrameRate string `json:"avg_frame_rate"`
	Disposition  struct {
		AttachedPic int `json:"attached_pic"`
	} `json:"disposition"`
}

type probeData struct {
	Streams []probeStream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
		BitRate  string `json:"bit_rate"`
		Size     string `json:"size"`
	} `json:"format"`
}

// parseRate 解析 "30000/1001" 这类帧率
func parseRate(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "0/0" {
		return 0
	}
	if i := strings.Index(s, "/"); i >= 0 {
		n, err1 := strconv.ParseFloat(s[:i], 64)
		d, err2 := strconv.ParseFloat(s[i+1:], 64)
		if err1 == nil && err2 == nil && d > 0 {
			return n / d
		}
		return 0
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
