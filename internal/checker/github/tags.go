// tags.go 实现 GitHub Tags 分页查询、tags 回填与版本选择。
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

func newGitHubRequest(ctx context.Context, method, url, token string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "my-aur-helper/0.1")
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

func githubAPIMessage(body []byte) string {
	var v struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &v) == nil && v.Message != "" {
		return v.Message
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func getJSON(ctx context.Context, client *http.Client, url, token string, out any) (int, error) {
	if client == nil {
		client = httpclient.Shared()
	}
	req, err := newGitHubRequest(ctx, http.MethodGet, url, token)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		logging.Warnf("github", "GitHub 请求异常: %s: %v", url, err)
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := githubAPIMessage(errBody)
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			reason := "GitHub Token 无效或已过期（HTTP 401），请在设置中更新 github_token"
			logging.Warnf("github", "%s", reason)
			return resp.StatusCode, apperr.New(apperr.CodeVersionCheckError, reason)
		case http.StatusForbidden, http.StatusTooManyRequests:
			lower := strings.ToLower(msg)
			rateLimited := resp.StatusCode == http.StatusTooManyRequests ||
				strings.Contains(lower, "rate limit") ||
				resp.Header.Get("X-RateLimit-Remaining") == "0"
			if rateLimited {
				var reason string
				if token == "" {
					reason = fmt.Sprintf("GitHub API 触发限流（HTTP %d）：未配置 GitHub Token，匿名请求每小时仅 60 次，请在设置中填写 github_token", resp.StatusCode)
				} else {
					reason = fmt.Sprintf("GitHub API 触发限流（HTTP %d）：请稍后重试或检查 Token 配额", resp.StatusCode)
				}
				logging.Warnf("github", "%s [%s]", reason, url)
				return resp.StatusCode, apperr.New(apperr.CodeVersionCheckError, reason)
			}
			logging.Warnf("github", "GitHub 请求被拒绝 HTTP %d: %s (%s)", resp.StatusCode, url, msg)
			return resp.StatusCode, nil
		default:
			logging.Warnf("github", "GitHub 请求失败 HTTP %d: %s (%s)", resp.StatusCode, url, msg)
			return resp.StatusCode, nil
		}
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			logging.Warnf("github", "GitHub 响应解析失败: %s: %v", url, err)
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

type tagItem struct {
	Name string `json:"name"`
}

// CheckGitHubTags 分页获取 tags 并提取最新版本。
func CheckGitHubTags(ctx context.Context, client *http.Client, owner, repo, token string, regex *string, checkTestVersions bool) (*string, error) {
	const maxPages = 30
	const perPage = 100
	allTags := []string{}
	var re *regexp.Regexp
	if regex != nil {
		re, _ = regexp.Compile(*regex)
	}
	for page := 1; page <= maxPages; page++ {
		url := TagsPageURL(owner, repo, perPage, page)
		var tags []tagItem
		status, err := getJSON(ctx, client, url, token, &tags)
		if err != nil {
			return nil, err
		}
		if status < 200 || status >= 300 {
			break
		}
		if len(tags) == 0 {
			break
		}
		matchedAny := false
		for _, t := range tags {
			if t.Name == "" {
				continue
			}
			if re != nil && re.MatchString(t.Name) {
				matchedAny = true
			}
			allTags = append(allTags, t.Name)
		}
		if matchedAny {
			break
		}
		if len(tags) < perPage {
			break
		}
	}
	if len(allTags) == 0 {
		return nil, nil
	}
	var best *string
	for _, tag := range allTags {
		var v *string
		if regex != nil {
			v = checker.ExtractVersionWithRegex(tag, *regex)
		} else {
			if !LooksLikeVersion(tag) {
				continue
			}
			c := checker.CleanVersion(tag)
			v = &c
		}
		if v == nil {
			continue
		}
		if !checkTestVersions && version.IsPrerelease(*v) {
			continue
		}
		if best == nil || version.CompareVersions(*best, *v) == version.LessThan {
			best = v
		}
	}
	return best, nil
}

// FillTags 从 existingTags 之后继续用 REST 翻页回填 tags。
func FillTags(ctx context.Context, client *http.Client, owner, repo, token string, existingTags []string, regex *string, maxPages int) []string {
	if len(existingTags) >= maxPages*100 {
		out := make([]string, len(existingTags))
		copy(out, existingTags)
		return out
	}
	const perPage = 100
	allTags := make([]string, 0, len(existingTags)+100)
	allTags = append(allTags, existingTags...)
	startPage := (len(existingTags)+perPage-1)/perPage + 1
	var re *regexp.Regexp
	if regex != nil {
		re, _ = regexp.Compile(*regex)
	}
	for page := startPage; page <= startPage+maxPages-1; page++ {
		var tags []tagItem
		status, err := getJSON(ctx, client, TagsPageURL(owner, repo, perPage, page), token, &tags)
		if err != nil || status < 200 || status >= 300 {
			break
		}
		if len(tags) == 0 {
			break
		}
		matchedAny := false
		for _, t := range tags {
			if t.Name == "" {
				continue
			}
			allTags = append(allTags, t.Name)
			if re != nil && re.MatchString(t.Name) {
				matchedAny = true
			}
		}
		if matchedAny {
			break
		}
		if len(tags) < perPage {
			break
		}
	}
	return allTags
}
