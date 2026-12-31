// view_settings.go 实现设置页：分类标签页、本地草稿 + 保存/重置、令牌脱敏与内存缓存管理。
package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

var settingCategories = []struct{ key, label string }{
	{"general", "常规"},
	{"display", "显示设置"},
	{"theme", "主题"},
	{"list", "列表分页"},
	{"aur", "AUR"},
	{"checker", "检查器"},
	{"backup", "备份"},
	{"cache", "缓存目录"},
	{"memory_cache", "内存缓存"},
	{"log", "日志"},
}

// settingsPage 持有设置页状态；草稿信号跨标签切换保留。
type settingsPage struct {
	a      *app
	items  *ui.Signal[[]model.Setting]
	drafts map[string]*ui.Signal[string]
	saved  map[string]string
	dirty  *ui.Signal[int]
	tab    *ui.Signal[int]
	msg    *ui.Signal[string]
}

func newSettingsPage(a *app) *settingsPage {
	return &settingsPage{
		a: a, items: newSliceSignal[model.Setting](),
		drafts: map[string]*ui.Signal[string]{}, saved: map[string]string{},
		dirty: ui.NewSignal(0), tab: ui.NewSignal(0), msg: ui.NewSignal(""),
	}
}

func isTokenKey(key string) bool {
	return key == "github_token" || key == "gitee_token" || key == "gitlab_token"
}

// reload 从设置服务读取全部设置并同步草稿信号。
func (p *settingsPage) reload() {
	items, err := p.a.setSvc.GetSettings()
	if err != nil {
		p.msg.Set("加载设置失败: " + err.Error())
		return
	}
	saved := make(map[string]string, len(items))
	for _, it := range items {
		saved[it.Key] = it.Value
		draft, ok := p.drafts[it.Key]
		if !ok {
			draft = ui.NewSignal("")
			p.drafts[it.Key] = draft
		}
		if isTokenKey(it.Key) {
			draft.Set("")
		} else {
			draft.Set(it.Value)
		}
	}
	// 显示设置项可能尚未写入数据库，以当前按钮显示模式作为初始值。
	if _, ok := saved[buttonModeSettingKey]; !ok {
		saved[buttonModeSettingKey] = p.a.btnMode.Peek()
	}
	if _, ok := p.drafts[buttonModeSettingKey]; !ok {
		p.drafts[buttonModeSettingKey] = ui.NewSignal("")
	}
	p.drafts[buttonModeSettingKey].Set(saved[buttonModeSettingKey])
	// 主题设置同理：未写入时以当前主题为初始值。
	if _, ok := saved[themeSettingKey]; !ok {
		saved[themeSettingKey] = p.a.theme.Peek()
	}
	if _, ok := p.drafts[themeSettingKey]; !ok {
		p.drafts[themeSettingKey] = ui.NewSignal("")
	}
	p.drafts[themeSettingKey].Set(saved[themeSettingKey])
	p.saved = saved
	p.items.Set(items)
}

func (p *settingsPage) draft(key string) *ui.Signal[string] {
	if sig, ok := p.drafts[key]; ok {
		return sig
	}
	sig := ui.NewSignal("")
	p.drafts[key] = sig
	return sig
}

func (p *settingsPage) render() {
	ui.Column().Style(sPage).Children(func() {
		ui.Show(func() bool { return p.msg.Get() != "" }, func() {
			ui.Text(p.msg).Style(sMuted)
		})
		labels := make([]string, len(settingCategories))
		for i, c := range settingCategories {
			labels[i] = c.label
		}
		ui.Tabs(p.tab, labels...)
		panels := make([]func(), len(settingCategories))
		for i, c := range settingCategories {
			cat := c.key
			panels[i] = func() { p.renderCategory(cat) }
		}
		ui.TabPanels(p.tab, panels...)
	})
}

func (p *settingsPage) categoryItems(cat string) []model.Setting {
	all := p.items.Get()
	out := make([]model.Setting, 0, len(all))
	for _, it := range all {
		if it.Category == cat {
			out = append(out, it)
		}
	}
	return out
}

func (p *settingsPage) renderCategory(cat string) {
	ui.Column().Style(s.Of(s.Grow(1), s.Height(0), s.Gap(10))).Children(func() {
		ui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Scrollbars(false).Children(func() {
			switch cat {
			case "display":
				p.renderDisplaySettings()
			case "theme":
				p.renderThemeSettings()
			case "list":
				p.renderListSettings()
			default:
				ui.Form(func() {
					for _, st := range p.categoryItems(cat) {
						setting := st
						if isTokenKey(setting.Key) {
							p.renderTokenField(setting)
							continue
						}
						ui.Field(settingLabel(setting), func() {
							ui.TextInput(p.draft(setting.Key)).Style(s.Of(s.Width(420)))
						}).Description(setting.Key)
					}
				})
			}
			if cat == "memory_cache" {
				p.renderMemoryCache()
			}
		})
		ui.Row().Style(sRow).Children(func() {
			primaryBtn(p.a, ic.Save, "保存").OnClick(func() { p.saveCategory(cat) })
			btn(p.a, ic.Reset, "重置").OnClick(func() { p.resetCategory(cat) })
		})
	})
}

func (p *settingsPage) saveCategory(cat string) {
	if cat == "display" {
		p.saveDisplaySettings()
		return
	}
	if cat == "theme" {
		p.saveThemeSettings()
		return
	}
	items := p.categoryItems(cat)
	changed := 0
	for _, st := range items {
		key := st.Key
		val := p.draft(key).Peek()
		if isTokenKey(key) {
			if val == "" {
				continue // 留空表示保持不变
			}
		}
		if cat == "list" {
			val = normalizePageSizeSetting(val)
		}
		if val == p.saved[key] {
			continue
		}
		if err := p.a.setSvc.SetSetting(key, val); err != nil {
			p.msg.Set(fmt.Sprintf("保存 %s 失败: %v", key, err))
			return
		}
		changed++
	}
	if cat == "log" {
		p.applyLogSettings(items)
	}
	if cat == "memory_cache" {
		p.msg.Set("内存缓存配置已保存，重启后按新参数生效")
	} else {
		p.msg.Set(fmt.Sprintf("已保存 %d 项设置", changed))
	}
	p.reload()
	// reload 会重置输入框草稿；令牌字段回到空
	if cat == "log" {
		p.msg.Set(fmt.Sprintf("已保存 %d 项设置，日志设置已生效", changed))
	}
}

func (p *settingsPage) applyLogSettings(items []model.Setting) {
	var maxSize int64
	var maxFiles int
	parseInt := func(s string) int {
		n := 0
		fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
		return n
	}
	for _, st := range items {
		switch st.Key {
		case "log_max_size":
			maxSize = int64(parseInt(p.draft(st.Key).Peek()))
		case "log_max_files":
			maxFiles = parseInt(p.draft(st.Key).Peek())
		}
	}
	if maxSize > 0 && maxFiles > 0 {
		p.a.logs.ApplyLogSettings(maxSize, maxFiles)
	}
}

func (p *settingsPage) saveDisplaySettings() {
	val := normalizeButtonMode(p.draft(buttonModeSettingKey).Peek())
	err := p.a.setSvc.SetSettingWithMeta(buttonModeSettingKey, val,
		"按钮显示方式（icon=仅图标 / text=仅文字 / both=图标和文字）", "display")
	if err != nil {
		p.msg.Set("保存按钮显示方式失败: " + err.Error())
		return
	}
	p.a.btnMode.Set(val)
	p.reload()
	p.msg.Set("按钮显示方式已保存：" + buttonModeName(val))
}

func (p *settingsPage) resetCategory(cat string) {
	if cat == "display" {
		p.draft(buttonModeSettingKey).Set(p.saved[buttonModeSettingKey])
		p.msg.Set("已重置为上次保存的值")
		return
	}
	if cat == "theme" {
		val := p.saved[themeSettingKey]
		p.draft(themeSettingKey).Set(val)
		p.a.theme.Set(val)
		applyTheme(ui.Current(), val)
		p.msg.Set("已重置为上次保存的主题：" + themeOptionName(val))
		return
	}
	for _, st := range p.categoryItems(cat) {
		if isTokenKey(st.Key) {
			p.draft(st.Key).Set("")
		} else {
			p.draft(st.Key).Set(p.saved[st.Key])
		}
	}
	p.msg.Set("已重置为上次保存的值")
}
