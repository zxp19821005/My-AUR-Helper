// batch.go 实现 GitHub GraphQL 批量检查、仓库缓存与 tags 回填任务收集。
package github

import (
	"context"
	"net/http"
	"sync"

	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
)

// BatchCheckGitHub 通过 GraphQL 批量检查多个软件包，返回结果与仓库快照缓存。
func BatchCheckGitHub(ctx context.Context, client *http.Client, items []BatchItem, token string) ([]BatchOutcome, map[[2]string]RepoCache) {
	outcomes := []BatchOutcome{}
	cacheMap := map[[2]string]RepoCache{}
	if token == "" {
		return outcomes, cacheMap
	}
	if client == nil {
		client = httpclient.Shared()
	}
	repoItems := map[[2]string][]*BatchItem{}
	var keys [][2]string
	for i := range items {
		key := [2]string{items[i].Owner, items[i].Repo}
		if _, exists := repoItems[key]; !exists {
			keys = append(keys, key)
		}
		repoItems[key] = append(repoItems[key], &items[i])
	}
	type chunkResult struct {
		chunk       [][2]string
		snapshotMap map[string][]byte
	}
	var results []chunkResult
	var mu sync.Mutex
	var wg sync.WaitGroup
	for start := 0; start < len(keys); start += MaxReposPerQuery {
		end := start + MaxReposPerQuery
		if end > len(keys) {
			end = len(keys)
		}
		chunk := append([][2]string(nil), keys[start:end]...)
		wg.Add(1)
		go func(chunk [][2]string) {
			defer wg.Done()
			rawMap := QueryChunk(ctx, client, chunk, token)
			if rawMap == nil {
				return
			}
			conv := make(map[string][]byte, len(rawMap))
			for k, v := range rawMap {
				conv[k] = []byte(v)
			}
			mu.Lock()
			results = append(results, chunkResult{chunk: chunk, snapshotMap: conv})
			mu.Unlock()
		}(chunk)
	}
	wg.Wait()
	for _, res := range results {
		for idx, key := range res.chunk {
			raw, ok := res.snapshotMap[alias(idx)]
			if !ok {
				continue
			}
			snap := ParseSnapshot(raw)
			if _, exists := cacheMap[key]; !exists {
				cacheMap[key] = RepoCache{Snapshot: snap}
			}
			for _, it := range repoItems[key] {
				ver := SelectVersion(&snap, it, nil)
				var lic *string
				if snap.License != nil {
					l := *snap.License
					lic = &l
				}
				langs := append([]string(nil), snap.Languages...)
				outcomes = append(outcomes, BatchOutcome{
					Pkgname: it.Pkgname, SoftwareID: it.SoftwareID, Version: ver,
					License: lic, LanguageNames: langs,
				})
			}
		}
	}
	return outcomes, cacheMap
}

func alias(i int) string {
	if i < 10 {
		return "r" + string(rune('0'+i))
	}
	return "r" + itoa(i)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// CollectFallbackTasks 找出 version 为空且有正则的包，供 REST tags 回填。
type FallbackTask struct {
	Owner string
	Repo  string
	Regex string
}

// CollectFallbackTasks 返回需要 tags 回填的任务列表。
func CollectFallbackTasks(items []BatchItem, outcomes []BatchOutcome) []FallbackTask {
	outcomeMap := make(map[string]*BatchOutcome, len(outcomes))
	for i := range outcomes {
		outcomeMap[outcomes[i].Pkgname] = &outcomes[i]
	}
	var tasks []FallbackTask
	for _, it := range items {
		if it.VersionExtractRegex == nil {
			continue
		}
		if o, ok := outcomeMap[it.Pkgname]; ok && o.Version == nil {
			tasks = append(tasks, FallbackTask{Owner: it.Owner, Repo: it.Repo, Regex: *it.VersionExtractRegex})
		}
	}
	return tasks
}
