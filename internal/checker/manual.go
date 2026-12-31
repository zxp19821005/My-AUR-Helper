// manual.go 实现手动检查器（不发起网络请求）。
package checker

import "context"
import "net/http"

// ManualChecker 不执行网络请求，直接返回空结果。
type ManualChecker struct{}

// Name 返回检查器名称。
func (ManualChecker) Name() string { return "manual" }

// Check 返回空结果。
func (ManualChecker) Check(context.Context, *http.Client, string, string, *string, CheckOptions) (*CheckResult, error) {
	return &CheckResult{}, nil
}
