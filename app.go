// app.go 定义应用状态、领域服务集合、路由注册、全局对话框与异步任务调度。
package main

import (
	"context"
	"fmt"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/cache"
	"github.com/zxp19821005/My-AUR-Helper/internal/service"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// app 持有窗口界面用到的全部状态与领域服务。
type app struct {
	dbPath   string
	st       *store.Store
	cacheMgr *cache.Manager

	sw      *service.SoftwareService
	dash    *service.DashboardService
	setSvc  *service.SettingsService
	enums   *service.EnumService
	mem     *service.MemoryCacheService
	logs    *service.LogService
	proxy   *service.ProxyService
	upd     *service.SoftwareUpdateService
	syncSvc *service.SyncService
	chk     *service.CheckService

	router  *ui.Router
	page    *ui.Signal[string]
	theme   *ui.Signal[string]
	btnMode *ui.Signal[string]

	tabs             *ui.Signal[[]string]
	tabIdx           *ui.Signal[int]
	sidebarCollapsed *ui.Signal[bool]

	running  *ui.Signal[bool]
	progress *ui.Signal[float64]
	taskText *ui.Signal[string]
	cancelMu sync.Mutex
	cancelFn context.CancelFunc

	// 多任务调度：普通任务保持独占，软件同步/检查任务可按 key 并行并用于按钮禁用。
	taskSeq  int
	tasks    map[int]*runningTask
	busyKeys *ui.Set[string]

	confirmOpen   *ui.Signal[bool]
	confirmTitle  *ui.Signal[string]
	confirmMsg    *ui.Signal[string]
	confirmAction func()

	promptOpen   *ui.Signal[bool]
	promptTitle  *ui.Signal[string]
	promptHint   *ui.Signal[string]
	promptValue  *ui.Signal[string]
	promptAction func(string)

	textOpen    *ui.Signal[bool]
	textTitle   *ui.Signal[string]
	textContent *ui.Signal[string]

	dashP     *dashboardPage
	pkgP      *packagesPage
	pkgForm   *pkgFormState
	pkgDetail *pkgDetailState
	detailP   *detailPage
	updP      *updatesPage
	backupP   *backupPage
	cacheP    *cachePage
	proxyP    *proxyPage
	setP      *settingsPage
	licP      *licensePage
	langP     *languagePage
	logP      *logsPage
	toolsP    *toolsPage
}

// newApp 组装服务与页面状态；缓存管理器可为 nil（测试时禁用缓存）。
func newApp(st *store.Store, dbPath string, cacheMgr *cache.Manager) *app {
	btnMode := buttonModeBoth
	themeKey := themeDark
	collapsed := true
	if st != nil {
		btnMode = loadButtonMode(st)
		themeKey = loadThemeSetting(st)
		collapsed = loadSidebarCollapsed(st)
	}
	a := &app{
		dbPath: dbPath, st: st, cacheMgr: cacheMgr,
		sw: service.NewSoftwareService(st), dash: &service.DashboardService{Store: st},
		setSvc: &service.SettingsService{Store: st, Cache: cacheMgr},
		enums:  &service.EnumService{Store: st, Cache: cacheMgr},
		mem:    &service.MemoryCacheService{Manager: cacheMgr},
		logs:   &service.LogService{Store: st}, proxy: service.NewProxyService(st),
		upd: service.NewSoftwareUpdateService(st), syncSvc: service.NewSyncService(st),
		chk:  service.NewCheckService(st),
		page: ui.NewSignal("/"), theme: ui.NewSignal(themeKey),
		btnMode: ui.NewSignal(btnMode),
		tabs:    ui.NewSignalFunc([]string{"/"}, nil), tabIdx: ui.NewSignal(0),
		sidebarCollapsed: ui.NewSignal(collapsed),
		running:          ui.NewSignal(false), progress: ui.NewSignal(0.0), taskText: ui.NewSignal("就绪"),
		tasks: map[int]*runningTask{}, busyKeys: ui.NewSet[string](),
		confirmOpen: ui.NewSignal(false), confirmTitle: ui.NewSignal(""), confirmMsg: ui.NewSignal(""),
		promptOpen: ui.NewSignal(false), promptTitle: ui.NewSignal(""), promptHint: ui.NewSignal(""),
		promptValue: ui.NewSignal(""),
		textOpen:    ui.NewSignal(false), textTitle: ui.NewSignal(""), textContent: ui.NewSignal(""),
	}
	a.router = ui.NewRouter("/")
	a.router.Transition = ui.PageNone
	a.dashP = newDashboardPage(a)
	a.pkgP = newPackagesPage(a)
	a.pkgForm = newPkgForm(a)
	a.pkgDetail = newPkgDetailState(a)
	a.detailP = newDetailPage(a)
	a.updP = newUpdatesPage(a)
	a.backupP = newBackupPage(a)
	a.cacheP = newCachePage(a)
	a.proxyP = newProxyPage(a)
	a.setP = newSettingsPage(a)
	a.licP = newLicensePage(a)
	a.langP = newLanguagePage(a)
	a.logP = newLogsPage(a)
	a.toolsP = newToolsPage(a)
	a.reloadRoute("/")
	return a
}

// view 是主窗口视图函数（只执行一次）。
func (a *app) view() {
	applyTheme(ui.Current(), a.theme.Peek())
	ui.Row().Style(sRoot).Children(func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			if a.sidebarCollapsed.Get() {
				return sSidebarColCollapsed
			}
			return sSidebarCol
		})).Children(func() {
			a.sidebarBrand()
			ui.Dynamic(func() {
				if a.sidebarCollapsed.Get() {
					a.sidebarIcons()
				} else {
					a.sidebar()
				}
			})
			a.sidebarToggle()
		})
		a.syncPageSignal()
		ui.Column().Style(sMain).Children(func() {
			a.tabBar()
			a.router.View(func(r *ui.Route) {
				switch {
				case r.Match("/"):
					r.Title("仪表盘")
					a.dashP.render()
				case r.Match("/packages"):
					r.Title("软件管理")
					a.pkgP.render()
				case r.Match("/packages/{pkgname}"):
					r.Title("软件详情")
					a.detailP.render(r.Param("pkgname"))
				case r.Match("/updates"):
					r.Title("软件更新")
					a.updP.render()
				case r.Match("/backup"):
					r.Title("备份管理")
					a.backupP.render()
				case r.Match("/cache"):
					r.Title("缓存管理")
					a.cacheP.render()
				case r.Match("/proxy"):
					r.Title("代理设置")
					a.proxyP.render()
				case r.Match("/settings"):
					r.Title("设置")
					a.setP.render()
				case r.Match("/licenses"):
					r.Title("许可证管理")
					a.licP.render()
				case r.Match("/languages"):
					r.Title("编程语言管理")
					a.langP.render()
				case r.Match("/logs"):
					r.Title("日志查看")
					a.logP.render()
				case r.Match("/tools"):
					r.Title("维护工具")
					a.toolsP.render()
				default:
					ui.Text("页面不存在")
				}
			})
			a.taskBar()
		})
	})
	a.renderDialogs()
	a.pkgForm.render()
	a.pkgDetail.render()
}

// renderDialogs 渲染全局确认/输入/文本对话框。

// confirm 打开通用确认对话框。

// prompt 打开通用单行输入对话框。

// showText 打开长文本展示对话框（sudoers 命令、diff 等）。

// runningTask 表示一个正在运行的后台任务。
type runningTask struct {
	id       int
	keys     []string
	title    string
	message  string
	progress float64
	cancel   context.CancelFunc
	parallel bool
}

// startTask 在后台执行独占长任务，主线程只通过 c.Post 更新进度信号与 toast。
func (a *app) startTask(c *ui.Context, title string, work func(ctx context.Context, report func(msg string, frac float64)) string) {
	if a.running.Peek() {
		c.Toast("已有任务在运行，请等待完成或取消")
		return
	}
	a.launchTask(c, title, false, nil, work)
}

// startParallelTask 启动可按 key 追踪的并行任务（如软件包同步/检查）。
// 同一 key 的任务在运行期间不可重复启动，不同 key 可同时运行。
func (a *app) startParallelTask(c *ui.Context, keys []string, title string, work func(ctx context.Context, report func(msg string, frac float64)) string) {
	if a.hasExclusiveTask() || (a.running.Peek() && len(a.tasks) == 0) {
		c.Toast("已有任务在运行，请等待完成或取消")
		return
	}
	for _, key := range keys {
		if key != "" && a.busyKeys.PeekHas(key) {
			c.Toast("该任务正在运行，请稍候")
			return
		}
	}
	a.launchTask(c, title, true, keys, work)
}

// hasExclusiveTask 报告是否有独占任务在运行。
func (a *app) hasExclusiveTask() bool {
	for _, t := range a.tasks {
		if !t.parallel {
			return true
		}
	}
	return false
}

// taskBusy 报告指定 key 的并行任务是否正在运行（响应式读取，供按钮 Disabled 使用）。
func (a *app) taskBusy(key string) bool {
	return a.busyKeys.Has(key)
}

func (a *app) launchTask(c *ui.Context, title string, parallel bool, keys []string, work func(ctx context.Context, report func(msg string, frac float64)) string) {
	ctx, cancel := context.WithCancel(context.Background())
	a.taskSeq++
	id := a.taskSeq
	t := &runningTask{id: id, keys: keys, title: title, message: title, cancel: cancel, parallel: parallel}
	a.tasks[id] = t
	for _, key := range keys {
		if key != "" {
			a.busyKeys.Add(key)
		}
	}
	a.refreshTaskSignals()
	path := a.router.Path()
	go func() {
		defer cancel()
		msg := work(ctx, func(m string, frac float64) {
			c.Post(func() {
				if cur, ok := a.tasks[id]; ok {
					cur.message = m
					cur.progress = frac
					a.refreshTaskSignals()
				}
			})
		})
		c.Post(func() {
			delete(a.tasks, id)
			for _, key := range keys {
				if key != "" {
					a.busyKeys.Delete(key)
				}
			}
			if len(a.tasks) == 0 {
				a.running.Set(false)
				a.progress.Set(1)
				a.taskText.Set(msg)
			} else {
				a.refreshTaskSignals()
			}
			c.Toast(msg)
			a.reloadRoute(path)
		})
	}()
}

// refreshTaskSignals 根据运行中的任务聚合状态栏进度与文案。
func (a *app) refreshTaskSignals() {
	if len(a.tasks) == 0 {
		return
	}
	sum := 0.0
	latestID := 0
	var latest *runningTask
	for _, t := range a.tasks {
		sum += t.progress
		if t.id > latestID {
			latestID = t.id
			latest = t
		}
	}
	a.running.Set(true)
	a.progress.Set(sum / float64(len(a.tasks)))
	if len(a.tasks) == 1 {
		a.taskText.Set(latest.message)
		return
	}
	a.taskText.Set(fmt.Sprintf("运行中 %d 个任务：%s", len(a.tasks), latest.message))
}

// withSyncStages 为同步任务上下文绑定阶段进度回调，多个并行任务互不影响。
func withSyncStages(ctx context.Context, report func(msg string, frac float64)) context.Context {
	return service.WithStage(ctx, func(frac float64, msg string) {
		report(msg, frac)
	})
}

// stopTask 取消正在运行的任务。
func (a *app) stopTask() {
	a.cancelMu.Lock()
	fn := a.cancelFn
	a.cancelMu.Unlock()
	if fn != nil {
		fn()
	}
	for _, t := range a.tasks {
		t.cancel()
	}
}

// reloadRoute 按当前路径刷新对应页面的数据。
func (a *app) reloadRoute(path string) {
	switch {
	case path == "/" || path == "":
		a.dashP.reload()
	case path == "/packages":
		a.pkgP.reload()
	case strings.HasPrefix(path, "/packages/"):
		a.detailP.reload(strings.TrimPrefix(path, "/packages/"))
	case path == "/updates":
		a.updP.reload()
	case path == "/backup":
		a.backupP.reload()
	case path == "/cache":
		a.cacheP.reload()
	case path == "/proxy":
		a.proxyP.reload()
	case path == "/settings":
		a.setP.reload()
	case path == "/licenses":
		a.licP.reload()
	case path == "/languages":
		a.langP.reload()
	case path == "/logs":
		a.logP.reload()
	}
	// 详情弹窗打开时，任务完成或列表刷新后同步载入最新详情。
	if a.pkgDetail != nil && a.pkgDetail.open.Peek() {
		a.pkgDetail.reload()
	}
}

// routeBase 将详情路径映射到侧栏导航项。
func routeBase(path string) string {
	if strings.HasPrefix(path, "/packages/") {
		return "/packages"
	}
	return path
}
