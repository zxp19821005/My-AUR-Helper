// checkers.go 实现 GitHubTagsChecker 与 GitHubAPIChecker。
package github

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
)

// GitHubTagsChecker 通过 tags 列表检查版本。
type GitHubTagsChecker struct{ Token string }

// Name 返回检查器名称。
func (GitHubTagsChecker) Name() string { return "github_tags" }

// Check 解析仓库并检查版本。
func (c GitHubTagsChecker) Check(ctx context.Context, client *http.Client, upstreamURL, pkgname string, regex *string, opt checker.CheckOptions) (*checker.CheckResult, error) {
	if upstreamURL == "" {
		return &checker.CheckResult{}, nil
	}
	owner, repo, ok := checker.ExtractOwnerRepo(upstreamURL)
	if !ok {
		return &checker.CheckResult{}, nil
	}
	languages := []string{}
	if langs, err := FetchGitHubRepoLanguages(ctx, client, owner, repo, c.Token); err == nil {
		languages = langs
	}
	if strings.HasSuffix(pkgname, "-git") {
		v, err := CheckGitHubGitDescribe(ctx, client, owner, repo, c.Token, pkgname)
		if err != nil {
			return nil, err
		}
		return checker.FinishCheck(pkgname, v, nil, languages, checker.MissingDebug, upstreamURL), nil
	}
	v, err := CheckGitHubTags(ctx, client, owner, repo, c.Token, regex, opt.CheckTestVersions)
	if err != nil {
		return nil, err
	}
	return checker.FinishCheck(pkgname, v, nil, languages, checker.MissingDebug, upstreamURL), nil
}

// GitHubAPIChecker 通过 release API 检查版本。
type GitHubAPIChecker struct{ Token string }

// Name 返回检查器名称。
func (GitHubAPIChecker) Name() string { return "github_api" }

// Check 并行取 license/languages，按选项走 latest 或 releases 历史扫描。
func (c GitHubAPIChecker) Check(ctx context.Context, client *http.Client, upstreamURL, pkgname string, regex *string, opt checker.CheckOptions) (*checker.CheckResult, error) {
	if upstreamURL == "" {
		return &checker.CheckResult{}, nil
	}
	owner, repo, ok := checker.ExtractOwnerRepo(upstreamURL)
	if !ok {
		return &checker.CheckResult{}, nil
	}
	var license *string
	var languages []string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if v, err := FetchGitHubRepoLicense(ctx, client, owner, repo, c.Token); err == nil {
			license = v
		}
	}()
	go func() {
		defer wg.Done()
		if v, err := FetchGitHubRepoLanguages(ctx, client, owner, repo, c.Token); err == nil {
			languages = v
		}
	}()
	wg.Wait()
	if languages == nil {
		languages = []string{}
	}

	if strings.HasSuffix(pkgname, "-git") {
		v, err := CheckGitHubGitDescribe(ctx, client, owner, repo, c.Token, pkgname)
		if err != nil {
			return nil, err
		}
		return checker.FinishCheck(pkgname, v, license, languages, checker.MissingDebug, upstreamURL), nil
	}

	if opt.CheckTestVersions {
		v, err := CheckGitHubReleases(ctx, client, ReleaseScanParams{
			Owner: owner, Repo: repo, Token: c.Token, VersionExtractRegex: regex,
			CheckTestVersions: true, CheckBinaryFiles: opt.CheckBinaryFiles, Pkgname: pkgname,
		})
		if err != nil {
			return nil, err
		}
		return checker.FinishCheck(pkgname, v, license, languages, checker.MissingDebug, upstreamURL), nil
	}

	v, err := CheckGitHubReleaseLatest(ctx, client, owner, repo, c.Token, regex, opt.CheckBinaryFiles, pkgname)
	if err != nil {
		return nil, err
	}
	if v == nil && !opt.CheckBinaryFiles {
		tv, err := CheckGitHubTags(ctx, client, owner, repo, c.Token, regex, opt.CheckTestVersions)
		if err != nil {
			return nil, err
		}
		return checker.FinishCheck(pkgname, tv, license, languages, checker.MissingDebug, upstreamURL), nil
	}
	return checker.FinishCheck(pkgname, v, license, languages, checker.MissingDebug, upstreamURL), nil
}
