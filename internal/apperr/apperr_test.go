// apperr_test.go 验证统一错误类型序列化形状、可重试判定与中文前缀。
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestErrorSerializationAndRetryable(t *testing.T) {
	e := Newf(CodeNetworkTimeout, "等待 %d 秒", 30)
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"type":"NETWORK_TIMEOUT","message":"等待 30 秒"}` {
		t.Fatalf("序列化形状异常: %s", b)
	}
	if !e.IsRetryable() {
		t.Error("NETWORK_TIMEOUT 应可重试")
	}
	if !New(CodeNetworkConnect, "x").IsRetryable() {
		t.Error("NETWORK_CONNECT 应可重试")
	}
	for _, c := range []Code{CodeNetworkError, CodeParseError, CodeInvalidInput, CodeUnknown} {
		if New(c, "x").IsRetryable() {
			t.Errorf("%s 不应可重试", c)
		}
	}
	if e.Error() != "网络请求超时: 等待 30 秒" {
		t.Errorf("Error() = %q", e.Error())
	}
}

func TestAsAndCodeOf(t *testing.T) {
	wrapped := fmt.Errorf("wrap: %w", New(CodeDatabaseLocked, "busy"))
	ae, ok := As(wrapped)
	if !ok || ae.Type != CodeDatabaseLocked {
		t.Fatalf("As 提取失败: %v %v", ae, ok)
	}
	if CodeOf(wrapped) != CodeDatabaseLocked {
		t.Errorf("CodeOf = %s", CodeOf(wrapped))
	}
	if CodeOf(errors.New("plain")) != CodeUnknown {
		t.Error("普通 error 应视为 UNKNOWN")
	}
	if CodeOf(nil) != "" {
		t.Error("nil 应返回空字符串")
	}
	if _, ok := As(errors.New("plain")); ok {
		t.Error("普通 error 不应被识别为 *Error")
	}
}

func TestPrefixes(t *testing.T) {
	cases := map[Code]string{
		CodeDatabaseNotFound:  "数据库文件不存在: ",
		CodeDatabaseCorrupted: "数据库文件格式错误: ",
		CodeNetworkConnect:    "网络连接失败: ",
		CodeFilePermission:    "文件权限不足: ",
		CodePackageNotFound:   "软件包不存在: ",
		CodeVersionCheckError: "版本检查失败: ",
		CodeInvalidInput:      "输入无效: ",
		CodeUnknown:           "",
	}
	for c, want := range cases {
		if got := Prefix(c); got != want {
			t.Errorf("Prefix(%s) = %q, want %q", c, got, want)
		}
	}
}
