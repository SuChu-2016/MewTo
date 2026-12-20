package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"sync"

	_ "modernc.org/sqlite"
)

// FileRecord 历史记录（files 表查询结果）
type FileRecord struct {
	ID         int64  `json:"id"`
	Path       string `json:"path"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	OutSize    int64  `json:"outSize"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	OutPath    string `json:"outPath"`
}

// LogRecord 运行日志（logs 表查询结果）
type LogRecord struct {
	ID    int64  `json:"id"`
	TS    string `json:"ts"`
	Level string `json:"level"`
	File  string `json:"file"`
	Msg   string `json:"msg"`
}

// DB SQLite 封装（所有方法对 nil 接收器安全，DB 打开失败时程序仍可运行）
type DB struct {
	mu   sync.Mutex
	d    *sql.DB
	path string
}

const dbSchema = `
CREATE TABLE IF NOT EXISTS settings (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS files (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path TEXT UNIQUE NOT NULL,
  name TEXT, size INTEGER DEFAULT 0, vcodec TEXT,
  width INTEGER DEFAULT 0, height INTEGER DEFAULT 0,
  fps REAL DEFAULT 0, duration REAL DEFAULT 0,
  has_audio INTEGER DEFAULT 0, acodec TEXT,
  status TEXT DEFAULT 'new', out_path TEXT DEFAULT '',
  out_size INTEGER DEFAULT 0, error TEXT DEFAULT '',
  started_at TEXT DEFAULT '', finished_at TEXT DEFAULT ''
);
CREATE TABLE IF NOT EXISTS logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts TEXT, level TEXT, file TEXT, msg TEXT
);
CREATE INDEX IF NOT EXISTS idx_files_status ON files(status);
`

// OpenDB 打开（或创建）数据库并初始化表结构
func OpenDB(path string) (*DB, error) {
	d, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(1)
	if _, err := d.Exec(dbSchema); err != nil {
		d.Close()
		return nil, err
	}
	return &DB{d: d, path: path}, nil
}

// ensureLocked 检查 DB 文件是否被外部删除，删除则自动重建（调用方需已持锁）
func (d *DB) ensureLocked() {
	if d.d != nil {
		if _, err := os.Stat(d.path); err == nil {
			return
		}
		// 文件被删：关闭旧句柄，重新建库
		_ = d.d.Close()
		d.d = nil
	}
	if nd, err := OpenDB(d.path); err == nil {
		d.d = nd.d
	}
}

func (d *DB) Close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_ = d.d.Close()
}

// ClearFiles 清空转换记录表
func (d *DB) ClearFiles() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	if d.d == nil {
		return
	}
	_, _ = d.d.Exec(`DELETE FROM files`)
	_, _ = d.d.Exec(`DELETE FROM sqlite_sequence WHERE name='files'`)
}

// ClearLogs 清空日志表
func (d *DB) ClearLogs() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	if d.d == nil {
		return
	}
	_, _ = d.d.Exec(`DELETE FROM logs`)
	_, _ = d.d.Exec(`DELETE FROM sqlite_sequence WHERE name='logs'`)
}

// SaveSettings 序列化保存设置
func (d *DB) SaveSettings(s Settings) {
	if d == nil {
		return
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, _ = d.d.Exec(`INSERT INTO settings(k, v) VALUES('settings', ?)
		ON CONFLICT(k) DO UPDATE SET v=excluded.v`, string(b))
}

// SaveDirs 即时保存扫描目录与输出目录（合并进已保存的设置，选目录时调用，不等转换）
func (d *DB) SaveDirs(scanDir, outDir string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	if d.d == nil {
		return
	}
	var s Settings
	var v string
	if err := d.d.QueryRow(`SELECT v FROM settings WHERE k='settings'`).Scan(&v); err == nil {
		_ = json.Unmarshal([]byte(v), &s)
	}
	if scanDir != "" {
		s.LastSourceDir = scanDir
	}
	if outDir != "" {
		s.OutputDir = outDir
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	_, _ = d.d.Exec(`INSERT INTO settings(k, v) VALUES('settings', ?)
		ON CONFLICT(k) DO UPDATE SET v=excluded.v`, string(b))
}

// LoadSettings 读取设置
func (d *DB) LoadSettings() (Settings, bool) {
	var s Settings
	if d == nil {
		return s, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	var v string
	if err := d.d.QueryRow(`SELECT v FROM settings WHERE k='settings'`).Scan(&v); err != nil {
		return s, false
	}
	if json.Unmarshal([]byte(v), &s) != nil {
		return s, false
	}
	return s, true
}

// UpsertFile 扫描到文件时写入/更新基础信息（不动转换结果字段）
func (d *DB) UpsertFile(fi FileInfo) {
	if d == nil {
		return
	}
	var hasAudio int
	if fi.HasAudio {
		hasAudio = 1
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	_, _ = d.d.Exec(`INSERT INTO files(path,name,size,vcodec,width,height,fps,duration,has_audio,acodec)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(path) DO UPDATE SET
		name=excluded.name, size=excluded.size, vcodec=excluded.vcodec,
		width=excluded.width, height=excluded.height, fps=excluded.fps,
		duration=excluded.duration, has_audio=excluded.has_audio, acodec=excluded.acodec`,
		fi.Path, fi.Name, fi.Size, fi.VCodec, fi.Width, fi.Height, fi.FPS, fi.Duration, hasAudio, fi.ACodec)
}

// UpdateFileResult 转换结束时更新结果
func (d *DB) UpdateFileResult(path, status, outPath string, outSize int64, errMsg, startedAt, finishedAt string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	_, _ = d.d.Exec(`UPDATE files SET status=?, out_path=?, out_size=?, error=?, started_at=?, finished_at=?
		WHERE path=?`, status, outPath, outSize, errMsg, startedAt, finishedAt, path)
}

// InsertLog 写入一条日志
func (d *DB) InsertLog(ts, level, file, msg string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	_, _ = d.d.Exec(`INSERT INTO logs(ts, level, file, msg) VALUES(?,?,?,?)`, ts, level, file, msg)
}

// GetHistory 查询转换历史（最新在前）
func (d *DB) GetHistory(limit int) []FileRecord {
	if d == nil {
		return nil
	}
	if limit <= 0 || limit > 1000 {
		limit = 300
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	rows, err := d.d.Query(`SELECT id,path,name,size,out_size,status,error,started_at,finished_at,out_path
		FROM files WHERE status IN ('done','failed','cancelled') ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []FileRecord
	for rows.Next() {
		var r FileRecord
		if rows.Scan(&r.ID, &r.Path, &r.Name, &r.Size, &r.OutSize, &r.Status, &r.Error, &r.StartedAt, &r.FinishedAt, &r.OutPath) == nil {
			out = append(out, r)
		}
	}
	return out
}

// GetLogs 查询日志（按时间正序返回最近 limit 条）
func (d *DB) GetLogs(limit int) []LogRecord {
	if d == nil {
		return nil
	}
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureLocked()
	rows, err := d.d.Query(`SELECT id, ts, level, file, msg FROM logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []LogRecord
	for rows.Next() {
		var r LogRecord
		if rows.Scan(&r.ID, &r.TS, &r.Level, &r.File, &r.Msg) == nil {
			out = append(out, r)
		}
	}
	// 倒序取出，再翻转为时间正序
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}
