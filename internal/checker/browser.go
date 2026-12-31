// browser.go 实现浏览器（JS 渲染）检查器与 HTML→文本转换。
package checker

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
)

var (
	reHTMLScript = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	reHTMLStyle  = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	reHTMLBr     = regexp.MustCompile(`(?i)<br\s*/?>`)
	reHTMLBlock  = regexp.MustCompile(`(?i)</(p|div|li|tr|th|td|h[1-6]|section|article|header|footer)>`)
	reHTMLTag    = regexp.MustCompile(`<[^>]*>`)
)

// HTMLToText 去 script/style 与标签；内联标签不插空格，块级结束插换行。
func HTMLToText(html string) string {
	s := reHTMLScript.ReplaceAllString(html, " ")
	s = reHTMLStyle.ReplaceAllString(s, " ")
	s = reHTMLBr.ReplaceAllString(s, "\n")
	s = reHTMLBlock.ReplaceAllString(s, "\n")
	return reHTMLTag.ReplaceAllString(s, "")
}

// ValidateUpstreamURL 仅接受 http:// 或 https:// 开头的上游 URL。
func ValidateUpstreamURL(u string) error {
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return nil
	}
	return apperr.Newf(apperr.CodeVersionCheckError, "上游 URL 必须以 http:// 或 https:// 开头: %s", u)
}

// BrowserChecker 通过本机 Chromium/Chrome headless 渲染页面后提取版本。
type BrowserChecker struct{}

// Name 返回检查器名称。
func (BrowserChecker) Name() string { return "browser" }

func findBrowser() string {
	absolute := []string{
		"/usr/bin/chromium", "/usr/bin/chromium-browser", "/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable", "/usr/bin/chrome", "/snap/bin/chromium",
	}
	for _, p := range absolute {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	names := []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome", "brave", "microsoft-edge"}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		for _, name := range names {
			full := filepath.Join(dir, name)
			if st, err := os.Stat(full); err == nil && !st.IsDir() {
				return full
			}
		}
	}
	return ""
}

// Check 渲染页面并提取版本。
func (BrowserChecker) Check(ctx context.Context, _ *http.Client, upstreamURL, pkgname string, regex *string, _ CheckOptions) (*CheckResult, error) {
	if upstreamURL == "" {
		return &CheckResult{}, nil
	}
	browser := findBrowser()
	if browser == "" {
		return nil, apperr.New(apperr.CodeVersionCheckError, "未找到本机浏览器（chromium / chrome）。浏览器(JS渲染)检查器需要本机已安装 Chromium 或 Google Chrome，请先安装后再使用。")
	}
	if err := ValidateUpstreamURL(upstreamURL); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, browser, "--headless", "--disable-gpu", "--disable-dev-shm-usage", "--dump-dom", "--", upstreamURL)
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return nil, apperr.Newf(apperr.CodeVersionCheckError, "浏览器检查 %s 超时（60 秒）", pkgname)
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return &CheckResult{}, nil
		}
		return nil, apperr.Newf(apperr.CodeVersionCheckError, "启动浏览器失败: %v", err)
	}
	text := HTMLToText(string(out))
	var raw *string
	if regex != nil {
		raw = ExtractVersionWithRegex(text, *regex)
		if raw == nil {
			raw = ExtractVersionFromHTML(text)
		}
	} else {
		raw = ExtractVersionFromHTML(text)
	}
	var version *string
	if raw != nil {
		v := NormalizeExtractedVersion(*raw)
		version = &v
	}
	return FinishCheck(pkgname, version, nil, []string{}, MissingDebug, upstreamURL), nil
}
