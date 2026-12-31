// check.go 实现上游版本检查管线（全量/选中/单包共用流程，含缓存命中与结果写库）。
package service

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker/factory"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker/github"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// CheckService 封装上游版本检查流程。
type CheckService struct {
	Store        *store.Store
	Client       *http.Client
	GitHubClient *http.Client
	Tokens       factory.CheckerSettings
	RetryCount   int
}

// CheckItemResult 是单个包检查后的上游版本结果（Manual 包标记 "manual"）。
type CheckItemResult struct {
	Pkgname         string `json:"pkgname"`
	UpstreamVersion string `json:"upstream_version"`
}

// NewCheckService 创建检查服务并读取 Token/重试设置。
func NewCheckService(st *store.Store) *CheckService {
	timeout := settingInt(st, "http_timeout", httpclient.DefaultTimeoutSecs)
	retry := settingInt(st, "http_retry_count", 2)
	if retry < 0 {
		retry = 0
	}
	client := httpclient.MustBuild(httpclient.ClientConfig{
		TimeoutSecs:        timeout,
		ConnectTimeoutSecs: httpclient.DefaultConnectTimeoutSecs,
		FollowRedirects:    true,
	}, "")
	ghClient := httpclient.Shared()
	if timeout != httpclient.DefaultTimeoutSecs {
		ghClient = client
	}
	var tokens factory.CheckerSettings
	tokens.GitHubToken, _ = st.GetSettingValue("github_token")
	tokens.GiteeToken, _ = st.GetSettingValue("gitee_token")
	tokens.GitLabToken, _ = st.GetSettingValue("gitlab_token")
	return &CheckService{Store: st, Client: client, GitHubClient: ghClient, Tokens: tokens, RetryCount: retry}
}

// withFreshSettings 返回携带最新 Token/超时设置的副本，使设置页修改 Token 后无需重启即可生效。
func (s *CheckService) withFreshSettings() *CheckService {
	cp := *s
	cp.Tokens.GitHubToken, _ = s.Store.GetSettingValue("github_token")
	cp.Tokens.GiteeToken, _ = s.Store.GetSettingValue("gitee_token")
	cp.Tokens.GitLabToken, _ = s.Store.GetSettingValue("gitlab_token")
	return &cp
}

// checkTask 是内部检查任务。
type checkTask struct {
	sw     model.SoftwareInfo
	owner  string
	repo   string
	isGH   bool
	outURL string
}

// checkOutcome 是内部检查结果。
type checkOutcome struct {
	Version       *string
	License       *string
	LanguageNames []string
	Err           error
	Manual        bool
}

// CheckAllUpstream 检查全部未跳过检查的软件包。
func (s *CheckService) CheckAllUpstream(ctx context.Context) ([]CheckItemResult, error) {
	all, err := s.Store.GetAllSoftware()
	if err != nil {
		return nil, err
	}
	filtered := make([]model.SoftwareInfo, 0, len(all))
	for _, sw := range all {
		if !sw.SkipCheckUpstream {
			filtered = append(filtered, sw)
		}
	}
	return s.runCheck(ctx, filtered)
}

// CheckSelectedUpstream 检查选中包（仅保留存在 AUR 版本的包）。
func (s *CheckService) CheckSelectedUpstream(ctx context.Context, pkgnames []string) ([]CheckItemResult, error) {
	aurVersions, err := s.Store.GetAurVersionsMap()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var sws []model.SoftwareInfo
	for _, name := range pkgnames {
		if seen[name] {
			continue
		}
		seen[name] = true
		sw, err := s.Store.GetSoftwareByName(name)
		if err != nil {
			return nil, err
		}
		if sw == nil || sw.SkipCheckUpstream {
			continue
		}
		if _, ok := aurVersions[sw.SoftwareID]; !ok {
			continue
		}
		sws = append(sws, *sw)
	}
	return s.runCheck(ctx, sws)
}

// CheckUpstreamVersion 检查单个包（要求包存在且有 AUR 版本）。
func (s *CheckService) CheckUpstreamVersion(ctx context.Context, pkgname string) (*CheckItemResult, error) {
	sw, err := s.Store.GetSoftwareByName(pkgname)
	if err != nil {
		return nil, err
	}
	if sw == nil {
		return nil, apperr.Newf(apperr.CodePackageNotFound, "软件包 '%s' 不存在", pkgname)
	}
	aurVersions, err := s.Store.GetAurVersionsMap()
	if err != nil {
		return nil, err
	}
	if _, ok := aurVersions[sw.SoftwareID]; !ok {
		return nil, apperr.Newf(apperr.CodeVersionCheckError, "软件包 '%s' 缺少 AUR 版本，无法检查上游", pkgname)
	}
	results, err := s.runCheck(ctx, []model.SoftwareInfo{*sw})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return &CheckItemResult{Pkgname: pkgname, UpstreamVersion: ""}, nil
	}
	return &results[0], nil
}

// buildTasks 组装检查任务并收集 GitHub 仓库分组。
func buildTasks(sws []model.SoftwareInfo) ([]checkTask, map[[2]string][]int) {
	tasks := make([]checkTask, 0, len(sws))
	repos := map[[2]string][]int{}
	for _, sw := range sws {
		t := checkTask{sw: sw}
		if sw.UpstreamURL != nil {
			t.outURL = strings.TrimSpace(*sw.UpstreamURL)
		}
		if sw.CheckerTypeID.IsGitHub() && sw.PackageTypeID != model.PackageGit && t.outURL != "" {
			if owner, repo, ok := checker.ExtractOwnerRepo(t.outURL); ok {
				t.owner, t.repo, t.isGH = owner, repo, true
			}
		}
		tasks = append(tasks, t)
		if t.isGH {
			key := [2]string{t.owner, t.repo}
			repos[key] = append(repos[key], len(tasks)-1)
		}
	}
	return tasks, repos
}

// runCheck 是全部/选中/单包共用的检查管线。
func (s *CheckService) runCheck(ctx context.Context, sws []model.SoftwareInfo) ([]CheckItemResult, error) {
	if len(sws) == 0 {
		return []CheckItemResult{}, nil
	}
	s = s.withFreshSettings()
	tasks, repoGroups := buildTasks(sws)
	outcomes := make(map[string]*checkOutcome, len(tasks))
	skip := make([]bool, len(tasks))

	// 阶段 5：GitHub tags 缓存命中/顺延（两阶段：仓库下全部包都能重算才跳过网络）。
	repoKeys := make([][2]string, 0, len(repoGroups))
	for k := range repoGroups {
		repoKeys = append(repoKeys, k)
	}
	sort.Slice(repoKeys, func(i, j int) bool {
		if repoKeys[i][0] != repoKeys[j][0] {
			return repoKeys[i][0] < repoKeys[j][0]
		}
		return repoKeys[i][1] < repoKeys[j][1]
	})
	hitRepos, hitPkgs := 0, 0
	for _, key := range repoKeys {
		indices := repoGroups[key]
		cacheOut := CheckAndExtendCache(ctx, s.Store, s.GitHubClient, key[0], key[1], nil, s.Tokens.GitHubToken)
		// 仅 Hit/Extend 可直接复用缓存；Recalculate 表示上游版本已变化，必须重新走网络检查。
		if cacheOut.State != CacheHit && cacheOut.State != CacheExtend {
			continue
		}
		if len(cacheOut.Tags) == 0 {
			continue
		}
		computed := make(map[int]*string, len(indices))
		allOK := true
		for _, idx := range indices {
			v := store.RecomputeVersionFromTags(cacheOut.Tags, tasks[idx].sw.VersionExtractRegex)
			if v == nil {
				allOK = false
				break
			}
			computed[idx] = v
		}
		if !allOK {
			continue
		}
		for _, idx := range indices {
			v := computed[idx]
			outcomes[tasks[idx].sw.Pkgname] = &checkOutcome{Version: v}
			skip[idx] = true
		}
		hitRepos++
		hitPkgs += len(indices)
	}
	if hitRepos > 0 || len(repoKeys) > 0 {
		logging.Infof("check", "[GitHub Cache] 缓存命中/顺延 %d/%d 个仓库，%d 个包直接使用缓存，其余进入网络检查", hitRepos, len(repoKeys), hitPkgs)
	}

	// 阶段 6：网络批量检查（GraphQL 优先 + REST 回落 + Browser 并发上限）。
	var remaining []checkTask
	for i, t := range tasks {
		if !skip[i] {
			remaining = append(remaining, t)
		}
	}
	checked, coveredRepos := s.batchCheck(ctx, remaining)
	for name, oc := range checked {
		outcomes[name] = oc
	}

	// 阶段 9：补写缺失的 GitHub tags 缓存。
	s.fillMissingCaches(ctx, tasks, outcomes, coveredRepos)

	// 阶段 7–11：计算 is_outdated、解析语言并写库。
	if err := s.writeResults(ctx, tasks, outcomes); err != nil {
		return nil, err
	}

	// 阶段 12：组装返回结果（按任务顺序，仅成功与 manual）。
	var results []CheckItemResult
	for _, t := range tasks {
		oc, ok := outcomes[t.sw.Pkgname]
		if !ok || oc == nil || oc.Err != nil {
			continue
		}
		if oc.Manual {
			results = append(results, CheckItemResult{Pkgname: t.sw.Pkgname, UpstreamVersion: "manual"})
			continue
		}
		if oc.Version == nil || *oc.Version == "" {
			results = append(results, CheckItemResult{Pkgname: t.sw.Pkgname, UpstreamVersion: ""})
			continue
		}
		results = append(results, CheckItemResult{Pkgname: t.sw.Pkgname, UpstreamVersion: *oc.Version})
	}
	return results, nil
}

// fillMissingCaches 为成功出版本但未被 GraphQL 快照覆盖且尚无缓存的仓库补拉 tags。
func (s *CheckService) fillMissingCaches(ctx context.Context, tasks []checkTask, outcomes map[string]*checkOutcome, covered map[[2]string]bool) {
	done := map[[2]string]bool{}
	for _, t := range tasks {
		if !t.isGH {
			continue
		}
		oc := outcomes[t.sw.Pkgname]
		if oc == nil || oc.Err != nil || oc.Manual || oc.Version == nil || *oc.Version == "" {
			continue
		}
		key := [2]string{t.owner, t.repo}
		if covered[key] || done[key] {
			continue
		}
		if row, err := s.Store.GetCache(key[0], key[1]); err == nil && row != nil {
			continue
		}
		done[key] = true
		tags := github.FillTags(ctx, s.GitHubClient, key[0], key[1], s.Tokens.GitHubToken, nil, nil, 60)
		_ = s.Store.UpsertCache(key[0], key[1], len(tags), EncodeCacheSnapshot(tags, nil), nil)
	}
}
