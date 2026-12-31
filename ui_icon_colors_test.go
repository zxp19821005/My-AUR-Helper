// ui_icon_colors_test.go 校验按钮图标语义着色规则。
package main

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestButtonIconToneRules(t *testing.T) {
	cases := []struct {
		icon  *ui.SVG
		label string
		want  buttonIconTone
	}{
		{ic.Add, "新增", buttonToneAdd},
		{ic.Edit, "软件编辑", buttonToneAdd},
		{ic.Save, "保存", buttonToneAdd},
		{ic.Install, "安装", buttonToneAdd},
		{ic.RefreshCcw, "同步 AUR", buttonToneUpdate},
		{ic.Refresh, "更新上游信息", buttonToneUpdate},
		{ic.Refresh, "刷新", buttonToneUpdate},
		{ic.SyncPkgbuild, "从PKGBUILD同步", buttonToneUpdate},
		{ic.UpdateApply, "应用写回", buttonToneUpdate},
		{ic.Check, "检查上游", buttonToneUpdate},
		{ic.Delete, "删除", buttonToneDelete},
		{ic.ClearTable, "清空记录", buttonToneDelete},
		{ic.Clear, "清空选择", buttonToneDelete},
		{ic.FullCleanup, "清理系统缓存", buttonToneDelete},
		{ic.Clear, "取消", buttonToneOther},
		{ic.Info, "安装信息", buttonToneOther},
		{ic.Info, "清理免密命令", buttonToneOther},
		{ic.Filter, "筛选", buttonToneOther},
		{ic.Search, "搜索 AUR 包", buttonToneOther},
		{ic.TestSingle, "测试", buttonToneOther},
		{ic.Scan, "扫描备份目录", buttonToneOther},
		{ic.BackupTo, "备份所选到子目录", buttonToneOther},
		{ic.Copy, "备份新版到已有位置", buttonToneOther},
		{ic.PagePrev, "上一页", buttonToneOther},
	}
	for _, c := range cases {
		if got := buttonIconToneFor(c.icon, c.label); got != c.want {
			t.Errorf("buttonIconToneFor(%q) = %v, want %v", c.label, got, c.want)
		}
	}
}

func TestButtonIconColors(t *testing.T) {
	if got := buttonIconColor(buttonToneAdd); got != buttonIconBlue {
		t.Errorf("新增/修改类应为蓝色: %v", got)
	}
	if got := buttonIconColor(buttonToneUpdate); got != style.Palette.Success {
		t.Errorf("更新类应为绿色: %v", got)
	}
	if got := buttonIconColor(buttonToneDelete); got != style.Palette.Danger {
		t.Errorf("删除类应为红色: %v", got)
	}
	if got := buttonIconColor(buttonToneOther); got != style.Palette.Warning {
		t.Errorf("其他类应为黄色: %v", got)
	}
	if got := stringValueText(func() string { return "更新" }); got != "更新" {
		t.Errorf("动态标签文本读取失败: %q", got)
	}
}
