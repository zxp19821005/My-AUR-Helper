// state.go 定义 POC 窗口的响应式状态（signals）与筛选/排序/分页逻辑。
package main

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// app 持有窗口界面用到的全部状态。
type app struct {
	dbPath  string
	loadErr error
	items   []Software

	query     *ui.Signal[string]
	page      *ui.Signal[int]
	order     *ui.Signal[ui.SortOrder]
	chosen    *ui.Set[int64]
	detail    *ui.Signal[*Software]
	inputTest *ui.Signal[string]
	dark      *ui.Signal[bool]

	progress *ui.Signal[float64]
	taskText *ui.Signal[string]
	running  *ui.Signal[bool]
	cancel   context.CancelFunc
	pageSize int
}

// newApp 创建初始状态；items 为已加载的软件列表（或空列表 + loadErr）。
func newApp(dbPath string, items []Software, loadErr error) *app {
	return &app{
		dbPath:    dbPath,
		loadErr:   loadErr,
		items:     items,
		query:     ui.NewSignal(""),
		page:      ui.NewSignal(0),
		order:     ui.NewSignal(ui.SortOrder{Column: "pkgname"}),
		chosen:    ui.NewSet[int64](),
		detail:    ui.NewSignal[*Software](nil),
		inputTest: ui.NewSignal(""),
		dark:      ui.NewSignal(false),
		progress:  ui.NewSignal(0.0),
		taskText:  ui.NewSignal("就绪"),
		running:   ui.NewSignal(false),
		pageSize:  50,
	}
}

// setQuery 更新搜索词并回到第一页（程序化入口；界面输入走 SearchField 的 OnChange）。
func (a *app) setQuery(q string) {
	a.query.Set(q)
	a.page.Set(0)
}

// filteredSorted 按搜索词过滤并按当前排序列排序（不修改 items）。
func (a *app) filteredSorted() []Software {
	q := strings.ToLower(strings.TrimSpace(a.query.Get()))
	order := a.order.Get()
	out := make([]Software, 0, len(a.items))
	for _, s := range a.items {
		if q == "" || matchesQuery(s, q) {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(x, y Software) int {
		d := compareSoftware(x, y, order.Column)
		if order.Descending {
			return -d
		}
		return d
	})
	return out
}

// matchesQuery 在包名、版本、说明中做大小写不敏感的子串匹配。
func matchesQuery(s Software, q string) bool {
	return strings.Contains(strings.ToLower(s.Pkgname), q) ||
		strings.Contains(strings.ToLower(s.AurVersion), q) ||
		strings.Contains(strings.ToLower(s.UpstreamVersion), q) ||
		strings.Contains(strings.ToLower(s.Pkgdesc), q)
}

// compareSoftware 按列 ID 比较两条记录。
func compareSoftware(a, b Software, col string) int {
	switch col {
	case "aur":
		return strings.Compare(a.AurVersion, b.AurVersion)
	case "upstream":
		return strings.Compare(a.UpstreamVersion, b.UpstreamVersion)
	case "type":
		return a.PackageTypeID - b.PackageTypeID
	case "checker":
		return a.CheckerTypeID - b.CheckerTypeID
	case "status":
		return boolToInt(a.Outdated) - boolToInt(b.Outdated)
	default:
		return strings.Compare(strings.ToLower(a.Pkgname), strings.ToLower(b.Pkgname))
	}
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// pageSlice 返回过滤排序后第 page 页的数据。
func (a *app) pageSlice(filtered []Software, page int) []Software {
	if page < 0 {
		page = 0
	}
	start := page * a.pageSize
	if start >= len(filtered) {
		return nil
	}
	end := min(start+a.pageSize, len(filtered))
	return filtered[start:end]
}

// pageCount 计算总页数（至少 1 页，便于显示「第 1 / 1 页」）。
func (a *app) pageCount(total int) int {
	return max(1, (total+a.pageSize-1)/a.pageSize)
}
