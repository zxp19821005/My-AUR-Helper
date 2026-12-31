// test.go 实现代理延迟测试 URL 拼接、主机提取与单次测试。
package proxy

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// TestTimeout 单次代理测试超时。
const TestTimeout = 10 * time.Second

// MaxTestConcurrency 批量测试并发上限。
const MaxTestConcurrency = 8

// ExtractHost 从任意代理 URL 提取主机名。
func ExtractHost(url string) string {
	s := strings.ReplaceAll(url, "ssh://", "")
	s = strings.ReplaceAll(s, "http://", "")
	s = strings.ReplaceAll(s, "https://", "")
	if at := strings.LastIndex(s, "@"); at >= 0 {
		s = s[at+1:]
	}
	if slash := strings.Index(s, "/"); slash >= 0 {
		s = s[:slash]
	}
	if colon := strings.Index(s, ":"); colon >= 0 {
		s = s[:colon]
	}
	return s
}

// MaskURL 脱敏日志 URL（剥离协议头与 userinfo）。
func MaskURL(url string) string {
	if i := strings.Index(url, "://"); i >= 0 {
		rest := url[i+3:]
		if j := strings.Index(rest, "/"); j >= 0 {
			return ExtractHost(rest[:j]) + rest[j:]
		}
		return ExtractHost(rest)
	}
	return ExtractHost(url)
}

// BuildTestURL 拼接代理测试 URL（按 strip 约定保留或去除目标协议头）。
func BuildTestURL(proxyURL, target string, stripTargetProtocol bool) (string, error) {
	base, _ := NormalizeProxyURL(proxyURL)
	target = strings.TrimSpace(target)
	if target == "" {
		return "", apperr.New(apperr.CodeNetworkError, "测试目标地址为空，无法拼接代理测试 URL")
	}
	target = strings.TrimLeft(target, "/")
	if stripTargetProtocol {
		target = strings.Replace(target, "https://", "", 1)
		target = strings.Replace(target, "http://", "", 1)
	}
	return base + "/" + target, nil
}

// TestProxyByType 按代理类型发起 HEAD 探测并返回延迟毫秒数。
func TestProxyByType(ctx context.Context, proxyID int64, proxyName, proxyURL string, proxyType model.ProxyType, testURL string, strip bool) (int64, error) {
	client := &http.Client{Timeout: TestTimeout}
	var full string
	var err error
	switch proxyType {
	case model.ProxyDownload:
		target := testURL
		if target == "" {
			target = "https://github.com/zxp19821005/My_AUR_Files/releases/latest/download/README.md"
		}
		full, err = BuildTestURL(proxyURL, target, strip)
	case model.ProxyClone:
		target := testURL
		if target == "" {
			target = "https://github.com/zxp19821005/My_AUR_Files.git"
		}
		full, err = BuildTestURL(proxyURL, target, strip)
	case model.ProxyRaw:
		target := testURL
		if target == "" {
			target = "https://raw.githubusercontent.com/zxp19821005/My_AUR_Files/main/README.md"
		}
		full, err = BuildTestURL(proxyURL, target, strip)
	case model.ProxySSH:
		base, _ := NormalizeProxyURL(proxyURL)
		full = "https://" + ExtractHost(base)
	default:
		full, err = BuildTestURL(proxyURL, testURL, strip)
	}
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, full, nil)
	if err != nil {
		return 0, apperr.New(apperr.CodeNetworkError, err.Error())
	}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		if ctx.Err() != nil {
			return 0, apperr.New(apperr.CodeNetworkTimeout, ctx.Err().Error())
		}
		return 0, apperr.New(apperr.CodeNetworkError, err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, apperr.Newf(apperr.CodeNetworkError, "代理测试失败，状态码: %d", resp.StatusCode)
	}
	_ = proxyID
	_ = proxyName
	return latency, nil
}
