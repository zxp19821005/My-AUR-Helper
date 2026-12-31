// query.go 构建 GitHub GraphQL 批量查询并执行分块请求（T064–T067）。
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
)

// RefsPageLimit 是 refs connection 单页上限（GitHub schema 硬限制 100）。
const RefsPageLimit = 100

// MaxReposPerQuery 每个 GraphQL 分块最多仓库数。
const MaxReposPerQuery = 10

// BuildQuery 构建 alias 批量 GraphQL 查询。
//
// schema 硬约束：refs 排序仅支持 TAG_COMMIT_DATE（无 CREATED_AT），Ref 无 pushedAt，
// refs first 上限 100，否则整个 repository 置 null。
func BuildQuery(repos [][2]string) string {
	blocks := ""
	for i, r := range repos {
		ownerJSON, _ := json.Marshal(r[0])
		repoJSON, _ := json.Marshal(r[1])
		blocks += fmt.Sprintf(
			"r%d: repository(owner: %s, name: %s) { "+
				"licenseInfo { spdxId } "+
				"languages(first: 5, orderBy: { field: SIZE, direction: DESC }) { nodes { name } } "+
				"refs(first: %d, refPrefix: \"refs/tags/\", orderBy: { field: TAG_COMMIT_DATE, direction: DESC }) { nodes { name } } "+
				"releases(first: 50, orderBy: { field: CREATED_AT, direction: DESC }) { "+
				"nodes { tagName name isPrerelease isDraft createdAt "+
				"releaseAssets(first: 12) { nodes { name } } } } "+
				"}",
			i, ownerJSON, repoJSON, RefsPageLimit,
		)
	}
	return "query { " + blocks + " }"
}

// QueryChunk 执行一次 GraphQL 分块查询，返回 alias -> 仓库对象（跳过 null 项）。
func QueryChunk(ctx context.Context, client *http.Client, repos [][2]string, token string) map[string]json.RawMessage {
	if client == nil {
		client = httpclient.Shared()
	}
	payload, _ := json.Marshal(map[string]string{"query": BuildQuery(repos)})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, GraphQLURL(), bytes.NewReader(payload))
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "my-aur-helper/0.1")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		logging.Warnf("github", "GraphQL 请求异常: %v", err)
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		logging.Warnf("github", "GraphQL 响应读取失败: %v", err)
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reason := githubAPIMessage(body)
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			logging.Warnf("github", "GraphQL 批量查询失败 HTTP %d（可能触发限流）: %s", resp.StatusCode, reason)
		} else {
			logging.Warnf("github", "GraphQL 批量查询失败 HTTP %d: %s", resp.StatusCode, reason)
		}
		return nil
	}
	var top struct {
		Data   map[string]json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &top); err != nil {
		logging.Warnf("github", "GraphQL 响应解析失败: %v", err)
		return nil
	}
	if len(top.Errors) > 0 {
		msgs := make([]string, 0, len(top.Errors))
		for _, e := range top.Errors {
			if e.Message != "" {
				msgs = append(msgs, e.Message)
			}
		}
		if len(msgs) > 0 {
			logging.Warnf("github", "GraphQL 返回错误: %s", strings.Join(msgs, "; "))
		}
	}
	if top.Data == nil {
		if top.Message != "" {
			logging.Warnf("github", "GraphQL 请求失败: %s", top.Message)
		}
		return nil
	}
	out := make(map[string]json.RawMessage, len(top.Data))
	for k, v := range top.Data {
		if len(v) == 0 || string(v) == "null" {
			continue
		}
		out[k] = v
	}
	return out
}
