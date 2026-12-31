// main.go 是 My-AUR-Helper 原生 UI（Go + MyGo）的启动入口：
// 打开/迁移 SQLite 数据库、初始化日志与内存缓存，创建主窗口、系统托盘与关闭策略。
package main

import (
	_ "embed"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/cache"
	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

//go:embed resources/icon.png
var iconPNG []byte

// configRoot 返回旧版应用配置根目录（~/.config/com.zxp19821005.aur-helper）。
func configRoot() string {
	base, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "com.zxp19821005.aur-helper")
}

// defaultDBPath 返回默认数据库路径，可用 MY_AUR_HELPER_DB 覆盖。
func defaultDBPath() string {
	if p := os.Getenv("MY_AUR_HELPER_DB"); p != "" {
		return p
	}
	return filepath.Join(configRoot(), "my_aur_helper.db")
}

// initLogging 读取日志设置并初始化文件日志。
func initLogging(st *store.Store) {
	dir, _ := st.GetSettingValue("log_dir")
	if strings.TrimSpace(dir) == "" {
		dir = filepath.Join(configRoot(), "logs")
	}
	prefix, _ := st.GetSettingValue("log_prefix")
	if strings.TrimSpace(prefix) == "" {
		prefix = "applog"
	}
	maxSize := int64(10 * 1024 * 1024)
	if v, ok := st.GetSettingValue("log_max_size"); ok {
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n > 0 {
			maxSize = n
		}
	}
	maxFiles := 7
	if v, ok := st.GetSettingValue("log_max_files"); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
			maxFiles = n
		}
	}
	if err := logging.Init(logging.ExpandTilde(dir), prefix, maxSize, maxFiles); err != nil {
		log.Printf("初始化日志失败: %v", err)
	}
}

func main() {
	dbFlag := flag.String("db", defaultDBPath(), "SQLite 数据库路径")
	flag.Parse()

	st, err := store.Open(*dbFlag)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer st.Close()
	if err := st.Initialize(); err != nil {
		log.Fatalf("迁移数据库失败: %v", err)
	}
	initLogging(st)
	defer logging.Close()
	logging.Infof("main", "启动 My-AUR-Helper，数据库: %s", *dbFlag)

	cacheMgr := cache.NewManager(cache.ConfigFromLookup(st.GetSettingValue))
	if err := cacheMgr.LoadFromDisk(); err != nil {
		logging.Warnf("cache", "加载磁盘缓存失败: %v", err)
	}
	stopFlush := startCacheFlush(cacheMgr)
	defer stopFlush()
	defer func() {
		if _, err := cacheMgr.Flush(); err != nil {
			logging.Warnf("cache", "退出写盘失败: %v", err)
		}
	}()

	a := newApp(st, *dbFlag, cacheMgr)

	var win *mygo.Window
	showWindow := func() {
		if win != nil {
			win.Show()
			win.Focus()
		}
	}

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "My-AUR-Helper",
			Width:     1360,
			Height:    860,
			MinWidth:  1000,
			MinHeight: 640,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
		// 关闭策略：默认最小化到托盘；close_action=exit 时直接退出。
		win.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting {
				return
			}
			action, _ := a.st.GetSettingValue("close_action")
			if strings.TrimSpace(action) == "exit" {
				return
			}
			e.PreventDefault()
			win.Hide()
		})
		showTray, _ := a.st.GetSettingValue("show_tray_icon")
		if strings.TrimSpace(showTray) != "false" {
			if _, err := mygo.NewTray(mygo.TrayOptions{
				ID:      "main-tray",
				Icon:    iconPNG,
				ToolTip: "My-AUR-Helper",
				Menu: mygo.NewMenu([]*mygo.MenuItem{
					{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showWindow() }},
					mygo.Separator(),
					{Role: mygo.RoleQuit},
				}),
			}); err != nil {
				logging.Warnf("main", "创建托盘图标失败: %v", err)
			}
		}
	})

	if err := mygo.App.Run(); err != nil {
		logging.Errorf("main", "应用退出异常: %v", err)
		log.Fatal(err)
	}
}

// startCacheFlush 按 memory_cache_write_interval 周期写盘，返回停止函数。
func startCacheFlush(m *cache.Manager) func() {
	secs := m.Config().WriteIntervalSecs
	if secs == 0 {
		return func() {}
	}
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(time.Duration(secs) * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if _, err := m.Flush(); err != nil {
					logging.Warnf("cache", "定时写盘失败: %v", err)
				}
			}
		}
	}()
	return func() { close(stop) }
}
