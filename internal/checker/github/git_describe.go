// git_describe.go 通过 GitHub REST API 生成 -git 包的 git describe 版本串。
package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// CheckGitHubGitDescribe 生成 {tag}.r{count}.g{hash} 或 r{count}.{hash}。
func CheckGitHubGitDescribe(ctx context.Context, client *http.Client, owner, repo, token, pkgname string) (*string, error) {
	var tags []struct {
		Name   string `json:"name"`
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	status, err := getJSON(ctx, client, TagsFirstURL(owner, repo, 1), token, &tags)
	if err != nil {
		return nil, err
	}
	latestTag := ""
	if status >= 200 && status < 300 && len(tags) > 0 {
		latestTag = tags[0].Name
	}

	var repoData struct {
		DefaultBranch string `json:"default_branch"`
	}
	status, err = getJSON(ctx, client, RepoURL(owner, repo), token, &repoData)
	if err != nil {
		return nil, err
	}
	defaultBranch := "main"
	if status >= 200 && status < 300 && repoData.DefaultBranch != "" {
		defaultBranch = repoData.DefaultBranch
	}

	var commits []struct {
		SHA string `json:"sha"`
	}
	status, err = getJSON(ctx, client, CommitsURL(owner, repo, defaultBranch), token, &commits)
	if err != nil {
		return nil, err
	}
	hash := ""
	if status >= 200 && status < 300 && len(commits) > 0 && len(commits[0].SHA) >= 7 {
		hash = commits[0].SHA[:7]
	}

	if latestTag != "" && hash != "" {
		count := getCommitCountSinceTag(ctx, client, owner, repo, token, latestTag, defaultBranch)
		var v string
		if count >= 0 {
			v = fmt.Sprintf("%s.r%d.g%s", latestTag, count, hash)
		} else {
			v = fmt.Sprintf("%s.r0.g%s", latestTag, hash)
		}
		return &v, nil
	}
	if hash != "" {
		total := getTotalCommitCount(ctx, client, owner, repo, token, defaultBranch)
		var v string
		if total >= 0 {
			v = fmt.Sprintf("r%d.%s", total, hash)
		} else {
			v = fmt.Sprintf("r0.%s", hash)
		}
		return &v, nil
	}
	return nil, nil
}

func getCommitCountSinceTag(ctx context.Context, client *http.Client, owner, repo, token, tag, branch string) int {
	var tags []struct {
		Name   string `json:"name"`
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	status, err := getJSON(ctx, client, TagsFirstURL(owner, repo, 100), token, &tags)
	if err != nil || status < 200 || status >= 300 {
		return -1
	}
	tagCommit := ""
	for _, t := range tags {
		if t.Name == tag {
			tagCommit = t.Commit.SHA
			break
		}
	}
	if tagCommit == "" {
		return -1
	}
	var data struct {
		AheadBy *int `json:"ahead_by"`
	}
	status, err = getJSON(ctx, client, CompareURL(owner, repo, tagCommit, branch), token, &data)
	if err != nil || status < 200 || status >= 300 || data.AheadBy == nil {
		return -1
	}
	return *data.AheadBy
}

func getTotalCommitCount(ctx context.Context, client *http.Client, owner, repo, token, branch string) int {
	req, err := newGitHubRequest(ctx, http.MethodGet, CommitsURL(owner, repo, branch), token)
	if err != nil {
		return -1
	}
	resp, err := client.Do(req)
	if err != nil {
		return -1
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	link := resp.Header.Get("Link")
	if link == "" {
		return -1
	}
	for _, part := range strings.Split(link, ",") {
		if !strings.Contains(part, `rel="last"`) {
			continue
		}
		if idx := strings.Index(part, "?"); idx >= 0 {
			for _, kv := range strings.Split(part[idx+1:], "&") {
				if strings.HasPrefix(kv, "page=") {
					n, err := strconv.Atoi(strings.TrimRight(kv[5:], ">; "))
					if err == nil {
						return n
					}
				}
			}
		}
	}
	return -1
}
