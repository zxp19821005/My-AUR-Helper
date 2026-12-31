// http_checker.go 实现 HTTP 页面解析检查器（带指数退避重试）。
package checker

import (
	"context"
	"io"
	"net/http"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
)

// HttpChecker 通过 GET 上游页面提取版本。
type HttpChecker struct{}

// Name 返回检查器名称。
func (HttpChecker) Name() string { return "http" }

// Check 请求页面并提取版本，重试耗尽返回空结果。
func (HttpChecker) Check(ctx context.Context, client *http.Client, upstreamURL, pkgname string, regex *string, _ CheckOptions) (*CheckResult, error) {
	if upstreamURL == "" {
		return &CheckResult{}, nil
	}
	if client == nil {
		client = httpclient.Shared()
	}
	var body string
	err := httpclient.Retry(ctx, httpclient.DefaultMaxRetries, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstreamURL, nil)
		if err != nil {
			return apperr.New(apperr.CodeInvalidInput, err.Error())
		}
		req.Header.Set("User-Agent", "my-aur-helper/0.1")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return apperr.Newf(apperr.CodeNetworkError, "HTTP %d for %s", resp.StatusCode, upstreamURL)
		}
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		body = string(b)
		return nil
	})
	if err != nil {
		return &CheckResult{}, nil
	}
	var raw *string
	if regex != nil {
		raw = ExtractVersionWithRegex(body, *regex)
		if raw == nil {
			raw = ExtractVersionFromHTML(body)
		}
	} else {
		raw = ExtractVersionFromHTML(body)
	}
	if raw == nil {
		raw = ExtractVersionFromURL(upstreamURL)
	}
	var version *string
	if raw != nil {
		v := NormalizeExtractedVersion(*raw)
		version = &v
	}
	return FinishCheck(pkgname, version, nil, []string{}, MissingDebug, upstreamURL), nil
}
