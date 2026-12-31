// view_proxy.go 实现代理设置页：代理列表与测试统计、抓取/下载/解析、批量测试与编辑启用。
package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

var proxyTypeLabels = []string{"download", "clone", "raw", "ssh"}

// proxyPage 持有代理设置页状态。
type proxyPage struct {
	a        *app
	items    *ui.Signal[[]model.ProxyInfo]
	query    *ui.Signal[string]
	typeF    *ui.Signal[string]
	page     *ui.Signal[int]
	chosen   *ui.Set[int64]
	pageSize *ui.Signal[int]
	errMsg   *ui.Signal[string]

	editOpen   *ui.Signal[bool]
	editID     *ui.Signal[int64]
	editName   *ui.Signal[string]
	editURL    *ui.Signal[string]
	editType   *ui.Signal[string]
	editActive *ui.Signal[bool]
}

func newProxyPage(a *app) *proxyPage {
	return &proxyPage{
		a: a, items: newSliceSignal[model.ProxyInfo](),
		query: ui.NewSignal(""), typeF: ui.NewSignal("全部"), page: ui.NewSignal(0),
		chosen: ui.NewSet[int64](), pageSize: ui.NewSignal(50), errMsg: ui.NewSignal(""),
		editOpen: ui.NewSignal(false), editID: ui.NewSignal(int64(0)),
		editName: ui.NewSignal(""), editURL: ui.NewSignal(""), editType: ui.NewSignal("download"),
		editActive: ui.NewSignal(false),
	}
}

func (p *proxyPage) reload() {
	p.pageSize.Set(p.a.pageSize("list_page_size_proxy", 50))
	items, err := p.a.proxy.GetProxies()
	if err != nil {
		p.errMsg.Set(err.Error())
		return
	}
	p.errMsg.Set("")
	p.items.Set(items)
	if p.page.Get() >= pageTotal(len(p.filtered()), p.pageSize.Get()) {
		p.page.Set(0)
	}
}

func (p *proxyPage) filtered() []model.ProxyInfo {
	all := p.items.Get()
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	tf := p.typeF.Get()
	out := make([]model.ProxyInfo, 0, len(all))
	for _, it := range all {
		if tf != "" && tf != "全部" && string(it.ProxyType) != tf {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.ProxyName), q) &&
			!strings.Contains(strings.ToLower(it.URL), q) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (p *proxyPage) pageItems() []model.ProxyInfo {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

func (p *proxyPage) selectedIDs() []int64 {
	if p.chosen.PeekLen() > 0 {
		return p.chosen.PeekKeys()
	}
	list := p.filtered()
	ids := make([]int64, 0, len(list))
	for _, it := range list {
		ids = append(ids, it.ProxyID)
	}
	return ids
}

func (p *proxyPage) render() {
	ui.Dynamic(func() {
		_ = p.items.Get()
		_ = p.chosen.Len()
		ui.Column().Style(sPage).Children(func() {
			pageHeader(ic.Proxy, "代理设置", "管理 GitHub 下载/克隆/原始内容/SSH 代理源与连通性测试", func() {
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
					n, err := p.a.proxy.ParseProxyFile()
					if err != nil {
						p.a.showText("解析失败", err.Error())
						return
					}
					ui.Current().Toast(fmt.Sprintf("解析完成，写入 %d 条代理", n))
					p.reload()
				})
				btn(p.a, ic.ClearTable, "清空").OnClick(func() {
					p.a.confirm("清空代理表", "确定删除全部代理及其测试记录？", func() {
						n, err := p.a.proxy.ClearProxyTables()
						if err != nil {
							p.errMsg.Set("清空失败: " + err.Error())
							return
						}
						p.chosen.Clear()
						ui.Current().Toast(fmt.Sprintf("已清空代理表（%d 条）", n))
						p.reload()
					})
				})
				btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
			})
			p.renderToolbar()
			p.renderTable()
			p.renderFooter()
			p.renderEditDialog()
		})
	})
}

func proxyColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pick", Title: "", Width: 40, Fixed: true},
		{ID: "name", Title: "名称", MinWidth: 140, Sortable: true},
		{ID: "type", Title: "类型", Width: 90, Sortable: true},
		{ID: "url", Title: "URL", MinWidth: 260, Sortable: true},
		{ID: "active", Title: "启用", Width: 70, Sortable: true},
		{ID: "ok", Title: "成功", Width: 60},
		{ID: "fail", Title: "失败", Width: 60},
		{ID: "latency", Title: "延迟(ms)", Width: 90},
		{ID: "status", Title: "最近状态", Width: 90},
	}
}

func (p *proxyPage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	ui.Table(items, func(it model.ProxyInfo) int64 { return it.ProxyID }, proxyColumns(), func(it model.ProxyInfo, col int) {
		switch col {
		case 0:
			ui.Text(func() string {
				if p.chosen.Has(it.ProxyID) {
					return "☑"
				}
				return "☐"
			})
		case 1:
			ui.Text(it.ProxyName)
		case 2:
			ui.Text(string(it.ProxyType))
		case 3:
			ui.Text(it.URL).Style(s.NoWrap(true))
		case 4:
			ui.Text(func() string {
				if it.IsActive {
					return "是"
				}
				return "否"
			})
		case 5:
			ui.Text(fmt.Sprintf("%d", it.SuccessCount))
		case 6:
			ui.Text(fmt.Sprintf("%d", it.FailCount))
		case 7:
			ui.Text(int64Str(it.AvgLatency))
		case 8:
			ui.Text(optStr(it.LastTestStatus))
		}
	}).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		OnActivate(func(it model.ProxyInfo) { p.openEdit(it.ProxyID) }).
		RowLabel(func(it model.ProxyInfo) string { return it.ProxyName }).
		Label("代理列表").Style(sTable)
}

func (p *proxyPage) renderFooter() {
	ui.Row().Style(sRowFill).Children(func() {
		btn(p.a, ic.PagePrev, "上一页").Disabled(func() bool { return p.page.Get() <= 0 }).OnClick(func() {
			p.page.Update(func(v int) int {
				if v > 0 {
					return v - 1
				}
				return v
			})
		})
		ui.Text(func() string {
			return fmt.Sprintf("第 %d / %d 页", p.page.Get()+1, pageTotal(len(p.filtered()), p.pageSize.Get()))
		})
		btn(p.a, ic.PageNext, "下一页").Disabled(func() bool {
			return p.page.Get()+1 >= pageTotal(len(p.filtered()), p.pageSize.Get())
		}).OnClick(func() { p.page.Update(func(v int) int { return v + 1 }) })
		ui.Text(fmt.Sprintf("本页 %d 行 / 每页 %d 行", len(p.pageItems()), p.pageSize.Get())).Style(sMuted)
	})
}
