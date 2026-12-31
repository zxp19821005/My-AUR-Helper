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
		pageHeader("设置", "修改后点击各分类底部的「保存」，日志与缓存设置保存后立即生效", nil)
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
		ui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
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
			if cat == "memory_cache" {
				p.renderMemoryCache()
			}
		})
		ui.Row().Style(sRow).Children(func() {
			ui.PrimaryButton("保存").OnClick(func() { p.saveCategory(cat) })
			ui.Button("重置").OnClick(func() { p.resetCategory(cat) })
		})
	})
}

// settingLabel 返回字段显示名（优先使用库内描述）。
func settingLabel(st model.Setting) string {
	if st.Description != nil && strings.TrimSpace(*st.Description) != "" {
		return *st.Description
	}
	return st.Key
}

func (p *settingsPage) renderTokenField(st model.Setting) {
	ui.Field(settingLabel(st), func() {
		ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
			ui.Text(func() string {
				status := "未配置"
				for _, it := range p.items.Get() {
					if it.Key == st.Key && strings.TrimSpace(it.Value) != "" {
						status = "已配置"
					}
				}
				return "状态: " + status + "（" + st.Key + "）"
			}).Style(sMuted)
			ui.Row().Style(sRow).Children(func() {
				ui.TextInput(p.draft(st.Key)).Password(true).Style(s.Of(s.Width(360)))
				ui.Button("清除令牌").OnClick(func() {
					if err := p.a.setSvc.SetSetting(st.Key, ""); err != nil {
						p.msg.Set("清除失败: " + err.Error())
						return
					}
					p.reload()
					p.msg.Set(st.Key + " 已清除")
				})
			})
		})
	}).Description(st.Key)
}

func (p *settingsPage) renderMemoryCache() {
	if p.a.cacheMgr == nil {
		ui.Text("内存缓存未启用（无管理器）").Style(sMuted)
		return
	}
	stats := p.a.mem.Stats()
	ui.Column().Style(sCard).Children(func() {
		ui.Text("内存缓存状态").Style(sSubTitle)
		ui.Text(fmt.Sprintf("启用: %v · 条目上限: %d · TTL: %d 秒 · 写盘周期: %d 秒",
			stats.Enabled, stats.MaxEntries, stats.TTLSecs, stats.WriteIntervalSecs)).Style(sMuted)
		ui.Text(fmt.Sprintf("缓存目录: %s · 当前条目: %d", stats.CacheDir, stats.TotalEntries)).Style(sMuted)
		ui.Row().Style(sRow).Children(func() {
			ui.Button("立即写盘").OnClick(func() {
				n, err := p.a.mem.Flush()
				if err != nil {
					p.msg.Set("写盘失败: " + err.Error())
					return
				}
				p.msg.Set(fmt.Sprintf("已写盘 %d 个域", n))
			})
			ui.Button("清空缓存").OnClick(func() {
				p.a.confirm("清空内存缓存", "确定清空全部内存缓存域？", func() {
					if err := p.a.mem.Clear(); err != nil {
						p.msg.Set("清空失败: " + err.Error())
						return
					}
					p.msg.Set("内存缓存已清空")
				})
			})
		})
	})
}

func (p *settingsPage) saveCategory(cat string) {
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

func (p *settingsPage) resetCategory(cat string) {
	for _, st := range p.categoryItems(cat) {
		if isTokenKey(st.Key) {
			p.draft(st.Key).Set("")
		} else {
			p.draft(st.Key).Set(p.saved[st.Key])
		}
	}
	p.msg.Set("已重置为上次保存的值")
}
