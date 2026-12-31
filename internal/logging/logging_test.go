// logging_test.go 覆盖日志解析、写入轮转、增量读取与清理当天日志。
package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseLogLine(t *testing.T) {
	e, ok := ParseLogLine("2026-12-31 10:20:30.123 - 信息: [checker] 检查完成")
	if !ok {
		t.Fatal("应解析成功")
	}
	if e.Timestamp != "2026-12-31 10:20:30.123" || e.Level != "信息" || e.Module != "checker" || e.Message != "检查完成" {
		t.Fatalf("解析结果错误: %+v", e)
	}
	if _, ok := ParseLogLine("无法解析的一行"); ok {
		t.Fatal("无效行应返回 false")
	}
}

func TestInitWriteReadRotateClear(t *testing.T) {
	dir := t.TempDir()
	Close()
	if err := Init(dir, "applog", 200, 2); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(Close)
	for i := 0; i < 8; i++ {
		Infof("test", "消息编号 %d 填充内容填充内容填充内容", i)
	}
	Close()

	entries, err := ReadLogEntries(dir, "applog", 3)
	if err != nil {
		t.Fatalf("读取日志失败: %v", err)
	}
	if len(entries) == 0 || len(entries) > 3 {
		t.Fatalf("limit=3 应返回 1..3 条，实际 %d", len(entries))
	}
	if !strings.Contains(entries[len(entries)-1].Message, "消息编号 7") {
		t.Fatalf("最后一条应为编号 7: %+v", entries[len(entries)-1])
	}
	// 轮转后应有多个文件
	matches, _ := filepath.Glob(filepath.Join(dir, "applog-*.log"))
	if len(matches) < 2 {
		t.Fatalf("超限后应产生轮转文件，实际 %v", matches)
	}
	// maxFiles=2 限制轮转文件数量（当天文件 + 最多 2 个轮转）
	if len(matches) > 3 {
		t.Fatalf("轮转文件数超出 maxFiles 限制: %v", matches)
	}

	// 增量读取
	before, _ := filepath.Glob(filepath.Join(dir, "applog-*.log"))
	var target string
	for _, p := range before {
		if strings.Count(filepath.Base(p), ".") == 1 {
			target = p
		}
	}
	if target == "" {
		t.Fatal("未找到当天日志文件")
	}
	pos := int64(len("2026-01-01 00:00:00.000 - 信息: [a] 既有\n"))
	base := filepath.Base(target)
	f, err := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("2026-12-31 11:00:00.000 - 警告: [inc] 新增一行\n")
	f.Close()
	// 偏移应落在真实文件内容内
	st, _ := os.Stat(target)
	if pos > st.Size() {
		pos = 0
	}
	newEntries, newPos, newFile, err := ReadNewLogEntries(dir, "applog", pos, base, 10)
	if err != nil {
		t.Fatalf("增量读取失败: %v", err)
	}
	if newFile != base || newPos != st.Size() {
		t.Fatalf("文件或偏移不符: file=%s pos=%d want=%d", newFile, newPos, st.Size())
	}
	if len(newEntries) == 0 {
		t.Fatal("应读到新增日志")
	}
	last := newEntries[len(newEntries)-1]
	if last.Module != "inc" || last.Level != "警告" {
		t.Fatalf("最后一条应为新增行: %+v", last)
	}
	_ = newPos

	// 清理当天日志：截断为空
	today := time.Now().Format("2006-01-02")
	todayPath := filepath.Join(dir, "applog-"+today+".log")
	if _, err := os.Stat(todayPath); err == nil {
		if err := ClearTodayLog(dir, "applog"); err != nil {
			t.Fatalf("清理失败: %v", err)
		}
		if info, _ := os.Stat(todayPath); info != nil && info.Size() != 0 {
			t.Fatalf("清理后文件应为空，实际 %d 字节", info.Size())
		}
	}
}

func TestReadLogEntriesMissingDirReturnsEmpty(t *testing.T) {
	entries, err := ReadLogEntries(filepath.Join(t.TempDir(), "none"), "applog", 10)
	if err != nil {
		t.Fatalf("目录不存在不应报错: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("应为空切片: %+v", entries)
	}
}
