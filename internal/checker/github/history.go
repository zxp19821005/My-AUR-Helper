// history.go 实现 GitHub releases 历史遍历扫描与单页重试。
package github

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

// ReleaseScanParams 是 releases 历史扫描参数。
type ReleaseScanParams struct {
	Owner               string
	Repo                string
	Token               string
	VersionExtractRegex *string
	CheckTestVersions   bool
	CheckBinaryFiles    bool
	Pkgname             string
	StartPage           int
}

type releasePageItem struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

func fetchReleasePage(ctx context.Context, client *http.Client, apiURL, token, pkgname string, page int) ([]releasePageItem, int, error) {
	if client == nil {
		client = httpclient.Shared()
	}
	var lastErr apperr.Error
	sawTimeout := false
	for retry := 0; retry < 5; retry++ {
		req, err := newGitHubRequest(ctx, http.MethodGet, apiURL, token)
		if err != nil {
			return nil, 0, apperr.New(apperr.CodeInvalidInput, err.Error())
		}
		resp, err := client.Do(req)
		if err != nil {
			ae := httpclient.MapError(err)
			if ae.Type == apperr.CodeNetworkTimeout {
				sawTimeout = true
			}
			lastErr = *ae
			if retry < 4 {
				time.Sleep(2 * time.Second)
				continue
			}
			if sawTimeout {
				return nil, 0, apperr.Newf(apperr.CodeNetworkTimeout, "[二进制检查] %s: 第 %d 页请求 5 次均失败(超时): %s", pkgname, page, lastErr.Message)
			}
			return nil, 0, apperr.Newf(apperr.CodeParseError, "[二进制检查] %s: 第 %d 页请求 5 次均失败: %s", pkgname, page, lastErr.Message)
		}
		if resp.StatusCode == 403 {
			resp.Body.Close()
			return nil, 403, nil
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, resp.StatusCode, nil
		}
		var items []releasePageItem
		decErr := json.NewDecoder(resp.Body).Decode(&items)
		resp.Body.Close()
		if decErr == nil {
			return items, resp.StatusCode, nil
		}
		ae := httpclient.MapError(decErr)
		if ae.Type == apperr.CodeNetworkTimeout {
			sawTimeout = true
		}
		lastErr = *ae
		if retry < 4 {
			time.Sleep(2 * time.Second)
			continue
		}
		if sawTimeout {
			return nil, 0, apperr.Newf(apperr.CodeNetworkTimeout, "[二进制检查] %s: 第 %d 页响应解析 5 次均失败(超时): %s", pkgname, page, lastErr.Message)
		}
		return nil, 0, apperr.Newf(apperr.CodeParseError, "[二进制检查] %s: 第 %d 页响应解析 5 次均失败: %s", pkgname, page, lastErr.Message)
	}
	return nil, 0, apperr.Newf(apperr.CodeParseError, "[二进制检查] %s: 第 %d 页请求最终失败", pkgname, page)
}

func hasReleaseAssetExtension(regex string) bool {
	for _, ext := range []string{".rpm", ".deb", ".zip", ".tar", ".pkg", ".dmg", ".exe", ".AppImage"} {
		if len(regex) >= len(ext) {
			for i := 0; i+len(ext) <= len(regex); i++ {
				if regex[i:i+len(ext)] == ext {
					return true
				}
			}
		}
	}
	return false
}

// CheckGitHubReleases 遍历 releases 历史并提取版本。
func CheckGitHubReleases(ctx context.Context, client *http.Client, params ReleaseScanParams) (*string, error) {
	var best *string
	page := params.StartPage
	if page < 1 {
		page = 1
	}
	const perPage = 100
	const maxPages = 167
	var tagFilter *regexp.Regexp
	if params.VersionExtractRegex != nil && !hasReleaseAssetExtension(*params.VersionExtractRegex) {
		tagFilter, _ = regexp.Compile(*params.VersionExtractRegex)
	}
	for page <= maxPages {
		apiURL := ReleasesURL(params.Owner, params.Repo, perPage, page)
		releases, status, err := fetchReleasePage(ctx, client, apiURL, params.Token, params.Pkgname, page)
		if err != nil {
			return nil, err
		}
		if status == 403 {
			break
		}
		if status < 200 || status >= 300 {
			return nil, nil
		}
		if len(releases) == 0 {
			break
		}
		for _, r := range releases {
			if r.TagName == "" {
				continue
			}
			if !params.CheckTestVersions && r.Prerelease {
				continue
			}
			if tagFilter != nil {
				releaseName := r.Name
				if releaseName == "" {
					releaseName = r.TagName
				}
				if !tagFilter.MatchString(r.TagName) && !tagFilter.MatchString(releaseName) {
					continue
				}
			}
			assets := make([]string, 0, len(r.Assets))
			for _, a := range r.Assets {
				assets = append(assets, a.Name)
			}
			if params.CheckBinaryFiles {
				if !HasLinuxBinary(assets, params.VersionExtractRegex) {
					continue
				}
				if params.VersionExtractRegex != nil {
					if v := ExtractVersionFromAssets(assets, *params.VersionExtractRegex); v != nil {
						return v, nil
					}
				}
				c := checker.CleanVersion(r.TagName)
				return &c, nil
			}
			c := checker.CleanVersion(r.TagName)
			if best == nil || version.CompareVersions(*best, c) == version.LessThan {
				best = &c
			}
		}
		page++
	}
	return best, nil
}
