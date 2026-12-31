// gitlab.go 实现 GitLab release 检查器。
package checker

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
)

// GitLabChecker 通过 GitLab API 最新 release 提取版本。
type GitLabChecker struct{ Token string }

// Name 返回检查器名称。
func (GitLabChecker) Name() string { return "gitlab" }

// Check 请求 GitLab release permalink/latest 并提取 tag_name。
func (c GitLabChecker) Check(ctx context.Context, client *http.Client, upstreamURL, pkgname string, regex *string, _ CheckOptions) (*CheckResult, error) {
	if upstreamURL == "" {
		return &CheckResult{}, nil
	}
	if client == nil {
		client = httpclient.Shared()
	}
	trimmed := strings.TrimSuffix(strings.TrimRight(upstreamURL, "/"), ".git")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 2 {
		return &CheckResult{}, nil
	}
	owner, repo := parts[len(parts)-2], parts[len(parts)-1]
	apiURL := "https://gitlab.com/api/v4/projects/" + owner + "%2F" + repo + "/releases/permalink/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "my-aur-helper/0.1")
	if c.Token != "" {
		req.Header.Set("PRIVATE-TOKEN", c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &CheckResult{}, nil
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	var version *string
	if tag, ok := data["tag_name"].(string); ok {
		v := CleanVersion(tag)
		if regex != nil {
			if m := ExtractVersionWithRegex(tag, *regex); m != nil {
				v = *m
			}
		}
		version = &v
	}
	return FinishCheck(pkgname, version, nil, []string{}, MissingSilence, upstreamURL), nil
}
