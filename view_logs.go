// view_logs.go 实现日志查看页：最近日志列表、级别筛选、关键字搜索、分页与清空当天日志。
package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
)

// logsPage 持有日志查看页状态。
type logsPage struct {
	a        *app
	entries  *ui.Signal[[]logging.FileLogEntry]
	levelF   *ui.Signal[string]
	query    *ui.Signal[string]
	page     *ui.Signal[int]
	pageSize *ui.Signal[int]
	tableH   *ui.Signal[float64]
	info     *ui.Signal[string]
	errMsg   *ui.Signal[string]
}

func newLogsPage(a *app) *logsPage {
	return &logsPage{
		a: a, entries: newSliceSignal[logging.FileLogEntry](),
		levelF: ui.NewSignal("全部"), query: ui.NewSignal(""), page: ui.NewSignal(0),
		tableH: ui.NewSignal(0.0), pageSize: ui.NewSignal(12), info: ui.NewSignal(""), errMsg: ui.NewSignal(""),
	}
}

func (p *logsPage) reload() {
	p.pageSize.Set(p.a.listPageSize("list_page_size_log", 12, p.tableH.Peek(), 30))
	entries, err := p.a.logs.GetLogs(2000)
	if err != nil {
		p.errMsg.Set("读取日志失败: " + err.Error())
		return
	}
	p.errMsg.Set("")
	p.entries.Set(entries)
	dir, prefix := p.a.logs.LogConfig()
	p.info.Set(fmt.Sprintf("日志目录: %s · 前缀: %s · 共 %d 条", dir, prefix, len(entries)))
	if p.page.Get() >= pageTotal(len(p.filtered()), p.pageSize.Get()) {
		p.page.Set(0)
	}
}

func (p *logsPage) levelOptions() []string {
	seen := map[string]bool{"全部": true, "": true}
	out := []string{"全部"}
	for _, e := range p.entries.Get() {
		if !seen[e.Level] {
			seen[e.Level] = true
			out = append(out, e.Level)
		}
	}
	return out
}

func (p *logsPage) filtered() []logging.FileLogEntry {
	all := p.entries.Get()
	lf := p.levelF.Get()
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	out := make([]logging.FileLogEntry, 0, len(all))
	for _, e := range all {
		if lf != "全部" && e.Level != lf {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Message), q) &&
			!strings.Contains(strings.ToLower(e.Module), q) &&
			!strings.Contains(strings.ToLower(e.Level), q) &&
			!strings.Contains(strings.ToLower(e.Timestamp), q) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// logRow 为表格提供稳定的行键（同时间同消息的日志可能重复）。
type logRow struct {
	key   int
	entry logging.FileLogEntry
}

func (p *logsPage) pageItems() []logging.FileLogEntry {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

func (p *logsPage) pageRows() []logRow {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	out := make([]logRow, 0, end-start)
	for i := start; i < end; i++ {
		out = append(out, logRow{key: i, entry: list[i]})
	}
	return out
}

func (p *logsPage) render() {
	ui.Dynamic(func() {
		_ = p.entries.Get()
		ui.Column().Style(sPage).Children(func() {
			p.renderToolbar()
			ui.Show(func() bool { return p.errMsg.Get() != "" }, func() {
				ui.Text(p.errMsg).Style(sDanger)
			})
			p.renderTable()
			p.renderFooter()
		})
	})
}

func (p *logsPage) renderToolbar() {
	ui.Row().Style(sRowFill).Children(func() {
		btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		btn(p.a, ic.ClearTable, "清空当天日志").OnClick(func() {
			p.a.confirm("清空当天日志", "确定清空今天的日志文件内容？", func() {
				if err := p.a.logs.ClearLogs(); err != nil {
					p.errMsg.Set("清空失败: " + err.Error())
					return
				}
				ui.Current().Toast("已清空当天日志")
				p.reload()
			})
		})
		ui.Select(p.levelF, p.levelOptions()).Label("级别筛选").Style(s.Of(s.Width(130)))
		ui.Spacer()
		ui.SearchField(p.query).Placeholder("搜索时间 / 级别 / 模块 / 消息").Label("搜索日志").
			Style(s.Of(s.Width(300))).OnChange(func() { p.page.Set(0) })
	})
}

func logColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "idx", Title: "序号", Width: 64, Fixed: true, Align: s.Center},
		{ID: "time", Title: "时间", MinWidth: 160},
		{ID: "level", Title: "级别", MinWidth: 70},
		{ID: "module", Title: "模块", MinWidth: 100},
		{ID: "message", Title: "消息", MinWidth: 300},
	}
}

func (p *logsPage) renderTable() {
	items := ui.NewMemoFunc(p.pageRows, nil)
	tbl := ui.Table(items, func(it logRow) int { return it.key }, logColumns(), func(row logRow, col int) {
		rowIdx := rowIndexOf(items.Get(), func(x logRow) int { return x.key }, row.key)
		stripeCell(rowIdx, func() {
			it := row.entry
			switch col {
			case 0:
				ui.Text(rowNumberText(items.Get(), func(x logRow) int { return x.key },
					row.key, p.page.Get(), p.pageSize.Get())).Style(sMuted)
			case 1:
				ui.Text(it.Timestamp).Style(s.Of(s.NoWrap(true)))
			case 2:
				ui.Text(it.Level)
			case 3:
				ui.Text(it.Module)
			case 4:
				ui.Text(it.Message).Style(s.Of(s.NoWrap(true)))
			}

		})
	}).RowHeight(30).Scrollbars(false).HeaderCell(centerTableHeader).Label("日志列表").Style(sTable)
	bindAutoPageSize(p.a, tbl, "list_page_size_log", 12, 30, p.tableH, p.pageSize, p.page, func() int { return len(p.filtered()) })
}

func (p *logsPage) renderFooter() {
	pagerFooter(p.a, p.page,
		func() int { return len(p.filtered()) },
		nil,
		func() int { return len(p.pageItems()) },
		func() int { return p.pageSize.Get() })
}
