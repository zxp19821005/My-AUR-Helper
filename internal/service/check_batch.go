// check_batch.go 实现网络批量检查：GraphQL 批量优先、REST 逐包回落与并发上限控制。
package service

import (
	"context"
	"strings"
	"sync"

	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker/factory"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker/github"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// 并发上限（与旧版一致）。
const (
	maxBrowserConcurrency = 4
	maxNetworkConcurrency = 16
)

func strPtr(s string) *string { return &s }

// batchCheck 执行网络检查，返回 pkgname -> 结果 与已写缓存的仓库集合。
func (s *CheckService) batchCheck(ctx context.Context, tasks []checkTask) (map[string]*checkOutcome, map[[2]string]bool) {
	outcomes := make(map[string]*checkOutcome, len(tasks))
	covered := map[[2]string]bool{}
	var rest []checkTask
	for _, t := range tasks {
		if t.sw.CheckerTypeID == model.CheckerManual {
			outcomes[t.sw.Pkgname] = &checkOutcome{Manual: true, Version: strPtr("manual")}
			continue
		}
		rest = append(rest, t)
	}
	ghToken := s.Tokens.GitHubToken
	if ghToken == "" {
		for _, t := range rest {
			if t.isGH {
				logging.Warnf("check", "未配置 GitHub Token，GitHub 检查将使用匿名 API（每小时 60 次，易触发限流）")
				break
			}
		}
	}
	var ghItems []github.BatchItem
	var ghTasks []checkTask
	var directREST []checkTask
	for _, t := range rest {
		if t.isGH && ghToken != "" && !strings.HasSuffix(t.sw.Pkgname, "-git") {
			ghItems = append(ghItems, github.BatchItem{
				Pkgname:             t.sw.Pkgname,
				SoftwareID:          t.sw.SoftwareID,
				Owner:               t.owner,
				Repo:                t.repo,
				CheckTestVersions:   t.sw.CheckTestVersions,
				CheckBinaryFiles:    t.sw.CheckBinaryFiles,
				VersionExtractRegex: t.sw.VersionExtractRegex,
			})
			ghTasks = append(ghTasks, t)
		} else {
			directREST = append(directREST, t)
		}
	}

	// GraphQL 批量（仅配置 Token 时）。
	if len(ghItems) > 0 {
		ghOutcomes, cacheMap := github.BatchCheckGitHub(ctx, s.GitHubClient, ghItems, ghToken)
		byName := make(map[string]github.BatchOutcome, len(ghOutcomes))
		for _, o := range ghOutcomes {
			byName[o.Pkgname] = o
		}
		for key, cache := range cacheMap {
			tags := cache.AllTags
			if tags == nil {
				tags = cache.Snapshot.Tags
			}
			data := EncodeCacheSnapshot(tags, cache.Snapshot.Releases)
			var cachedVer *string
			if len(cache.Snapshot.Releases) > 0 && cache.Snapshot.Releases[0].TagName != "" {
				v := checker.CleanVersion(cache.Snapshot.Releases[0].TagName)
				cachedVer = &v
			}
			_ = s.Store.UpsertCache(key[0], key[1], len(tags), data, cachedVer)
			logging.Infof("cache", "[GitHub Cache] 写入 %s/%s 缓存：%d 个 tag，版本 %s", key[0], key[1], len(tags), optLogStr(cachedVer))
			covered[key] = true
		}
		for i, t := range ghTasks {
			item := ghItems[i]
			o, ok := byName[t.sw.Pkgname]
			if ok && (o.Version != nil || item.VersionExtractRegex == nil) {
				outcomes[t.sw.Pkgname] = &checkOutcome{
					Version:       o.Version,
					License:       o.License,
					LanguageNames: o.LanguageNames,
				}
				continue
			}
			// 仓库 404/快照失败，或配置正则但未出版本（如 asset 正则）→ REST 回落。
			directREST = append(directREST, t)
		}
	}

	// REST / Browser 逐包检查，分类并发。
	var browserTasks, netTasks []checkTask
	for _, t := range directREST {
		if t.sw.CheckerTypeID == model.CheckerBrowser {
			browserTasks = append(browserTasks, t)
		} else {
			netTasks = append(netTasks, t)
		}
	}
	s.runRESTTasks(ctx, browserTasks, maxBrowserConcurrency, outcomes)
	s.runRESTTasks(ctx, netTasks, maxNetworkConcurrency, outcomes)
	return outcomes, covered
}

// runRESTTasks 按并发上限执行逐包 REST 检查。
func (s *CheckService) runRESTTasks(ctx context.Context, tasks []checkTask, limit int, outcomes map[string]*checkOutcome) {
	if len(tasks) == 0 {
		return
	}
	sem := make(chan struct{}, limit)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, t := range tasks {
		wg.Add(1)
		sem <- struct{}{}
		go func(t checkTask) {
			defer wg.Done()
			defer func() { <-sem }()
			oc := s.checkOneREST(ctx, t)
			mu.Lock()
			outcomes[t.sw.Pkgname] = oc
			mu.Unlock()
		}(t)
	}
	wg.Wait()
}

// checkOneREST 调用具体检查器（带可重试错误退避）。
func (s *CheckService) checkOneREST(ctx context.Context, t checkTask) *checkOutcome {
	var upstreamURL string
	if t.sw.UpstreamURL != nil {
		upstreamURL = strings.TrimSpace(*t.sw.UpstreamURL)
	}
	if upstreamURL == "" {
		return &checkOutcome{Version: nil}
	}
	client := s.Client
	if t.sw.CheckerTypeID.IsGitHub() {
		client = s.GitHubClient
	}
	chk := factory.GetChecker(t.sw.CheckerTypeID, s.Tokens)
	opt := checker.CheckOptions{
		CheckTestVersions: t.sw.CheckTestVersions,
		CheckBinaryFiles:  t.sw.CheckBinaryFiles,
	}
	var res *checker.CheckResult
	err := httpclient.Retry(ctx, s.RetryCount, func() error {
		var callErr error
		res, callErr = chk.Check(ctx, client, upstreamURL, t.sw.Pkgname, t.sw.VersionExtractRegex, opt)
		return callErr
	})
	if err != nil {
		return &checkOutcome{Err: err}
	}
	if res == nil {
		return &checkOutcome{}
	}
	return &checkOutcome{Version: res.Version, License: res.License, LanguageNames: res.LanguageNames}
}
