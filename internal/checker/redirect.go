// redirect.go 实现 HTTP 重定向检查器与重定向专用客户端单例。
package checker

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// MaxRedirects 最大重定向跟踪次数。
const MaxRedirects = 5

const redirectUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

func buildRedirectClient(insecure bool) *http.Client {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure},
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

var (
	redirectOnce         sync.Once
	redirectClient       *http.Client
	insecureRedirectOnce sync.Once
	insecureRedirect     *http.Client
)

// RedirectClient 返回不自动跟随重定向的浏览器 UA 客户端单例。
func RedirectClient() *http.Client {
	redirectOnce.Do(func() { redirectClient = buildRedirectClient(false) })
	return redirectClient
}

// InsecureRedirectClient 返回不校验证书的兜底客户端单例。
func InsecureRedirectClient() *http.Client {
	insecureRedirectOnce.Do(func() { insecureRedirect = buildRedirectClient(true) })
	return insecureRedirect
}

// RedirectChecker 跟踪 HTTP 重定向并从最终 URL/Content-Disposition 提取版本。
type RedirectChecker struct{}

// Name 返回检查器名称。
func (RedirectChecker) Name() string { return "redirect" }

func extractRedirectVersion(text string, regex *string) *string {
	if regex != nil {
		if v := ExtractVersionWithRegex(text, *regex); v != nil {
			return v
		}
	}
	return ExtractVersionFromURL(text)
}

func responseIsBinary(resp *http.Response) bool {
	ct := resp.Header.Get("Content-Type")
	prefixes := []string{
		"application/octet-stream", "application/x-debian-package", "application/vnd.debian.binary-package",
		"application/x-redhat-package-manager", "application/vnd.appimage", "application/zip",
		"application/x-zip-compressed", "application/gzip", "application/x-gzip", "application/x-xz",
		"application/x-tar", "application/x-7z-compressed", "application/x-rar-compressed",
		"application/x-msdownload", "application/x-apple-diskimage", "application/vnd.microsoft.portable-executable",
		"application/x-executable", "application/x-rpm", "application/pdf", "image/", "video/", "audio/",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(ct, p) {
			return true
		}
	}
	return false
}

// Check 跟踪重定向并提取版本。
func (RedirectChecker) Check(ctx context.Context, _ *http.Client, upstreamURL, pkgname string, regex *string, _ CheckOptions) (*CheckResult, error) {
	if upstreamURL == "" {
		return &CheckResult{}, nil
	}
	client := RedirectClient()
	currentURL := upstreamURL
	var version *string
	visited := map[string]bool{}

	for i := 0; i < MaxRedirects; i++ {
		if visited[currentURL] {
			break
		}
		visited[currentURL] = true
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, currentURL, nil)
		if err != nil {
			break
		}
		req.Header.Set("User-Agent", redirectUA)
		req.Header.Set("Referer", currentURL)
		resp, err := client.Do(req)
		if err != nil {
			req2, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, currentURL, nil)
			if reqErr != nil {
				return nil, err
			}
			req2.Header.Set("User-Agent", redirectUA)
			req2.Header.Set("Referer", currentURL)
			resp, err = InsecureRedirectClient().Do(req2)
			if err != nil {
				return nil, err
			}
		}

		if loc := resp.Header.Get("Location"); loc != "" {
			resp.Body.Close()
			currentURL = ResolveURL(currentURL, loc)
			if version == nil {
				version = extractRedirectVersion(currentURL, regex)
				if version != nil {
					break
				}
			}
			continue
		}

		cd := resp.Header.Get("Content-Disposition")
		var cdVersion *string
		if cd != "" {
			cdVersion = extractRedirectVersion(PercentDecode(cd), regex)
		}
		urlVersion := extractRedirectVersion(currentURL, regex)
		fromCD := cdVersion != nil
		if version == nil {
			if cdVersion != nil {
				version = cdVersion
			} else {
				version = urlVersion
			}
		}

		needBody := !responseIsBinary(resp) && (version == nil || !fromCD)
		if !needBody {
			resp.Body.Close()
			break
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		resp.Body.Close()
		if readErr != nil {
			break
		}
		text := string(body)

		if u := ExtractMetaRefresh(text); u != nil {
			currentURL = ResolveURL(currentURL, *u)
			if version == nil {
				version = extractRedirectVersion(currentURL, regex)
				if version != nil {
					break
				}
			}
			continue
		}
		if u := ExtractJSRedirect(text); u != nil {
			currentURL = ResolveURL(currentURL, *u)
			if version == nil {
				version = extractRedirectVersion(currentURL, regex)
				if version != nil {
					break
				}
			}
			continue
		}
		if version == nil {
			if v := ExtractVersionFromScripts(ctx, client, currentURL, text, regex); v != nil {
				version = v
			}
		}
		break
	}
	return FinishCheck(pkgname, version, nil, []string{}, MissingWarnURL, upstreamURL), nil
}
