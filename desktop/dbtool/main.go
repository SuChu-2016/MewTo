package main

// 一次性工具：查询转换失败记录和错误日志
import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func main() {
	exe, _ := os.Executable()
	dbPath := filepath.Join(filepath.Dir(exe), "mewto.db")
	if len(os.Args) > 1 {
		dbPath = os.Args[1]
	}
	d, err := sql.Open("sqlite", dbPath)
	if err != nil {
		fmt.Println("open err:", err)
		return
	}
	defer d.Close()

	fmt.Println("=== 失败记录 ===")
	rows, err := d.Query(`SELECT name, size, status, error, finished_at FROM files WHERE status='failed' ORDER BY id DESC LIMIT 20`)
	if err != nil {
		fmt.Println("query err:", err)
		return
	}
	for rows.Next() {
		var name, status, errMsg, fin string
		var size int64
		_ = rows.Scan(&name, &size, &status, &errMsg, &fin)
		fmt.Printf("[%s] %s (%d B)\n  error: %s\n", fin, name, size, errMsg)
	}
	rows.Close()

	fmt.Println("\n=== 错误/警告日志（最近30条）===")
	rows, err = d.Query(`SELECT ts, level, file, msg FROM logs WHERE level IN ('error','warn') ORDER BY id DESC LIMIT 30`)
	if err != nil {
		fmt.Println("query err:", err)
		return
	}
	for rows.Next() {
		var ts, level, file, msg string
		_ = rows.Scan(&ts, &level, &file, &msg)
		fmt.Printf("[%s][%s] %s %s\n", ts, level, file, msg)
	}
	rows.Close()
}
