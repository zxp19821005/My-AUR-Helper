// legacy_ui_test.go 用旧库快照副本端到端验证 P3 界面数据：2030 条软件与 is_outdated 数量一致。
package main

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

func copyLegacyDB(t *testing.T) string {
	t.Helper()
	gzPath := filepath.Join("legacy-db", "my_aur_helper.db.gz")
	f, err := os.Open(gzPath)
	if os.IsNotExist(err) {
		t.Skip("未找到 legacy-db/my_aur_helper.db.gz，跳过旧库 UI 验证")
	}
	if err != nil {
		t.Fatalf("打开旧库快照失败: %v", err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("读取 gzip 失败: %v", err)
	}
	defer zr.Close()
	dst := filepath.Join(t.TempDir(), "my_aur_helper.db")
	out, err := os.Create(dst)
	if err != nil {
		t.Fatalf("创建临时数据库失败: %v", err)
	}
	if _, err := io.Copy(out, zr); err != nil {
		out.Close()
		t.Fatalf("解压旧库失败: %v", err)
	}
	if err := out.Close(); err != nil {
		t.Fatalf("关闭临时数据库失败: %v", err)
	}
	return dst
}

func TestLegacyDatabaseInUI(t *testing.T) {
	dbPath := copyLegacyDB(t)
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("打开旧库失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	// 迁移前读取基线 is_outdated 数量（由原始 SQL 决定）
	before, err := st.GetDashboardStats()
	if err != nil {
		t.Fatalf("迁移前统计失败: %v", err)
	}
	if err := st.Initialize(); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	a := newApp(st, dbPath, nil)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	stats := a.dashP.stats.Peek()
	if stats == nil {
		t.Fatal("仪表盘统计为空")
	}
	if stats.PkgTotal != 2030 {
		t.Fatalf("软件总数应为 2030，实际 %d", stats.PkgTotal)
	}
	if stats.PkgOutdated != before.PkgOutdated || stats.PkgTotal != before.PkgTotal {
		t.Fatalf("迁移后统计与旧库不一致: before=%+v after=%+v", before, stats)
	}
	entries, err := a.sw.ListSoftwareView()
	if err != nil || len(entries) != 2030 {
		t.Fatalf("list_software_view = (%d,%v), want 2030", len(entries), err)
	}
	outdated := 0
	for _, e := range entries {
		if e.IsOutdated {
			outdated++
		}
	}
	if int64(outdated) != stats.PkgOutdated {
		t.Fatalf("列表 is_outdated=%d 与统计=%d 不一致", outdated, stats.PkgOutdated)
	}
	a.router.Push("/packages")
	tt.Frame()
	if !tt.HasText("共 2030 条") {
		t.Fatalf("软件管理页应显示 2030 条: %v", tt.Texts())
	}
}
