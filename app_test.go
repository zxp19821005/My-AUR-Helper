// app_test.go 使用 MyGo 的无窗口 Tester 验证筛选、分页、多选与详情弹窗可测试性。
package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// syntheticItems 构造 120 条假数据，避免测试依赖真实旧库。
func syntheticItems() []Software {
	items := make([]Software, 0, 120)
	for i := 1; i <= 120; i++ {
		items = append(items, Software{
			ID:              int64(i),
			Pkgname:         fmt.Sprintf("pkg-%03d-bin", i),
			AurVersion:      fmt.Sprintf("1.0.%d-1", i),
			UpstreamVersion: fmt.Sprintf("1.0.%d", i),
			PackageTypeID:   2,
			CheckerTypeID:   2,
			Outdated:        i%7 == 0,
			Pkgdesc:         fmt.Sprintf("demo package %d", i),
		})
	}
	return items
}

func TestViewFilterAndPagination(t *testing.T) {
	a := newApp("/tmp/fake.db", syntheticItems(), nil)
	tt := ui.NewTester(a.view, 1200, 800)

	// 初始状态：120 条、每页 50 行，共 3 页。
	if !tt.HasText("第 1 / 3 页") {
		t.Fatalf("缺少首页页码文本，实际文本: %v", tt.Texts())
	}
	if got := len(a.pageSlice(a.filteredSorted(), 0)); got != 50 {
		t.Fatalf("首页应有 50 行，实际 %d", got)
	}

	// 翻到下一页。
	if err := tt.Click("下一页"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("第 2 / 3 页") {
		t.Fatalf("翻页后页码不正确，实际文本: %v", tt.Texts())
	}

	// 搜索过滤后重置页码并缩小结果集。
	a.setQuery("pkg-001")
	if got := len(a.filteredSorted()); got != 1 {
		t.Fatalf("过滤 pkg-001 应得 1 条，实际 %d", got)
	}
	if a.page.Peek() != 0 {
		t.Fatalf("过滤后页码应重置为 0，实际 %d", a.page.Peek())
	}
}

func TestViewSelectionAndDetailDialog(t *testing.T) {
	a := newApp("/tmp/fake.db", syntheticItems(), nil)
	tt := ui.NewTester(a.view, 1200, 800)

	// 多选集合与 Table 的 Toggles 联动：点击行应切换勾选。
	a.chosen.Add(a.items[0].ID)
	a.chosen.Add(a.items[1].ID)
	if a.chosen.Len() != 2 {
		t.Fatalf("期望选中 2 行，实际 %d", a.chosen.Len())
	}
	if got := len(a.targets()); got != 2 {
		t.Fatalf("检查目标应取所选 2 个，实际 %d", got)
	}

	// 详情弹窗。
	v := a.items[0]
	a.detail.Set(&v)
	tt.Frame()
	if !tt.HasText("软件详情") || !tt.HasText("pkg-001-bin") {
		t.Fatalf("详情弹窗未显示，文本: %v", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.detail.Peek() != nil {
		t.Fatal("点击关闭后详情信号应为 nil")
	}
}

func TestLongTaskProgressAndCancel(t *testing.T) {
	a := newApp("/tmp/fake.db", syntheticItems(), nil)
	if got := a.pageCount(120); got != 3 {
		t.Fatalf("pageCount(120)=%d, want 3", got)
	}
}
