// rpc.go 实现 AUR RPC v5 批量查询、反爬判定、响应预览与维护者包查询（T084–T094）。
package aur

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
)

// RPCURL 是 AUR RPC v5 根地址。
const RPCURL = "https://aur.archlinux.org/rpc/v5"

// AurPackageData 是 AUR 包基础数据。
type AurPackageData struct {
	Pkgname      string
	Pkgdesc      *string
	Version      *string
	URL          *string
	License      *string
	Depends      []string
	MakeDepends  []string
	OptDepends   []string
	OutOfDate    *bool
	LastModified *int64
}

// EncodeInfoBody 将包名列表编码为 arg%5B%5D=... 的 form body。
func EncodeInfoBody(chunk []string) string {
	parts := make([]string, 0, len(chunk))
	for _, name := range chunk {
		parts = append(parts, "arg%5B%5D="+url.QueryEscape(name))
	}
	return strings.Join(parts, "&")
}

// LooksLikeIntercepted 判断响应是否被反爬中间件拦截。
func LooksLikeIntercepted(contentType, text string) bool {
	ctJSON := strings.Contains(strings.ToLower(contentType), "json")
	bodyHTML := strings.HasPrefix(strings.TrimLeft(text, " \t\r\n"), "<")
	return !ctJSON || bodyHTML
}

// Preview 按 Unicode 字符截断文本用于日志。
func Preview(text string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}
	return string(runes[:maxChars])
}

// GetPackagesInfo 批量获取多个包的 AUR 信息，批次失败不重试。
func GetPackagesInfo(ctx context.Context, client *http.Client, pkgnames []string, batchSize int, batchIntervalSecs int) ([]map[string]any, error) {
	if len(pkgnames) == 0 {
		return []map[string]any{}, nil
	}
	if client == nil {
		client = httpclient.Shared()
	}
	if batchSize < 1 {
		batchSize = 1
	}
	var all []map[string]any
	for i := 0; i < len(pkgnames); i += batchSize {
		if i > 0 && batchIntervalSecs > 0 {
			select {
			case <-ctx.Done():
				return all, nil
			case <-sleepCtx(ctx, batchIntervalSecs):
			}
		}
		end := i + batchSize
		if end > len(pkgnames) {
			end = len(pkgnames)
		}
		body := EncodeInfoBody(pkgnames[i:end])
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, RPCURL+"/info", strings.NewReader(body))
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		raw, readErr := io.ReadAll(resp.Body)
		ct := resp.Header.Get("Content-Type")
		resp.Body.Close()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		text := string(raw)
		if LooksLikeIntercepted(ct, text) {
			continue
		}
		var data map[string]any
		if err := json.Unmarshal(raw, &data); err != nil {
			continue
		}
		if errStr, ok := data["error"].(string); ok && errStr != "" {
			continue
		}
		if results, ok := data["results"].([]any); ok {
			for _, r := range results {
				if m, ok := r.(map[string]any); ok {
					all = append(all, m)
				}
			}
		}
	}
	return all, nil
}

func sleepCtx(ctx context.Context, secs int) <-chan struct{} {
	ch := make(chan struct{})
	go func() {
		timer := time.NewTimer(time.Duration(secs) * time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		close(ch)
	}()
	return ch
}

// FetchPackagesByUser 按维护者用户名拉取其维护/共同维护的全部包名。
func FetchPackagesByUser(ctx context.Context, client *http.Client, username string) ([]AurPackageData, error) {
	if client == nil {
		client = httpclient.Shared()
	}
	var all []AurPackageData
	seen := map[string]bool{}
	succeeded := 0
	for _, byField := range []string{"maintainer", "comaintainers"} {
		u := RPCURL + "/search/" + url.PathEscape(username) + "?by=" + byField
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		raw, readErr := io.ReadAll(resp.Body)
		ct := resp.Header.Get("Content-Type")
		resp.Body.Close()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || LooksLikeIntercepted(ct, string(raw)) {
			continue
		}
		var data map[string]any
		if json.Unmarshal(raw, &data) != nil {
			continue
		}
		if e, ok := data["error"].(string); ok && e != "" {
			continue
		}
		results, ok := data["results"].([]any)
		if !ok {
			continue
		}
		succeeded++
		for _, item := range results {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name, _ := m["Name"].(string)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			all = append(all, parseSearchItem(name, m))
		}
	}
	if succeeded == 0 {
		return nil, apperr.New(apperr.CodeNetworkError, "AUR search 请求全部失败（可能被反爬拦截或网络异常），请检查 User-Agent 与网络/代理")
	}
	return all, nil
}

func parseSearchItem(name string, m map[string]any) AurPackageData {
	d := AurPackageData{Pkgname: name}
	if s, ok := m["Description"].(string); ok {
		d.Pkgdesc = &s
	}
	if s, ok := m["Version"].(string); ok {
		d.Version = &s
	}
	if s, ok := m["URL"].(string); ok {
		d.URL = &s
	}
	if v, ok := m["OutOfDate"]; ok && v != nil {
		if n, ok := toInt64(v); ok {
			b := n != 0
			d.OutOfDate = &b
		}
	}
	if n, ok := toInt64(m["LastModified"]); ok {
		d.LastModified = &n
	}
	return d
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

// SearchPackages 模糊搜索 AUR 包。
func SearchPackages(ctx context.Context, client *http.Client, keyword string) ([]map[string]any, error) {
	if client == nil {
		client = httpclient.Shared()
	}
	u := RPCURL + "/search/?search=" + url.QueryEscape(keyword) + "&type=info"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	if n, ok := toInt64(data["resultcount"]); !ok || n <= 0 {
		return []map[string]any{}, nil
	}
	results, _ := data["results"].([]any)
	out := make([]map[string]any, 0, len(results))
	for _, r := range results {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// GetPackageInfo 获取单个包的 AUR JSON 信息。
func GetPackageInfo(ctx context.Context, client *http.Client, pkgname string) (map[string]any, error) {
	if client == nil {
		client = httpclient.Shared()
	}
	u := RPCURL + "/info/" + url.PathEscape(pkgname)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	if n, ok := toInt64(data["resultcount"]); !ok || n <= 0 {
		return nil, nil
	}
	results, _ := data["results"].([]any)
	if len(results) == 0 {
		return nil, nil
	}
	m, _ := results[0].(map[string]any)
	return m, nil
}
