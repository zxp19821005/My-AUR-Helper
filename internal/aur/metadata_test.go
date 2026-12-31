// metadata_test.go 覆盖 AUR 元数据归档解析、过滤与下载参数护栏（T095–T103）。
package aur

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func gzipBytes(t *testing.T, raw string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(raw)); err != nil {
		t.Fatalf("gzip 写入失败: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip 关闭失败: %v", err)
	}
	return buf.Bytes()
}

func TestT095ParseArchiveBuildsNameIndexWithKeptFields(t *testing.T) {
	payload := `[
		{"Name":"yay","Version":"12.0-1","Depends":["git"],"NumVotes":999,"OutOfDate":1760000000},
		{"Name":"paru","Version":"2.0-1","Depends":[],"NumVotes":10}
	]`
	idx, err := ParseArchive(gzipBytes(t, payload))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(idx) != 2 {
		t.Fatalf("索引条目数应为 2: %d", len(idx))
	}
	yay, ok := idx["yay"]
	if !ok {
		t.Fatalf("缺少 yay")
	}
	if yay["Version"] != "12.0-1" {
		t.Fatalf("Version 保留错误: %v", yay["Version"])
	}
	deps, ok := yay["Depends"].([]any)
	if !ok || len(deps) == 0 || deps[0] != "git" {
		t.Fatalf("Depends 保留错误: %#v", yay["Depends"])
	}
	if _, dup := yay["NumVotes"]; dup {
		t.Fatalf("NumVotes 应被裁掉")
	}
	if got := fmt.Sprint(yay["OutOfDate"]); got != "1760000000" {
		t.Fatalf("OutOfDate 保留错误: %v", yay["OutOfDate"])
	}
}

func TestT096ParseArchiveAcceptsRPCV5ObjectShape(t *testing.T) {
	payload := `{"version":5,"type":"multiinfo","results":[{"Name":"yay","Version":"12.0-1"}]}`
	idx, err := ParseArchive(gzipBytes(t, payload))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if idx["yay"]["Version"] != "12.0-1" {
		t.Fatalf("对象形状解析错误: %#v", idx["yay"])
	}
}

func TestT097ParseArchiveLargePayloadNoPipeDeadlock(t *testing.T) {
	entries := make([]map[string]any, 0, 2000)
	filler := strings.Repeat("x", 600)
	for i := 0; i < 2000; i++ {
		entries = append(entries, map[string]any{
			"Name":        fmt.Sprintf("pkg%d", i),
			"Version":     "1.0.0-1",
			"Description": filler,
		})
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("构造载荷失败: %v", err)
	}
	if len(raw) <= 1<<20 {
		t.Fatalf("测试载荷应大于 1MiB: %d", len(raw))
	}
	idx, err := ParseArchive(gzipBytes(t, string(raw)))
	if err != nil {
		t.Fatalf("大载荷解析失败: %v", err)
	}
	if _, ok := idx["pkg1999"]; !ok {
		t.Fatalf("大载荷缺少 pkg1999")
	}
}

func TestT098ParseArchiveRejectsAnubisHTML(t *testing.T) {
	html := "<!doctype html><html><body>Oh noes!</body></html>"
	if _, err := ParseArchive(gzipBytes(t, html)); err == nil || !strings.Contains(err.Error(), "反爬") {
		t.Fatalf("gzip HTML 应报反爬错误: %v", err)
	}
	if _, err := ParseArchive([]byte(html)); err == nil || !strings.Contains(err.Error(), "反爬") {
		t.Fatalf("裸 HTML 应报反爬错误: %v", err)
	}
}

func TestT099ParseArchiveRejectsEmptyResults(t *testing.T) {
	for _, payload := range []string{`{"version":5,"results":[]}`, `[]`} {
		if _, err := ParseArchive(gzipBytes(t, payload)); err == nil || !strings.Contains(err.Error(), "空基线") {
			t.Fatalf("空结果 %q 应报空基线错误: %v", payload, err)
		}
	}
}

func TestT100FilterByNamesKeepsOnlyRequestedPackages(t *testing.T) {
	idx := map[string]map[string]any{
		"yay":  {"Name": "yay"},
		"paru": {"Name": "paru"},
	}
	got := FilterByNames(idx, []string{"paru", "missing"})
	if len(got) != 1 || got[0]["Name"] != "paru" {
		t.Fatalf("过滤结果不匹配: %#v", got)
	}
}

func TestT101ParseArchiveRealSample(t *testing.T) {
	sample := os.Getenv("AUR_ARCHIVE_SAMPLE")
	if sample == "" {
		t.Skip("未设置 AUR_ARCHIVE_SAMPLE，跳过真实归档校验")
	}
	data, err := os.ReadFile(sample)
	if err != nil {
		t.Fatalf("读取真实归档失败: %v", err)
	}
	idx, err := ParseArchive(data)
	if err != nil {
		t.Fatalf("解析真实归档失败: %v", err)
	}
	if len(idx) <= 50000 {
		t.Fatalf("真实归档条目数应 > 50000: %d", len(idx))
	}
}

func TestT102T103ArchiveDownloadGuards(t *testing.T) {
	if ArchiveDownloadTimeout < 90*time.Second {
		t.Fatalf("T102 下载超时过短: %v", ArchiveDownloadTimeout)
	}
	if ArchiveDownloadRetries < 1 || ArchiveDownloadRetries > 3 {
		t.Fatalf("T103 重试次数越界: %d", ArchiveDownloadRetries)
	}
	if ArchiveRetryBackoff > 5*time.Second {
		t.Fatalf("T103 退避过长: %v", ArchiveRetryBackoff)
	}
}
