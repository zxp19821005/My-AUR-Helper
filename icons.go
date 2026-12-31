// icons.go 集中管理内嵌的 Lucide 图标（resources/icons/*.svg），
// 在包初始化时解析一次并以语义令牌（ic.*）供侧栏、页面标题与按钮复用。
package main

import (
	"embed"
	"fmt"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icons/*.svg
var iconFS embed.FS

// iconPack 是全局语义图标令牌集合，命名与旧版 src/icons/index.ts 保持一致。
type iconPack struct {
	// 导航 / 页面
	Dashboard, Packages, Updates, Backup, Cache, Proxy, Settings, Languages, Licenses, Logs *ui.SVG
	// 通用操作
	Add, Edit, Delete, Download, Upload, Refresh, RefreshCcw, Filter, Info, Clear, Copy, Search *ui.SVG
	// 业务操作
	Scan, BackupTo, Dedup, TestBatch, TestSingle, ParseProxy, ClearTable, FullCleanup *ui.SVG
	PreloadTag, UpdatePreview, UpdateApply, Install, SyncPkgbuild, FileDiff, FileCode *ui.SVG
	MemoryStick, Clock, Save, Reset, Check, Zap, List, Wifi, Eye, EyeOff, Wrench      *ui.SVG
	// 分页 / 方向
	PageFirst, PagePrev, PageNext, PageLast   *ui.SVG
	ArrowLeft, ArrowRight, ArrowUp, ArrowDown *ui.SVG
	ChevronUp, ChevronDown, ChevronsUpDown    *ui.SVG
	// 状态 / 主题
	StatusSuccess, StatusError, StatusWarning, StatusInfo *ui.SVG
	Sun, Moon, Loading                                    *ui.SVG
	PanelLeftClose, PanelLeftOpen                         *ui.SVG
}

// ic 是初始化后的全局图标令牌集合。
var ic = loadIcons()

// loadIcons 读取并解析全部内嵌 SVG；任一文件缺失或解析失败时立即 panic。
func loadIcons() *iconPack {
	parse := func(file string) *ui.SVG {
		data, err := iconFS.ReadFile("resources/icons/" + file + ".svg")
		if err != nil {
			panic(fmt.Sprintf("icons: 缺少内嵌图标 %s: %v", file, err))
		}
		return ui.MustParseSVG(data)
	}
	return &iconPack{
		Dashboard: parse("layout-dashboard"), Packages: parse("package"),
		Updates: parse("circle-arrow-up"), Backup: parse("hard-drive"),
		Cache: parse("database"), Proxy: parse("globe"),
		Settings: parse("settings"), Languages: parse("code"),
		Licenses: parse("file-text"), Logs: parse("scroll-text"),

		Add: parse("plus"), Edit: parse("pencil"), Delete: parse("trash-2"),
		Download: parse("download"), Upload: parse("upload"),
		Refresh: parse("refresh-cw"), RefreshCcw: parse("refresh-ccw"),
		Filter: parse("filter"), Info: parse("info"), Clear: parse("x"),
		Copy: parse("copy"), Search: parse("search"),

		Scan: parse("folder-search"), BackupTo: parse("folder-down"),
		Dedup: parse("git-merge"), TestBatch: parse("zap"),
		TestSingle: parse("test-tube"), ParseProxy: parse("file-code"),
		ClearTable: parse("eraser"), FullCleanup: parse("file-x-2"),
		PreloadTag: parse("tag"), UpdatePreview: parse("file-diff"),
		UpdateApply: parse("package-check"), Install: parse("package-plus"),
		SyncPkgbuild: parse("download"), FileDiff: parse("file-diff"),
		FileCode: parse("file-code"), MemoryStick: parse("memory-stick"),
		Clock: parse("clock"), Save: parse("save"), Reset: parse("rotate-ccw"),
		Check: parse("check"), Zap: parse("zap"), List: parse("list"),
		Wifi: parse("wifi"), Eye: parse("eye"), EyeOff: parse("eye-off"), Wrench: parse("wrench"),

		PageFirst: parse("skip-back"), PagePrev: parse("chevron-left"),
		PageNext: parse("chevron-right"), PageLast: parse("skip-forward"),
		ArrowLeft: parse("arrow-left"), ArrowRight: parse("arrow-right"),
		ArrowUp: parse("arrow-up"), ArrowDown: parse("arrow-down"),
		ChevronUp: parse("chevron-up"), ChevronDown: parse("chevron-down"),
		ChevronsUpDown: parse("chevrons-up-down"),

		StatusSuccess: parse("circle-check"), StatusError: parse("circle-x"),
		StatusWarning: parse("triangle-alert"), StatusInfo: parse("circle-alert"),
		PanelLeftClose: parse("panel-left-close"), PanelLeftOpen: parse("panel-left-open"),
		Sun: parse("sun"), Moon: parse("moon"), Loading: parse("loader-circle"),
	}
}
