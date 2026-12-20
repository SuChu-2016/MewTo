//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

// 将文件移入系统回收站（经 Shell SHFileOperationW 实现）。
// 结构体字段顺序、类型与常量数值均已逐项对照 MSDN 文档与 Windows SDK shellapi.h 核对：
//   FO_DELETE=3, FOF_SILENT=0x0004, FOF_NOCONFIRMATION=0x0010,
//   FOF_ALLOWUNDO=0x0040, FOF_NOERRORUI=0x0400
// 注意：本结构按 amd64 自然对齐布局使用（32 位下该结构为 pack(1)，勿改用 386 构建）。
var (
	modshell32          = syscall.NewLazyDLL("shell32.dll")
	procSHFileOperation = modshell32.NewProc("SHFileOperationW")
)

type shFileOpStructW struct {
	hwnd                  uintptr   // HWND
	wFunc                 uint32    // UINT
	pFrom                 *uint16   // PCZZWSTR（双 NULL 结尾）
	pTo                   *uint16   // PCZZWSTR（不用时必须为 NULL）
	fFlags                uint16    // FILEOP_FLAGS（WORD）
	fAnyOperationsAborted int32     // BOOL
	hNameMappings         uintptr   // LPVOID
	lpszProgressTitle     *uint16   // PCWSTR
}

func deleteToTrash(path string) error {
	const (
		foDelete          = 3    // FO_DELETE
		fofSilent         = 0x04 // 不显示进度对话框
		fofNoConfirmation = 0x10 // 不弹确认框
		fofAllowUndo      = 0x40 // 移入回收站而非永久删除
		fofNoErrorUI      = 0x400 // 错误由程序处理，不弹系统错误框
	)
	if !filepath.IsAbs(path) {
		return fmt.Errorf("回收站操作需要绝对路径: %s", path)
	}
	// pFrom 要求双 NULL 结尾：路径末尾补一个 \0，UTF16PtrFromString 追加终止 \0
	pFrom, err := syscall.UTF16PtrFromString(path + "\x00")
	if err != nil {
		return err
	}
	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  pFrom,
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	r1, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if r1 != 0 {
		return fmt.Errorf("移入回收站失败（错误码 0x%x）", r1)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("回收站操作被系统中止")
	}
	return nil
}
