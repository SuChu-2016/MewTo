package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// LangInfo 语言列表项（Name 为语言自称，界面上原样显示）
type LangInfo struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// langList 官方支持的语言名单（顺序即界面下拉顺序），英语为程序默认语言。
// 扩展新语言：在 Module/Lang 放入 <code>.json 并在此登记即可。
var langList = []LangInfo{
	{"en", "English"},
	{"zh-CN", "简体中文"},
	{"zh-TW", "繁體中文"},
	{"ja", "日本語"},
	{"ko", "한국어"},
	{"es", "Español"},
	{"pt-BR", "Português (Brasil)"},
	{"fr", "Français"},
	{"de", "Deutsch"},
	{"ru", "Русский"},
	{"it", "Italiano"},
}

// langDir 语言包目录：优先 Module/Lang（与数据库同规则），无 Module 时用 exe 同目录/Lang
func langDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	base := filepath.Dir(exe)
	m := filepath.Join(base, "Module")
	if st, err := os.Stat(m); err == nil && st.IsDir() {
		return filepath.Join(m, "Lang")
	}
	return filepath.Join(base, "Lang")
}

// loadLangFile 读取一个语言 JSON；文件不存在返回空表（调用方以 en 兜底）
func loadLangFile(code string) map[string]string {
	m := map[string]string{}
	if code == "" {
		return m
	}
	data, err := os.ReadFile(filepath.Join(langDir(), code+".json"))
	if err != nil {
		return m
	}
	_ = json.Unmarshal(data, &m)
	return m
}

// GetLangs 返回支持的语言名单（前端填充语言下拉框）
func (a *App) GetLangs() []LangInfo { return langList }

// GetLangData 返回指定语言的完整文案字典（开发/调试用，正常切换走 SetLang）
func (a *App) GetLangData(code string) map[string]string {
	return loadLangFile(code)
}

// SetLang 切换界面语言：保存设置、重载字典并返回新字典（前端据此热替换文案）
func (a *App) SetLang(code string) map[string]string {
	valid := false
	for _, l := range langList {
		if l.Code == code {
			valid = true
			break
		}
	}
	if valid {
		a.mu.Lock()
		a.settings.Lang = code
		a.mu.Unlock()
		if a.db != nil {
			a.db.SaveSettings(a.settings)
		}
		a.loadLang()
		a.applyTitle()
	}
	return a.currentLangDict()
}

// applyTitle 用当前语言设置窗口标题（启动与切换语言后调用，文案 key: app.title）
func (a *App) applyTitle() {
	if a.ctx != nil {
		wruntime.WindowSetTitle(a.ctx, a.L("app.title"))
	}
}

func (a *App) currentLangDict() map[string]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	d := make(map[string]string, len(a.langDict))
	for k, v := range a.langDict {
		d[k] = v
	}
	return d
}

// loadLang 按当前设置加载语言字典，en 永远合并兜底（缺词时显示英文而不是裸 key）
func (a *App) loadLang() {
	a.mu.Lock()
	defer a.mu.Unlock()
	dict := loadLangFile("en")
	for k, v := range loadLangFile(a.settings.Lang) {
		dict[k] = v
	}
	a.langDict = dict
}

// L 取当前语言的文案；缺词回退 key 本身
func (a *App) L(key string) string {
	a.mu.Lock()
	v := a.langDict[key]
	a.mu.Unlock()
	if v != "" {
		return v
	}
	return key
}

// Lf 取文案并格式化参数（翻译中用 %d / %[1]d 占位，语序可随语言调整）
func (a *App) Lf(key string, args ...interface{}) string {
	return fmt.Sprintf(a.L(key), args...)
}
