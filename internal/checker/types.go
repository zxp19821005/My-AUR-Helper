// types.go 定义版本检查器统一接口、选项与结果结构。
package checker

import (
	"context"
	"net/http"
)

// CheckOptions 控制检查选项。
type CheckOptions struct {
	CheckTestVersions bool
	CheckBinaryFiles  bool
}

// CheckResult 是检查结果。
type CheckResult struct {
	Version       *string
	License       *string
	LanguageNames []string
}

// VersionChecker 是所有具体检查器的统一接口。
type VersionChecker interface {
	Name() string
	Check(ctx context.Context, client *http.Client, upstreamURL, pkgname string, regex *string, opt CheckOptions) (*CheckResult, error)
}

// Ptr 返回字符串指针的便捷函数。
func Ptr(s string) *string { return &s }
