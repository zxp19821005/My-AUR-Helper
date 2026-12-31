// cache.go 实现 GitHub tags 缓存状态机（Miss/Hit/Extend/Recalculate/Deleted）。
package service

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker/github"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// CacheState 是 tags 缓存状态机输出状态。
type CacheState int

const (
	// CacheMiss 无缓存记录。
	CacheMiss CacheState = iota
	// CacheHit 缓存未过期直接命中。
	CacheHit
	// CacheExtend 缓存过期但上游最新版本未变，顺延 TTL。
	CacheExtend
	// CacheRecalculate 缓存过期且上游版本变化，按缓存 tags 重算。
	CacheRecalculate
	// CacheDeleted 仓库不可达或无版本，缓存已删除。
	CacheDeleted
)

// CacheOutcome 是缓存状态机的检查结果。
type CacheOutcome struct {
	State         CacheState
	Tags          []string
	DataJSON      string
	CachedVersion *string
	NewVersion    *string
}

// fetchLatestGitHubVersion 调用 releases/latest 获取上游最新版本（失败返回 nil）。
func fetchLatestGitHubVersion(ctx context.Context, client *http.Client, owner, repo, token string) *string {
	if client == nil {
		client = httpclient.Shared()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, github.LatestReleaseURL(owner, repo), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || payload.TagName == "" {
		return nil
	}
	v := checker.CleanVersion(payload.TagName)
	return &v
}

// CheckAndExtendCache 执行 GitHub tags 缓存状态机。
//
// 规则：无记录→Miss；未过期→Hit；过期调 releases/latest 校验，一致→Extend，
// 不一致→Recalculate 并更新 cached_version，不可达/无版本→Deleted 清缓存。
func CheckAndExtendCache(ctx context.Context, st *store.Store, client *http.Client, owner, repo string, regex *string, token string) CacheOutcome {
	row, err := st.GetCache(owner, repo)
	if err != nil || row == nil {
		return CacheOutcome{State: CacheMiss}
	}
	tags := store.DecodeTags(row.DataJSON)
	ttl, _ := st.GetCacheTTLSeconds()
	if time.Now().Unix()-row.LastSyncedAt <= ttl {
		return CacheOutcome{State: CacheHit, Tags: tags, DataJSON: row.DataJSON, CachedVersion: row.CachedVersion}
	}
	latest := fetchLatestGitHubVersion(ctx, client, owner, repo, token)
	if latest == nil {
		_ = st.DeleteCache(owner, repo)
		return CacheOutcome{State: CacheDeleted}
	}
	if row.CachedVersion != nil && *row.CachedVersion == *latest {
		_ = st.UpsertCache(owner, repo, row.TagCount, row.DataJSON, row.CachedVersion)
		return CacheOutcome{State: CacheExtend, Tags: tags, DataJSON: row.DataJSON, CachedVersion: row.CachedVersion}
	}
	newVer := store.RecomputeVersionFromCache(row.DataJSON, regex)
	stored := newVer
	if stored == nil {
		stored = latest
	}
	_ = st.UpsertCache(owner, repo, row.TagCount, row.DataJSON, stored)
	return CacheOutcome{State: CacheRecalculate, Tags: tags, DataJSON: row.DataJSON, CachedVersion: row.CachedVersion, NewVersion: stored}
}

// EncodeCacheSnapshot 将 tags 与 releases 序列化为缓存 data_json。
func EncodeCacheSnapshot(tags []string, releases any) string {
	if tags == nil {
		tags = []string{}
	}
	if releases == nil {
		releases = []any{}
	}
	b, err := json.Marshal(map[string]any{"tags": tags, "releases": releases})
	if err != nil {
		return `{"tags":[],"releases":[]}`
	}
	return string(b)
}

// PreloadGitHubTagCache 从 GitHub 拉取指定仓库全部 tags 并预置缓存。
func PreloadGitHubTagCache(ctx context.Context, st *store.Store, client *http.Client, owner, repo, token string) (int, error) {
	tags := github.FillTags(ctx, client, owner, repo, token, nil, nil, 60)
	data := EncodeCacheSnapshot(tags, nil)
	if err := st.UpsertCache(owner, repo, len(tags), data, nil); err != nil {
		return 0, err
	}
	return len(tags), nil
}
