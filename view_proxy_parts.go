// view_proxy_parts.go 实现代理管理页工具栏与编辑对话框。
package main

import (
	"context"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func (p *proxyPage) renderToolbar() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Show(func() bool { return p.errMsg.Get() != "" }, func() {
			ui.Text("错误: " + p.errMsg.Get()).Style(sDanger)
		})
		ui.Row().Style(sRowFill).Children(func() {
			btn(p.a, ic.Download, "抓取代理源").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				c := ui.Current()
				p.a.startTask(c, "抓取代理源…", func(ctx context.Context, report func(string, float64)) string {
					report("正在抓取代理源…", 0.3)
					n, err := p.a.proxy.FetchProxySources(ctx)
					if err != nil {
						return "抓取失败: " + err.Error()
					}
					return fmt.Sprintf("抓取完成，写入 %d 条代理", n)
				})
			})
			btn(p.a, ic.Download, "下载并解析").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				c := ui.Current()
				p.a.startTask(c, "下载并解析代理规则…", func(ctx context.Context, report func(string, float64)) string {
					report("正在下载代理规则文件…", 0.4)
					n, err := p.a.proxy.DownloadProxyFile(ctx)
					if err != nil {
						return "下载解析失败: " + err.Error()
					}
					return fmt.Sprintf("解析完成，写入 %d 条代理", n)
				})
			})
			btn(p.a, ic.ParseProxy, "解析本地规则").OnClick(func() {
				if _, err := p.a.proxy.ParseProxyFile(); err != nil {
					p.a.showText("解析失败", err.Error())
					return
				}
				p.reload()
			})
			btn(p.a, ic.ClearTable, "清空").OnClick(func() {
				p.a.confirm("清空代理表", "确定删除全部代理及其测试记录？", func() {
					if _, err := p.a.proxy.ClearProxyTables(); err != nil {
						p.errMsg.Set("清空失败: " + err.Error())
						return
					}
					p.chosen.Clear()
					p.reload()
				})
			})
			primaryBtn(p.a, ic.TestSingle, func() string {
				if n := p.chosen.Len(); n > 0 {
					return fmt.Sprintf("测试所选 (%d)", n)
				}
				return "测试全部筛选结果"
			}).Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				ids := p.selectedIDs()
				if len(ids) == 0 {
					return
				}
				c := ui.Current()
				total := len(ids)
				p.a.startTask(c, fmt.Sprintf("测试 %d 个代理…", total), func(ctx context.Context, report func(string, float64)) string {
					results, err := p.a.proxy.TestProxiesBatch(ctx, ids)
					if err != nil {
						return "测试失败: " + err.Error()
					}
					ok := 0
					for _, r := range results {
						if r.Success {
							ok++
						}
					}
					return fmt.Sprintf("代理测试完成：成功 %d / 共 %d", ok, len(results))
				})
			})
			btn(p.a, ic.Edit, "编辑所选").Disabled(func() bool { return p.chosen.Len() != 1 }).OnClick(func() {
				ids := p.chosen.PeekKeys()
				if len(ids) == 1 {
					p.openEdit(ids[0])
				}
			})
			ui.Select(p.typeF, append([]string{"全部"}, proxyTypeLabels...)).Label("代理类型").
				Style(s.Of(s.Width(120), s.MinWidth(120)))
			ui.Spacer()
			ui.SearchField(p.query).Placeholder("搜索代理名称 / URL").Label("搜索代理").
				Style(s.Of(s.Width(190), s.MinWidth(190))).OnChange(func() { p.page.Set(0) })
			ui.Text(fmt.Sprintf("共 %d 条 · 已选 %d 条", len(p.filtered()), p.chosen.Len())).Style(sMuted)
			btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		})
	})
}

func (p *proxyPage) openEdit(id int64) {
	for _, it := range p.items.Peek() {
		if it.ProxyID == id {
			p.editID.Set(id)
			p.editName.Set(it.ProxyName)
			p.editURL.Set(it.URL)
			p.editType.Set(string(it.ProxyType))
			p.editActive.Set(it.IsActive)
			p.editOpen.Set(true)
			return
		}
	}
}

func (p *proxyPage) renderEditDialog() {
	ui.Dialog(p.editOpen, func(panel ui.Element) {
		panel.Label("编辑代理")
		ui.Text("编辑代理").Style(sTitle)
		ui.Form(func() {
			ui.Field("名称", func() { ui.TextInput(p.editName) })
			ui.Field("URL", func() { ui.TextInput(p.editURL) })
			ui.Field("类型", func() { ui.Select(p.editType, proxyTypeLabels) })
			ui.Field("启用", func() { ui.Switch(p.editActive, "") })
		})
		ui.Row().Style(sRowEnd).Children(func() {
			btn(p.a, ic.TestSingle, "测试").OnClick(func() {
				id := p.editID.Peek()
				c := ui.Current()
				p.a.startTask(c, "测试单个代理…", func(ctx context.Context, report func(string, float64)) string {
					r, err := p.a.proxy.TestProxySingle(ctx, id)
					if err != nil {
						return "测试失败: " + err.Error()
					}
					if r.Success {
						return fmt.Sprintf("代理可用，延迟 %s ms", int64Str(r.Latency))
					}
					return "代理不可用: " + optStr(r.Error)
				})
			})
			btn(p.a, ic.Delete, "删除").OnClick(func() {
				id := p.editID.Peek()
				p.editOpen.Set(false)
				p.a.confirm("删除代理", "确定删除该代理及其测试记录？", func() {
					if err := p.a.proxy.DeleteProxy(id); err != nil {
						return
					}
					p.chosen.Delete(id)
					p.reload()
				})
			})
			primaryBtn(p.a, ic.Save, "保存").OnClick(func() {
				id := p.editID.Peek()
				if err := p.a.proxy.UpdateProxy(id, p.editName.Peek(), p.editURL.Peek(), p.editType.Peek()); err != nil {
					return
				}
				if err := p.a.proxy.SetProxyActive(id, p.editActive.Peek()); err != nil {
					return
				}
				p.editOpen.Set(false)
				p.reload()
			})
			btn(p.a, ic.Clear, "关闭").OnClick(func() { p.editOpen.Set(false) })
		})
	})
}

// renderRowActions 渲染代理列表行内操作按钮组（详情/编辑/测试/删除）。
func (p *proxyPage) renderRowActions(it model.ProxyInfo) {
	ui.Row().Style(sRowActions).Children(func() {
		rowActionBtn(ic.Info, "详情", nil, func() {
			active := "否"
			if it.IsActive {
				active = "是"
			}
			text := fmt.Sprintf("名称: %s\n类型: %s\nURL: %s\n启用: %s\n成功次数: %d\n失败次数: %d\n平均延迟: %s\n最近状态: %s",
				it.ProxyName, it.ProxyType, it.URL, active, it.SuccessCount, it.FailCount,
				proxyLatencyText(it), optStr(it.LastTestStatus))
			p.a.showText("代理详情: "+it.ProxyName, text)
		})
		rowActionBtn(ic.Edit, "编辑", nil, func() {
			p.openEdit(it.ProxyID)
		})
		rowActionBtn(ic.TestSingle, "测试", func() bool { return p.a.running.Get() }, func() {
			id, name := it.ProxyID, it.ProxyName
			c := ui.Current()
			p.a.startTask(c, "测试代理 "+name+"…", func(ctx context.Context, report func(string, float64)) string {
				r, err := p.a.proxy.TestProxySingle(ctx, id)
				if err != nil {
					return "测试失败: " + err.Error()
				}
				if r.Success {
					return fmt.Sprintf("代理可用，延迟 %s ms", int64Str(r.Latency))
				}
				return "代理不可用: " + optStr(r.Error)
			})
		})
		rowActionBtn(ic.Delete, "删除", nil, func() {
			id, name := it.ProxyID, it.ProxyName
			p.a.confirm("删除代理", fmt.Sprintf("确定删除代理 %s 及其测试记录？", name), func() {
				if err := p.a.proxy.DeleteProxy(id); err != nil {
					return
				}
				p.chosen.Delete(id)
				p.reload()
			})
		})
	})
}
