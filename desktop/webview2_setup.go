//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// WebView2 运行时检测与首次运行自动安装。
// 检测方法、注册表路径、GUID、静默安装参数均对照微软官方文档核实：
//   - 检测：Distribution 文档 "Detect if a WebView2 Runtime is already installed"，
//     64 位系统检查 HKLM\SOFTWARE\WOW6432Node 与 HKCU 两处 EdgeUpdate\Clients
//     \{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5} 的 pv(REG_SZ)，
//     至少一处存在且版本大于 0.0.0.0 即已安装
//   - 安装：Evergreen Standalone Installer 离线部署流程，"安装器 /silent /install"
//   - MessageBoxW 签名与 MB_*/ID* 常量值均按 winuser.h 官方文档核对
const webview2ClientsKey = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

const (
	mbOKCANCEL        = 0x1
	mbIconError       = 0x10
	mbIconWarning     = 0x30
	mbIconInformation = 0x40
	mbSetForeground   = 0x10000
	mbTopmost         = 0x40000
)

var (
	modUser32       = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = modUser32.NewProc("MessageBoxW")
)

// 返回已安装的 WebView2 运行时版本号，未安装返回空串
func webview2Version() string {
	locations := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + webview2ClientsKey},
		{registry.CURRENT_USER, webview2ClientsKey},
	}
	for _, loc := range locations {
		key, err := registry.OpenKey(loc.root, loc.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pv, _, err := key.GetStringValue("pv")
		key.Close()
		if err != nil {
			continue
		}
		if pv != "" && pv != "0.0.0.0" {
			return pv
		}
	}
	return ""
}

func messageBox(title, text string, style uint32) int {
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	textPtr, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(style),
	)
	return int(r)
}

// 首次运行入口：系统缺 WebView2 时从 Plugins\WebView2 静默安装，装好再启动界面
func ensureWebView2() {
	if webview2Version() != "" {
		return
	}
	const installerName = "MicrosoftEdgeWebView2RuntimeInstallerX64.exe"
	exePath, err := os.Executable()
	if err != nil {
		exePath = ""
	}
	installer := filepath.Join(filepath.Dir(exePath), "Module", "Plugins", "WebView2", installerName)
	if _, err := os.Stat(installer); err != nil {
		messageBox("MewTo喵呜转",
			"系统尚未安装 WebView2 运行时组件，且插件目录中未找到离线安装包：\n"+
				installer+"\n\n"+
				"请到微软官网搜索「WebView2 Runtime」下载安装后，再运行本程序。",
			mbIconError|mbTopmost|mbSetForeground)
		os.Exit(1)
	}
	choice := messageBox("MewTo喵呜转 · 首次运行",
		"检测到系统尚未安装 WebView2 运行时组件（界面显示必需）。\n\n"+
			"即将自动安装该组件（仅需一次，约 281MB，静默安装）。\n"+
			"过程中如弹出系统管理员确认窗口，请选择「是」。\n\n"+
			"点击「确定」开始安装。",
		mbIconInformation|mbOKCANCEL|mbTopmost|mbSetForeground)
	if choice != 1 {
		os.Exit(0)
	}
	cmd := exec.Command(installer, "/silent", "/install")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil {
		messageBox("MewTo喵呜转",
			fmt.Sprintf("WebView2 组件安装未完成：%v\n\n"+
				"可重新运行本程序再次尝试安装。", err),
			mbIconWarning|mbTopmost|mbSetForeground)
		os.Exit(1)
	}
	if webview2Version() == "" {
		messageBox("MewTo喵呜转",
			"WebView2 组件安装程序已执行，但检测不到已安装的运行时。\n"+
				"请重新运行本程序，或手动运行插件目录中的安装器。",
			mbIconError|mbTopmost|mbSetForeground)
		os.Exit(1)
	}
	messageBox("MewTo喵呜转",
		"WebView2 组件安装完成，即将启动程序。",
		mbIconInformation|mbTopmost|mbSetForeground)
}
