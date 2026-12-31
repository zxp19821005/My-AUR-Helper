// repo_info.go 获取 GitHub 仓库 License 与语言列表。
package github

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
)

// FetchGitHubRepoLicense 返回 License JSON 数组字符串（如 ["MIT"]），无则 nil。
func FetchGitHubRepoLicense(ctx context.Context, client *http.Client, owner, repo, token string) (*string, error) {
	var data struct {
		License struct {
			SpdxID string `json:"spdx_id"`
		} `json:"license"`
	}
	status, err := getJSON(ctx, client, LicenseURL(owner, repo), token, &data)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, nil
	}
	id := data.License.SpdxID
	if id == "" || id == "NOASSERTION" {
		return nil, nil
	}
	b, _ := json.Marshal([]string{id})
	s := string(b)
	return &s, nil
}

// FetchGitHubRepoLanguages 返回按字节数降序的语言名称列表。
func FetchGitHubRepoLanguages(ctx context.Context, client *http.Client, owner, repo, token string) ([]string, error) {
	var data map[string]uint64
	status, err := getJSON(ctx, client, LanguagesURL(owner, repo), token, &data)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return []string{}, nil
	}
	type kv struct {
		name  string
		bytes uint64
	}
	list := make([]kv, 0, len(data))
	for k, v := range data {
		list = append(list, kv{k, v})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].bytes > list[j].bytes })
	names := make([]string, 0, len(list))
	for _, it := range list {
		names = append(names, it.name)
	}
	return names, nil
}
