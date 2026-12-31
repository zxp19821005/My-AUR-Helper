// main.go 是 P0 原生 UI 可行性验证程序的入口：打开旧版 SQLite 副本，
// 创建主窗口、系统托盘与关闭到托盘行为。
package main

import (
	_ "embed"
	"flag"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed resources/icon.png
var iconPNG []byte

func main() {
	dbFlag := flag.String("db", defaultDBPath(), "旧版 SQLite 数据库路径（只读打开）")
	flag.Parse()

	items, err := loadSoftware(*dbFlag)
	if err != nil {
		log.Printf("加载软件列表失败: %v", err)
	}
	log.Printf("已加载 %d 条软件记录（%s）", len(items), *dbFlag)

	a := newApp(*dbFlag, items, err)

	var win *mygo.Window
	showWindow := func() {
		if win != nil {
			win.Show()
			win.Focus()
		}
	}

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "My-AUR-Helper (MyGo POC)",
			Width:     1280,
			Height:    800,
			MinWidth:  960,
			MinHeight: 600,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})

		// 关闭窗口时最小化到托盘（与旧版 close_action=minimize_to_tray 对齐）。
		win.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting {
				e.PreventDefault()
				win.Hide()
			}
		})

		_, terr := mygo.NewTray(mygo.TrayOptions{
			ID:      "main-tray",
			Icon:    iconPNG,
			ToolTip: "My-AUR-Helper (MyGo POC)",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showWindow() }},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			}),
		})
		if terr != nil {
			log.Printf("创建托盘图标失败: %v", terr)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
