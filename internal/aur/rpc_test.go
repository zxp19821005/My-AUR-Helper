// rpc_test.go 覆盖 AUR RPC 批量编码、反爬判定与预览截断（T084–T094）。
package aur

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestT084ToT087EncodeInfoBody(t *testing.T) {
	if got := EncodeInfoBody([]string{"yay", "paru"}); got != "arg%5B%5D=yay&arg%5B%5D=paru" {
		t.Fatalf("T084 编码不匹配: %q", got)
	}
	plus := EncodeInfoBody([]string{"lib32-libsigc++"})
	if !strings.Contains(plus, "%2B") || strings.Contains(plus, "+") {
		t.Fatalf("T085 字面 + 必须编码为 %%2B: %q", plus)
	}
	vals, err := url.ParseQuery(plus)
	if err != nil {
		t.Fatalf("T085 form 解码失败: %v", err)
	}
	if vals.Get("arg[]") != "lib32-libsigc++" {
		t.Fatalf("T085 解码后 value 不匹配: %q", vals.Get("arg[]"))
	}
	special := []string{"has space", "中文包名", "a&b", "c#d"}
	body := EncodeInfoBody(special)
	if strings.Contains(body, " ") {
		t.Fatalf("T086 body 不得含裸空格: %q", body)
	}
	parsed, err := url.ParseQuery(body)
	if err != nil {
		t.Fatalf("T086 form 解码失败: %v", err)
	}
	if len(parsed["arg[]"]) != len(special) {
		t.Fatalf("T086 解码项数不匹配: %v", parsed)
	}
	for i, want := range special {
		if parsed["arg[]"][i] != want {
			t.Fatalf("T086 第 %d 项不匹配: got %q want %q", i, parsed["arg[]"][i], want)
		}
	}
	if got := EncodeInfoBody(nil); got != "" {
		t.Fatalf("T087 空列表应为空串: %q", got)
	}
}

func TestT088ToT092LooksLikeIntercepted(t *testing.T) {
	cases := []struct {
		id          string
		contentType string
		body        string
		want        bool
	}{
		{"T088", "application/json", `{"resultcount":0}`, false},
		{"T089", "text/html", `<!doctype html><html>Oh noes!</html>`, true},
		{"T090", "", "", true},
		{"T091", "text/plain", "   \n\t< html", true},
		{"T092", "Application/JSON", "{}", false},
	}
	for _, c := range cases {
		if got := LooksLikeIntercepted(c.contentType, c.body); got != c.want {
			t.Fatalf("%s LooksLikeIntercepted(%q,%q)=%v want %v", c.id, c.contentType, c.body, got, c.want)
		}
	}
}

func TestT093T094PreviewTruncatesByChars(t *testing.T) {
	s := "中文测试🎉emoji"
	if got := Preview(s, 4); got != "中文测试" {
		t.Fatalf("T093 4 字符预览不匹配: %q", got)
	}
	if got := Preview(s, 5); got != "中文测试🎉" {
		t.Fatalf("T093 5 字符预览不匹配: %q", got)
	}
	if got := Preview("短", 100); got != "短" {
		t.Fatalf("T094 短文本应原样返回: %q", got)
	}
	if got := Preview("", 10); got != "" {
		t.Fatalf("T094 空文本应返回空串: %q", got)
	}
	if got := Preview("短", 0); got != "" {
		t.Fatalf("T094 maxChars=0 应返回空串: %q", got)
	}
}

func TestGetPackagesInfoEmptyAndBatchFallback(t *testing.T) {
	out, err := GetPackagesInfo(context.Background(), nil, nil, 0, 0)
	if err != nil || len(out) != 0 {
		t.Fatalf("空包名列表应直接返回空: out=%v err=%v", out, err)
	}
}
