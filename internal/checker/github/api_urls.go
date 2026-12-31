// api_urls.go 集中构造 GitHub REST/GraphQL API URL（T083 黄金值）。
package github

import (
	"fmt"
	"net/url"
)

// APIBase 是 GitHub API 根地址（全包唯一硬编码落点）。
const APIBase = "https://api.github.com"

func repoBase(owner, repo string) string {
	return fmt.Sprintf("%s/repos/%s/%s", APIBase, owner, repo)
}

// GraphQLURL 返回 GraphQL 端点。
func GraphQLURL() string { return APIBase + "/graphql" }

// RepoURL 返回仓库信息端点。
func RepoURL(owner, repo string) string { return repoBase(owner, repo) }

// LatestReleaseURL 返回最新 release 端点。
func LatestReleaseURL(owner, repo string) string { return repoBase(owner, repo) + "/releases/latest" }

// ReleasesURL 返回 releases 分页列表端点。
func ReleasesURL(owner, repo string, perPage, page int) string {
	return fmt.Sprintf("%s/releases?per_page=%d&page=%d", repoBase(owner, repo), perPage, page)
}

// ReleaseTagURL 返回指定 tag 的 release 端点。
func ReleaseTagURL(owner, repo, tag string) string {
	return fmt.Sprintf("%s/releases/tags/%s", repoBase(owner, repo), tag)
}

// TagsPageURL 返回按 pushed_at 倒序的 tags 分页端点。
func TagsPageURL(owner, repo string, perPage, page int) string {
	return fmt.Sprintf("%s/tags?per_page=%d&page=%d&sort=pushed_at&direction=desc", repoBase(owner, repo), perPage, page)
}

// TagsFirstURL 返回不带排序的 tags 首页端点。
func TagsFirstURL(owner, repo string, perPage int) string {
	return fmt.Sprintf("%s/tags?per_page=%d", repoBase(owner, repo), perPage)
}

// CommitsURL 返回指定 sha/分支的最新 commit 端点（sha 做 form 编码）。
func CommitsURL(owner, repo, sha string) string {
	return fmt.Sprintf("%s/commits?sha=%s&per_page=1", repoBase(owner, repo), url.QueryEscape(sha))
}

// CompareURL 返回 compare 端点。
func CompareURL(owner, repo, baseRef, headRef string) string {
	return fmt.Sprintf("%s/compare/%s...%s", repoBase(owner, repo), baseRef, headRef)
}

// LicenseURL 返回仓库 license 端点。
func LicenseURL(owner, repo string) string { return repoBase(owner, repo) + "/license" }

// LanguagesURL 返回仓库 languages 端点。
func LanguagesURL(owner, repo string) string { return repoBase(owner, repo) + "/languages" }
