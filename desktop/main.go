package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend
var assets embed.FS

func main() {
	// 首次运行检测 WebView2 运行时，缺失则从 Module\Plugins\WebView2 自动安装
	ensureWebView2()

	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "MewTo喵呜转视频转换工具 v0.7.7-beta.1 有问题请联系喵呜 mewtos@126.com",
		Width:            1360,
		Height:           900,
		MinWidth:         1200,
		MinHeight:        800,
		BackgroundColour: &options.RGBA{R: 11, G: 15, B: 26, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind:       []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Dark,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
