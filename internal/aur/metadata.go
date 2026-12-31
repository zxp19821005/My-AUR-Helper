// metadata.go 实现 AUR 元数据归档下载、解析、进程内缓存与智能降级查询（T095–T103）。
package aur

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
)

// ArchiveURL 是 AUR 全量元数据归档地址。
const ArchiveURL = "https://aur.archlinux.org/packages-meta-ext-v1.json.gz"

// 归档下载与重试参数（T102–T103 护栏）。
const (
	ArchiveDownloadTimeout = 120 * time.Second
	ArchiveDownloadRetries = 2
	ArchiveRetryBackoff    = 1 * time.Second
	archiveConnectTimeout  = 15 * time.Second
	archiveCacheTTL        = 300 * time.Second
)

var keptFields = []string{
	"Name", "Version", "Description", "URL", "LastModified", "License", "Depends",
	"MakeDepends", "OptDepends", "OutOfDate", "PackageBase", "Maintainer",
}

// truncateRunes 按字符截断。
func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// ParseArchive 解压 gzip 元数据归档并构建 pkgname -> 精简条目 索引。
func ParseArchive(data []byte) (map[string]map[string]any, error) {
	head := truncateRunes(string(data[:min(len(data), 256)]), 200)
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		if strings.HasPrefix(strings.TrimLeft(head, " \t\r\n"), "<") {
			return nil, apperr.Newf(apperr.CodeNetworkError, "AUR 元数据归档疑似被反爬中间件拦截（返回 HTML 而非 gzip）：%s", head)
		}
		return nil, apperr.Newf(apperr.CodeParseError, "gzip 解压失败: %v", err)
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		if strings.HasPrefix(strings.TrimLeft(head, " \t\r\n"), "<") {
			return nil, apperr.Newf(apperr.CodeNetworkError, "AUR 元数据归档疑似被反爬中间件拦截（返回 HTML 而非 gzip）：%s", head)
		}
		return nil, apperr.Newf(apperr.CodeParseError, "gzip 解压失败: %v", err)
	}
	text := string(raw)
	if strings.HasPrefix(strings.TrimLeft(text, " \t\r\n"), "<") {
		return nil, apperr.Newf(apperr.CodeNetworkError, "AUR 元数据归档疑似被反爬中间件拦截（返回 HTML）：%s", truncateRunes(text, 200))
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, apperr.Newf(apperr.CodeParseError, "AUR 元数据归档 JSON 解析失败: %v", err)
	}
	var results []any
	switch v := parsed.(type) {
	case []any:
		results = v
	case map[string]any:
		arr, ok := v["results"].([]any)
		if !ok {
			return nil, apperr.New(apperr.CodeParseError, "AUR 元数据归档缺少 results 数组")
		}
		results = arr
	default:
		return nil, apperr.New(apperr.CodeParseError, "AUR 元数据归档顶层既不是数组也不是对象")
	}
	if len(results) == 0 {
		return nil, apperr.New(apperr.CodeParseError, "AUR 元数据归档 results 为空，拒绝建立空基线")
	}
	index := make(map[string]map[string]any, len(results))
	for _, item := range results {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["Name"].(string)
		if name == "" {
			continue
		}
		slim := make(map[string]any, len(keptFields))
		for _, key := range keptFields {
			if val, exists := m[key]; exists {
				slim[key] = val
			}
		}
		index[name] = slim
	}
	return index, nil
}

// FilterByNames 按请求顺序从索引取出条目。
func FilterByNames(index map[string]map[string]any, pkgnames []string) []map[string]any {
	out := make([]map[string]any, 0, len(pkgnames))
	for _, name := range pkgnames {
		if e, ok := index[name]; ok {
			out = append(out, e)
		}
	}
	return out
}

// BuildIndex 从 results 数组构建精简索引。
func BuildIndex(results []map[string]any) map[string]map[string]any {
	index := make(map[string]map[string]any, len(results))
	for _, m := range results {
		name, _ := m["Name"].(string)
		if name == "" {
			continue
		}
		slim := make(map[string]any, len(keptFields))
		for _, key := range keptFields {
			if val, exists := m[key]; exists {
				slim[key] = val
			}
		}
		index[name] = slim
	}
	return index
}

// archiveCache 进程内归档索引缓存。
type archiveCacheEntry struct {
	index        map[string]map[string]any
	fetchedAt    time.Time
	etag         string
	lastModified string
}

var (
	archiveMu    sync.Mutex
	archiveCache *archiveCacheEntry
)

func readFreshArchiveCache() map[string]map[string]any {
	archiveMu.Lock()
	defer archiveMu.Unlock()
	if archiveCache != nil && time.Since(archiveCache.fetchedAt) < archiveCacheTTL {
		return archiveCache.index
	}
	return nil
}

func readArchiveValidators() (string, string) {
	archiveMu.Lock()
	defer archiveMu.Unlock()
	if archiveCache != nil {
		return archiveCache.etag, archiveCache.lastModified
	}
	return "", ""
}

func touchArchiveCache() map[string]map[string]any {
	archiveMu.Lock()
	defer archiveMu.Unlock()
	if archiveCache == nil {
		return nil
	}
	archiveCache.fetchedAt = time.Now()
	return archiveCache.index
}

func writeArchiveCache(index map[string]map[string]any, etag, lastModified string) {
	archiveMu.Lock()
	defer archiveMu.Unlock()
	archiveCache = &archiveCacheEntry{index: index, fetchedAt: time.Now(), etag: etag, lastModified: lastModified}
}

// ResetArchiveCacheForTest 清空进程内归档缓存（测试辅助）。
func ResetArchiveCacheForTest() {
	archiveMu.Lock()
	archiveCache = nil
	archiveMu.Unlock()
}

// archiveFetchResult 表示一次归档下载结果。
type archiveFetchResult struct {
	notModified bool
	bytes       []byte
	etag        string
	lastMod     string
}

func downloadArchiveWithRetry(ctx context.Context) (*archiveFetchResult, error) {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		TLSHandshakeTimeout:   archiveConnectTimeout,
		ResponseHeaderTimeout: ArchiveDownloadTimeout,
	}
	client := &http.Client{Timeout: ArchiveDownloadTimeout, Transport: tr}
	etag, lastMod := readArchiveValidators()
	var lastErr error
	for attempt := 1; attempt <= ArchiveDownloadRetries+1; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ArchiveURL, nil)
		if err != nil {
			return nil, apperr.New(apperr.CodeInvalidInput, err.Error())
		}
		req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		if lastMod != "" {
			req.Header.Set("If-Modified-Since", lastMod)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			if attempt > ArchiveDownloadRetries {
				return nil, apperr.Newf(apperr.CodeNetworkError, "归档下载失败（已重试 %d 次）: %v", ArchiveDownloadRetries, err)
			}
			time.Sleep(ArchiveRetryBackoff)
			continue
		}
		if resp.StatusCode == http.StatusNotModified {
			resp.Body.Close()
			return &archiveFetchResult{notModified: true}, nil
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, apperr.Newf(apperr.CodeNetworkError, "AUR 元数据归档请求失败: HTTP %d", resp.StatusCode)
		}
		body, readErr := io.ReadAll(resp.Body)
		respEtag := resp.Header.Get("ETag")
		respLM := resp.Header.Get("Last-Modified")
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			if attempt > ArchiveDownloadRetries {
				return nil, apperr.Newf(apperr.CodeNetworkError, "归档响应体读取失败（已重试 %d 次）: %v", ArchiveDownloadRetries, readErr)
			}
			time.Sleep(ArchiveRetryBackoff)
			continue
		}
		return &archiveFetchResult{bytes: body, etag: respEtag, lastMod: respLM}, nil
	}
	return nil, apperr.Newf(apperr.CodeNetworkError, "归档下载失败: %v", lastErr)
}

// GetPackagesFromArchive 从元数据归档按包名取完整信息（带 TTL 缓存与 304 复用）。
func GetPackagesFromArchive(ctx context.Context, client *http.Client, pkgnames []string) ([]map[string]any, error) {
	if len(pkgnames) == 0 {
		return []map[string]any{}, nil
	}
	if idx := readFreshArchiveCache(); idx != nil {
		return FilterByNames(idx, pkgnames), nil
	}
	fetch, err := downloadArchiveWithRetry(ctx)
	if err != nil {
		return nil, err
	}
	if fetch.notModified {
		if idx := touchArchiveCache(); idx != nil {
			return FilterByNames(idx, pkgnames), nil
		}
		return nil, apperr.New(apperr.CodeNetworkError, "归档返回 304 但本地缓存已失效，请降级到 RPC")
	}
	index, err := ParseArchive(fetch.bytes)
	if err != nil {
		return nil, err
	}
	writeArchiveCache(index, fetch.etag, fetch.lastMod)
	return FilterByNames(index, pkgnames), nil
}

// GetPackagesInfoSmart 元数据归档优先，失败自动降级到 RPC v5。
func GetPackagesInfoSmart(ctx context.Context, client *http.Client, pkgnames []string, batchSize int, batchIntervalSecs int, preferArchive bool) ([]map[string]any, error) {
	if !preferArchive {
		return GetPackagesInfo(ctx, client, pkgnames, batchSize, batchIntervalSecs)
	}
	results, err := GetPackagesFromArchive(ctx, client, pkgnames)
	if err == nil {
		return results, nil
	}
	return GetPackagesInfo(ctx, client, pkgnames, batchSize, batchIntervalSecs)
}
