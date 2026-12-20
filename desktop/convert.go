package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Start 启动转换队列（后台 goroutine 执行，进度通过事件推送）
func (a *App) Start(files []FileInfo, settings Settings) error {
	if a.ffmpeg == "" {
		return fmt.Errorf("未找到 ffmpeg.exe")
	}
	if len(files) == 0 {
		return fmt.Errorf("文件列表为空")
	}
	// 过滤掉无法读取的文件（列表中仅作提示，不参与转换）
	valid := make([]FileInfo, 0, len(files))
	for _, f := range files {
		if f.Err == "" {
			valid = append(valid, f)
		}
	}
	if len(valid) == 0 {
		return fmt.Errorf("选中的文件都无法读取，无法转换")
	}
	files = valid
	// OutputDir 为空时，自动用源文件目录下的 Tmp 子目录
	if settings.OutputDir == "" {
		srcDir := filepath.Dir(files[0].Path)
		settings.OutputDir = filepath.Join(srcDir, "Tmp")
		a.log("info", "", "输出目录未设置，自动使用 "+settings.OutputDir)
	}
	if err := os.MkdirAll(settings.OutputDir, 0o755); err != nil {
		return fmt.Errorf("输出目录无效：%v", err)
	}
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return fmt.Errorf("已有转换任务在进行")
	}
	a.running = true
	a.stopFlag = false
	a.mu.Unlock()
	go a.runQueue(files, settings)
	return nil
}

// Stop 停止当前转换并取消剩余队列
func (a *App) Stop() {
	a.mu.Lock()
	a.stopFlag = true
	c := a.curCmd
	a.mu.Unlock()
	if c != nil && c.Process != nil {
		_ = c.Process.Kill()
	}
}

func (a *App) stopped() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopFlag
}

// runQueue 顺序处理队列，逐个转换并广播进度
func (a *App) runQueue(files []FileInfo, s Settings) {
	defer func() {
		a.mu.Lock()
		a.running = false
		a.curCmd = nil
		a.mu.Unlock()
	}()

	// 注意：这里不回写 a.settings（它仅供启动时回填 UI），避免跨 goroutine 数据竞争
	a.db.SaveSettings(s)

	wruntime.EventsEmit(a.ctx, "queueStart", map[string]interface{}{"count": len(files)})
	modeDesc := "定画质 Q" + strconv.Itoa(s.Quality)
	if s.Mode != "quality" {
		pct := s.TargetPct
		if pct < 50 || pct > 90 {
			pct = 75
		}
		modeDesc = fmt.Sprintf("限制码率（源码率 %d%%，保证更小）", pct)
	}
	a.log("info", "", fmt.Sprintf("开始转换队列：%d 个文件 | 编码器 %s | %s | %s",
		len(files), s.Encoder, strings.ToUpper(s.VideoCodec), modeDesc))

	var done, failed, cancelled int
	var inBytes, outBytes int64

	// 输出路径去重：每个源视频在 OutputDir 下建同名子目录
	// 视频 → Tmp/myvideo/myvideo.mp4
	// 音频 → Tmp/myvideo/myvideo.mp3
	// 图片 → Tmp/myvideo/frame_000001.jpg...
	used := map[string]bool{}
	outPathFor := func(fi FileInfo) string {
		srcBase := baseName(fi.Name)
		// 源视频名子目录（去重）
		dir := filepath.Join(s.OutputDir, srcBase)
		if used[dir] {
			srcExt := strings.TrimPrefix(strings.ToLower(filepath.Ext(fi.Name)), ".")
			dir = filepath.Join(s.OutputDir, srcBase+"_"+srcExt)
			for i := 2; used[dir]; i++ {
				dir = filepath.Join(s.OutputDir, fmt.Sprintf("%s_%s_%d", srcBase, srcExt, i))
			}
		}
		used[dir] = true
		if s.ImageOnly {
			return dir // 图片模式返回目录，ffmpeg 直接写 frame_%06d.jpg
		}
		outExt := ".mp4"
		if s.AudioOnly { outExt = ".mp3" }
		return filepath.Join(dir, srcBase+outExt)
	}

	for i := range files {
		if a.stopped() {
			break
		}
		fi := files[i]
		outPath := outPathFor(fi)
		// 每个文件用独立参数副本，避免单个文件的自动调整影响后续文件
		fs := s
		// 只导出音频时，无音频轨的文件直接标注失败，不浪费 ffmpeg 运行
		if fs.AudioOnly && !fi.HasAudio {
			a.log("warn", fi.Name, "该文件没有音频轨，无法导出 MP3")
			failed++
			a.db.UpdateFileResult(fi.Path, "failed", "", 0,
				"没有音频轨", time.Now().Format("2006-01-02 15:04:05"), "")
			wruntime.EventsEmit(a.ctx, "fileDone", map[string]interface{}{
				"path": fi.Path, "status": "failed", "newSize": 0,
				"oldSize": fi.Size, "err": "没有音频轨", "outPath": "",
			})
			continue
		}
		// 音频"复制"模式下，若源音频不兼容 MP4 容器（如 WMA），自动回退 AAC 重编码
		if fs.AudioMode == "copy" && fi.HasAudio && !mp4CompatibleAudio(fi.ACodec) {
			fs.AudioMode = "aac"
			a.log("warn", fi.Name, fmt.Sprintf("音频编码 %s 不兼容 MP4 容器，已自动回退 AAC 重编码", fi.ACodec))
		}
		// 分辨率低于 GPU 编码器最小尺寸限制时（如 128x96），自动回退 CPU 编码
		if fs.Encoder != "cpu" && (fi.Width < 160 || fi.Height < 120) {
			a.log("warn", fi.Name, fmt.Sprintf("分辨率 %dx%d 低于 GPU 编码器最小限制，已自动回退 CPU 编码", fi.Width, fi.Height))
			fs.Encoder = "cpu"
		}
		// 同编码格式曾导致 GPU 编码器崩溃，直接走 CPU，避免反复白跑
		if fs.Encoder != "cpu" && a.codecCrashed(fi.VCodec) {
			a.log("warn", fi.Name, fmt.Sprintf("源编码 %s 已知会导致 GPU 编码器崩溃，直接使用 CPU 编码", fi.VCodec))
			fs.Encoder = "cpu"
		}
		// 源码率元数据异常时提示（VCD 镜像等容器常给出 Gbps 级错误码率）
		if fi.BitRate <= 0 || fi.BitRate > 50_000_000 {
			a.log("warn", fi.Name, fmt.Sprintf("源码率元数据异常（%d bps），已按分辨率估算目标码率", fi.BitRate))
		}
		started := time.Now().Format("2006-01-02 15:04:05")
		wruntime.EventsEmit(a.ctx, "fileStart", map[string]interface{}{"path": fi.Path})
		a.log("info", fi.Name, "开始转换 → "+outPath)
		a.log("info", fi.Name, "ffmpeg "+humanArgs(fi, outPath, fs))

		// 逐级降级重试：GPU 崩溃→改用 CPU，音频异常→强制声道映射→丢弃音频
		var status string
		var newSize int64
		var errMsg string
		for attempt := 0; attempt < 3; attempt++ {
			status, newSize, errMsg = a.convertOne(fi, outPath, fs)
			if status != "failed" {
				break
			}
			if fs.Encoder != "cpu" && isCrashErr(errMsg) {
				a.log("warn", fi.Name, "GPU 编码器异常崩溃，已改用 CPU 编码重试")
				fs.Encoder = "cpu"
				a.markCodecCrash(fi.VCodec)
				continue
			}
			if fi.HasAudio && isAudioDecodeErr(errMsg) {
				if fs.AudioMode == "aac" {
					a.log("warn", fi.Name, "音频流异常（声道布局损坏），改用强制声道映射重试")
					fs.AudioMode = "pan"
					continue
				}
				if fs.AudioMode == "pan" {
					a.log("warn", fi.Name, "音频仍无法处理，改为丢弃音频重试")
					fs.AudioMode = "none"
					continue
				}
			}
			break // 无法再降级
		}
		finished := time.Now().Format("2006-01-02 15:04:05")

		switch status {
		case "done":
			done++
			inBytes += fi.Size
			outBytes += newSize
			ratio := ""
			if fi.Size > 0 {
				ratio = fmt.Sprintf("压缩至 %.1f%%", float64(newSize)/float64(fi.Size)*100)
			}
			a.log("info", fi.Name, fmt.Sprintf("完成：%s → %s（%s）", fmtSize(fi.Size), fmtSize(newSize), ratio))
			// 勾选了"转换成功后删除原文件"：移入系统回收站，可随时还原
			if s.DeleteAfter {
				if err := deleteToTrash(fi.Path); err == nil {
					a.log("info", fi.Name, "原文件已移入回收站")
					wruntime.EventsEmit(a.ctx, "fileDeleted", map[string]interface{}{"path": fi.Path})
				} else {
					a.log("warn", fi.Name, "移入回收站失败："+err.Error())
				}
			}
		case "failed":
			failed++
			a.log("error", fi.Name, "失败："+errMsg)
		default:
			cancelled++
			a.log("warn", fi.Name, "已取消")
		}
		a.db.UpdateFileResult(fi.Path, status, outPath, newSize, errMsg, started, finished)
		wruntime.EventsEmit(a.ctx, "fileDone", map[string]interface{}{
			"path": fi.Path, "status": status, "newSize": newSize,
			"oldSize": fi.Size, "err": errMsg, "outPath": outPath,
		})
	}

	if a.stopped() {
		cancelled += len(files) - done - failed - cancelled
	}
	wruntime.EventsEmit(a.ctx, "allDone", map[string]interface{}{
		"total": len(files), "done": done, "failed": failed, "cancelled": cancelled,
		"inBytes": inBytes, "outBytes": outBytes,
	})
	a.log("info", "", fmt.Sprintf("队列结束：成功 %d / 失败 %d / 取消 %d | 总计 %s → %s",
		done, failed, cancelled, fmtSize(inBytes), fmtSize(outBytes)))
}

// convertOne 转换单个文件，解析 -progress 输出实时推送进度
func (a *App) convertOne(fi FileInfo, outPath string, s Settings) (string, int64, string) {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "failed", 0, err.Error()
	}
	args := buildArgs(fi, outPath, s)
	cmd := hiddenCmd(nil, a.ffmpeg, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "failed", 0, err.Error()
	}
	errBuf := &limitBuffer{max: 4000}
	cmd.Stderr = errBuf
	if err := cmd.Start(); err != nil {
		return "failed", 0, err.Error()
	}
	a.mu.Lock()
	a.curCmd = cmd
	a.mu.Unlock()

	lastSpeed := ""
	lastEmit := time.Now()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 64*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		k := line[:eq]
		v := strings.TrimSpace(line[eq+1:])
		switch k {
		case "speed":
			lastSpeed = v
		case "out_time_us":
			cur, _ := strconv.ParseFloat(v, 64)
			cur /= 1e6
			if time.Since(lastEmit) < 120*time.Millisecond {
				continue
			}
			lastEmit = time.Now()
			var pct interface{}
			if fi.Duration > 0 {
				p := cur / fi.Duration * 100
				if p < 0 {
					p = 0
				}
				if p > 99.5 {
					p = 99.5
				}
				pct = p
			}
			wruntime.EventsEmit(a.ctx, "fileProgress", map[string]interface{}{
				"path": fi.Path, "pct": pct, "time": cur, "speed": lastSpeed,
			})
		}
	}
	_ = cmd.Wait()
	a.mu.Lock()
	a.curCmd = nil
	a.mu.Unlock()

	if a.stopped() {
		// 手动停止时 ffmpeg 输出必然是半成品，清理残留避免留下损坏文件
		if s.ImageOnly {
			_ = os.RemoveAll(outPath)
		} else {
			_ = os.Remove(outPath)
		}
		return "cancelled", 0, ""
	}
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if code == 0 {
		var sz int64
		if s.ImageOnly {
			// 图片模式：outPath 是目录，扫里面的 jpg 累加
			if entries, err := os.ReadDir(outPath); err == nil {
				var jpgCount int
				for _, e := range entries {
					if e.IsDir() { continue }
					low := strings.ToLower(e.Name())
					if strings.HasSuffix(low, ".jpg") || strings.HasSuffix(low, ".jpeg") {
						if st, err2 := e.Info(); err2 == nil { sz += st.Size() }
						jpgCount++
					}
				}
				if jpgCount == 0 {
					_ = os.RemoveAll(outPath)
					return "failed", 0, "未生成任何 JPG 图片"
				}
			}
		} else {
			if st, err := os.Stat(outPath); err == nil {
				sz = st.Size()
			}
			if sz < 16*1024 {
				if sz > 0 { _ = os.Remove(outPath) }
				return "failed", 0, fmt.Sprintf("源数据损坏，仅输出 %d 字节无效内容", sz)
			}
		}
		if fi.Duration > 0 {
			wruntime.EventsEmit(a.ctx, "fileProgress", map[string]interface{}{"path": fi.Path, "pct": float64(100)})
		}
		return "done", sz, ""
	}
	msg := strings.TrimSpace(errBuf.String())
	// 退出码放在末尾，确保按尾部截断后仍能保留，用于识别进程崩溃
	if msg == "" {
		msg = fmt.Sprintf("ffmpeg 退出码 %d", code)
	} else {
		msg = fmt.Sprintf("%s | ffmpeg 退出码 %d", msg, code)
	}
	if len(msg) > 500 {
		msg = "…" + msg[len(msg)-500:]
	}
	return "failed", 0, msg
}

// humanArgs 生成不含管理参数的 ffmpeg 命令字符串（用于日志/预览）
func humanArgs(fi FileInfo, outPath string, s Settings) string {
	args := buildArgs(fi, outPath, s)
	var parts []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-hide_banner", "-nostats":
			continue
		case "-loglevel", "-progress", "-err_detect", "-max_error_rate":
			i++
			continue
		}
		parts = append(parts, args[i])
	}
	return strings.Join(parts, " ")
}

// PreviewCommand 生成实际执行的 ffmpeg 命令（供日志/预览）
func (a *App) PreviewCommand(fi FileInfo, s Settings) string {
	outDir := s.OutputDir
	if outDir == "" { outDir = filepath.Join(filepath.Dir(fi.Path), "Tmp") }
	srcBase := baseName(fi.Name)
	sub := filepath.Join(outDir, srcBase)
	var outPath string
	if s.ImageOnly {
		outPath = sub
	} else if s.AudioOnly {
		outPath = filepath.Join(sub, srcBase+".mp3")
	} else {
		outPath = filepath.Join(sub, srcBase+".mp4")
	}
	return "ffmpeg " + humanArgs(fi, outPath, s)
}

// buildArgs 组装 ffmpeg 参数。
// 默认"smaller"模式：以源码率的百分比做受限 VBR，保证输出比原文件小
// （H.264 压缩效率约为 Xvid/DivX 的 2 倍，75% 源码率下画质不降反升）；
// "quality"模式：定画质 CQ/CRF，文件大小不可保证。
func buildArgs(fi FileInfo, outPath string, s Settings) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1",
		// 容忍损坏数据：忽略探测到的解码错误，且不因解码错误率超限而中止
		// （默认 2/3 就放弃，很多老 VCD/网络流传文件会因此整批失败）
		"-err_detect", "ignore_err", "-max_error_rate", "1.0",
		"-y", "-i", fi.Path}

	// ========== 音频-only 模式 ==========
	if s.AudioOnly {
		if !fi.HasAudio {
			return append(args, "-f", "null", "-")
		}
		args = append(args, "-map", "0:a:0?",
			"-vn", "-c:a", "libmp3lame", "-ac", "2",
			"-b:a", strconv.Itoa(s.AudioBitrate)+"k",
			"-f", "mp3", outPath)
		return args
	}

	// ========== JPG 抽帧模式 ==========
	if s.ImageOnly {
		if fi.Width <= 0 || fi.Height <= 0 {
			return append(args, "-f", "null", "-")
		}
		// fps=间隔秒倒数，比如 1s/张 → fps=1，0.5s/张 → fps=2
		interval := s.FrameInterval
		if interval <= 0 { interval = 1.0 }
		fps := 1.0 / interval
		// scale 滤镜：最大宽度限制，保持比例
		var vf string
		if s.ImageMaxWidth > 0 && fi.Width > s.ImageMaxWidth {
			vf = fmt.Sprintf("fps=%.4f,scale=%d:-2", fps, s.ImageMaxWidth)
		} else {
			vf = fmt.Sprintf("fps=%.4f", fps)
		}
		// ffmpeg q:v 范围 1(最高)~31(最低)，1~10 约等于 jpg quality 80-100
		qv := s.ImageQuality
		if qv < 1 { qv = 8 }
		if qv > 31 { qv = 31 }
		// outPath 是目录，fprintf 模板输出到里面
		template := filepath.Join(outPath, "frame_%06d.jpg")
		args = append(args, "-map", "0:V:0?",
			"-vf", vf, "-vsync", "vfr",
			"-c:v", "mjpeg", "-q:v", strconv.Itoa(qv),
			"-f", "image2", "-y", template)
		return args
	}

	// ========== 视频模式 ==========
	// 0:V:0 大写 V 表示跳过封面缩略图流，只选真正的视频流；问号表示流不存在时忽略
	args = append(args, "-map", "0:V:0?")
	withAudio := fi.HasAudio && s.AudioMode != "none"
	if withAudio {
		args = append(args, "-map", "0:a:0?")
	}
	hevc := s.VideoCodec == "hevc"

	// 视频编码器与 preset
	switch s.Encoder {
	case "nvenc":
		if hevc {
			args = append(args, "-c:v", "hevc_nvenc", "-tag:v", "hvc1")
		} else {
			args = append(args, "-c:v", "h264_nvenc")
		}
		args = append(args, "-preset", nvencPreset(s.Preset))
	case "qsv":
		if hevc {
			args = append(args, "-c:v", "hevc_qsv", "-tag:v", "hvc1")
		} else {
			args = append(args, "-c:v", "h264_qsv")
		}
		args = append(args, "-preset", qsvPreset(s.Preset))
	case "amf":
		if hevc {
			args = append(args, "-c:v", "hevc_amf", "-tag:v", "hvc1")
		} else {
			args = append(args, "-c:v", "h264_amf")
		}
		args = append(args, "-quality", "quality")
	default: // cpu
		if hevc {
			args = append(args, "-c:v", "libx265", "-tag:v", "hvc1")
		} else {
			args = append(args, "-c:v", "libx264")
		}
		args = append(args, "-preset", cpuPreset(s.Preset))
	}

	// 源码率元数据可能严重错误（如 VCD 镜像算出 Gbps 级），异常时按分辨率估算合理值
	srcBitrate := fi.BitRate
	if srcBitrate <= 0 || srcBitrate > 50_000_000 {
		srcBitrate = estimateBitrate(fi)
	}
	bitrateMode := s.Mode != "quality" && srcBitrate > 0
	if bitrateMode {
		// smaller 模式：目标总码率 = 源总码率 × pct%
		pct := s.TargetPct
		if pct < 50 || pct > 90 {
			pct = 75
		}
		totalKbps := int64(float64(srcBitrate) * float64(pct) / 100 / 1000)
		audioK := 0
		if withAudio && s.AudioMode != "copy" {
			audioK = s.AudioBitrate
		}
		vK := totalKbps - int64(audioK)
		if vK < 250 {
			vK = 250
		}
		if vK > 40000 {
			vK = 40000
		}
		vk := strconv.FormatInt(vK, 10) + "k"
		mk := strconv.FormatInt(vK*13/10, 10) + "k"
		bk := strconv.FormatInt(vK*2, 10) + "k"
		switch s.Encoder {
		case "nvenc":
			args = append(args, "-rc", "vbr", "-b:v", vk, "-maxrate", mk, "-bufsize", bk)
		case "qsv":
			args = append(args, "-b:v", vk, "-maxrate", mk, "-bufsize", bk)
		case "amf":
			args = append(args, "-rc", "vbr", "-b:v", vk, "-maxrate", mk)
		default:
			args = append(args, "-b:v", vk, "-maxrate", mk, "-bufsize", bk)
		}
	} else {
		// quality 模式：定画质
		q := strconv.Itoa(s.Quality)
		switch s.Encoder {
		case "nvenc":
			args = append(args, "-tune", "hq", "-rc", "vbr", "-cq", q, "-b:v", "0")
		case "qsv":
			args = append(args, "-global_quality", q)
		case "amf":
			args = append(args, "-rc", "cqp", "-qp_i", q, "-qp_p", strconv.Itoa(s.Quality+2))
		default:
			args = append(args, "-crf", q)
		}
	}

	// 奇数分辨率兜底（yuv420p 要求宽高为偶数）
	if fi.Width%2 != 0 || fi.Height%2 != 0 {
		args = append(args, "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2")
	}
	args = append(args, "-pix_fmt", "yuv420p")
	if withAudio {
		switch s.AudioMode {
		case "copy":
			args = append(args, "-c:a", "copy")
		case "pan":
			// 强制把前两个声道映射为立体声：部分老文件音频头声道数异常
			//（如被解析成 30 声道），常规降混无法完成，用 pan 绕过布局推断
			args = append(args, "-af", "pan=stereo|c0=c0|c1=c1", "-c:a", "aac", "-ac", "2",
				"-b:a", strconv.Itoa(s.AudioBitrate)+"k")
		default:
			args = append(args, "-c:a", "aac", "-ac", "2", "-b:a", strconv.Itoa(s.AudioBitrate)+"k")
		}
	} else if fi.HasAudio {
		args = append(args, "-an")
	}
	args = append(args, "-movflags", "+faststart", outPath)
	return args
}

func nvencPreset(p string) string {
	switch p {
	case "fast":
		return "p4"
	case "quality":
		return "p6"
	case "slow":
		return "p7"
	default:
		return "p5"
	}
}

func qsvPreset(p string) string {
	switch p {
	case "fast":
		return "veryfast"
	case "quality":
		return "slow"
	case "slow":
		return "veryslow"
	default:
		return "medium"
	}
}

func cpuPreset(p string) string {
	return qsvPreset(p)
}

func baseName(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// estimateBitrate 按分辨率估算合理码率，用于源码率元数据异常的兜底
func estimateBitrate(fi FileInfo) int64 {
	px := fi.Width * fi.Height
	switch {
	case px <= 640*480:
		return 1_500_000
	case px <= 1280*720:
		return 3_000_000
	case px <= 1920*1080:
		return 6_000_000
	default:
		return 10_000_000
	}
}

// mp4CompatibleAudio MP4 容器直接支持的音频编码（copy 模式可用，其余须重编码）
func mp4CompatibleAudio(codec string) bool {
	switch codec {
	case "aac", "mp3", "ac3", "eac3", "opus", "alac":
		return true
	}
	return false
}

// isCrashErr 判断 ffmpeg 是否异常崩溃（进程级错误，非普通转码失败）
func isCrashErr(msg string) bool {
	// Windows 常见崩溃退出码：访问违规/栈溢出/栈缓冲区溢出/DLL 失败
	for _, k := range []string{
		"3221225477", // 0xC0000005 ACCESS_VIOLATION
		"3221225725", // 0xC00000FD STACK_OVERFLOW
		"3221226505", // 0xC0000409 STACK_BUFFER_OVERRUN
		"3221225781", // 0xC0000135 DLL_NOT_FOUND
		"3221225794", // 0xC0000142 DLL_INIT_FAILED
		"退出码 139",   // Linux SIGSEGV
	} {
		if strings.Contains(msg, k) {
			return true
		}
	}
	return false
}

// isAudioDecodeErr 判断 ffmpeg 错误信息是否属于音频侧问题（可用于切换音频处理策略重试）
func isAudioDecodeErr(msg string) bool {
	// aist# 音频输入流、af# 音频滤镜、auto_aresample 重采样，均为音频侧标识，
	// 用它避免把视频解码错误误判为音频问题
	for _, k := range []string{"aist#", "af#", "auto_aresample", "Rematrix"} {
		if strings.Contains(msg, k) {
			return true
		}
	}
	for _, k := range []string{
		"dec:amr", "dec:aac", "dec:ac3", "dec:eac3", "dec:mp2", "dec:mp3",
		"dec:wma", "dec:cook", "dec:vorbis", "dec:opus", "dec:flac", "dec:dts",
	} {
		if strings.Contains(msg, k) {
			return true
		}
	}
	return false
}

func fmtSize(n int64) string {
	const u = 1024
	if n < u {
		return fmt.Sprintf("%d B", n)
	}
	b := float64(n)
	for _, s := range []string{"KB", "MB", "GB", "TB"} {
		b /= u
		if b < u {
			return fmt.Sprintf("%.1f %s", b, s)
		}
	}
	return fmt.Sprintf("%.1f PB", b)
}

// limitBuffer 只保留末尾 max 字节的 stderr 缓冲
type limitBuffer struct {
	data []byte
	max  int
}

func (b *limitBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if len(b.data) > b.max {
		b.data = b.data[len(b.data)-b.max:]
	}
	return len(p), nil
}

func (b *limitBuffer) String() string { return string(b.data) }
