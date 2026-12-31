// redirect_parse.go 实现重定向链 URL 解析、meta/JS 重定向提取、百分号解码与脚本扫描（T080–T081）。
package checker

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	maxScriptFetch = 12
	maxScriptBytes = 16 * 1024 * 1024
)

var (
	reMetaRefresh = regexp.MustCompile(`(?is)<meta[^>]*http-equiv[^>]*refresh[^>]*content\s*=\s*["']\s*\d+\s*;\s*url\s*=\s*['"]?\s*([^'">\s]+)`)
	reJSRedir1    = regexp.MustCompile(`(?i)(?:window\.)?location(?:\.href|\.replace|\.assign)?\s*=\s*["']([^"']+)["']`)
	reJSRedir2    = regexp.MustCompile(`(?i)window\.location\.replace\(\s*["']([^"']+)["']\s*\)`)
	reScriptSrc   = regexp.MustCompile(`(?i)<script[^>]*\ssrc\s*=\s*["']([^"']+)["']`)
)

// ResolveURL 将绝对/协议相对/相对目标解析为完整 URL。
func ResolveURL(base, target string) string {
	target = strings.TrimSpace(target)
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		return target
	}
	if strings.HasPrefix(target, "//") {
		return "https:" + target
	}
	bu, err := url.Parse(base)
	if err != nil {
		return target
	}
	tu, err := url.Parse(target)
	if err != nil {
		return target
	}
	return bu.ResolveReference(tu).String()
}

// ExtractMetaRefresh 解析 <meta http-equiv="refresh"> 的 url。
func ExtractMetaRefresh(html string) *string {
	m := reMetaRefresh.FindStringSubmatch(html)
	if m == nil {
		return nil
	}
	v := strings.TrimSpace(m[1])
	return &v
}

// ExtractJSRedirect 解析内联 JS 字面 URL 重定向。
func ExtractJSRedirect(html string) *string {
	for _, re := range []*regexp.Regexp{reJSRedir1, reJSRedir2} {
		if m := re.FindStringSubmatch(html); m != nil {
			u := strings.TrimSpace(m[1])
			if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
				return &u
			}
		}
	}
	return nil
}

// PercentDecode 解码 %XX，非法或截断序列原样保留。
func PercentDecode(s string) string {
	var out []byte
	for i := 0; i < len(s); {
		if s[i] == '%' && i+2 < len(s) {
			h1, ok1 := hexVal(s[i+1])
			h2, ok2 := hexVal(s[i+2])
			if ok1 && ok2 {
				out = append(out, h1<<4|h2)
				i += 3
				continue
			}
		}
		out = append(out, s[i])
		i++
	}
	return strings.ToValidUTF8(string(out), "\uFFFD")
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// ExtractVersionFromScripts 抓取页面引用的 JS 产物并对合并文本套用版本正则。
func ExtractVersionFromScripts(ctx context.Context, client *http.Client, pageURL, html string, regexStr *string) *string {
	if regexStr == nil {
		return nil
	}
	re, err := regexp.Compile(*regexStr)
	if err != nil {
		return nil
	}
	var combined strings.Builder
	seen := map[string]bool{}
	totalBytes := 0
	count := 0
	for _, m := range reScriptSrc.FindAllStringSubmatch(html, -1) {
		if count >= maxScriptFetch || totalBytes >= maxScriptBytes {
			break
		}
		src := m[1]
		abs := src
		if !strings.HasPrefix(src, "http://") && !strings.HasPrefix(src, "https://") {
			abs = ResolveURL(pageURL, src)
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		count++
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, abs, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "my-aur-helper/0.1")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, int64(maxScriptBytes)))
		resp.Body.Close()
		if readErr != nil {
			continue
		}
		text := string(body)
		combined.WriteString(text)
		combined.WriteByte('\n')
		totalBytes += len(text)
		if m := re.FindStringSubmatch(combined.String()); m != nil && len(m) > 1 {
			return Ptr(m[1])
		}
	}
	return nil
}
