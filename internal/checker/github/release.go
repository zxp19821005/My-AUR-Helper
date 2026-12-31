// release.go 实现 GitHub latest release 检查与 asset 正则 tags 回退解析。
package github

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
)

const maxCandidateVerify = 30
const maxTagsPages = 60

type releaseJSON struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	Assets  []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

func assetNames(r releaseJSON) []string {
	names := make([]string, 0, len(r.Assets))
	for _, a := range r.Assets {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	return names
}

// CheckGitHubReleaseLatest 获取 latest release 并提取版本。
func CheckGitHubReleaseLatest(ctx context.Context, client *http.Client, owner, repo, token string, regex *string, checkBinary bool, pkgname string) (*string, error) {
	var data releaseJSON
	status, err := getJSON(ctx, client, LatestReleaseURL(owner, repo), token, &data)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, nil
	}
	assets := assetNames(data)
	if checkBinary {
		if regex != nil && !HasLinuxBinary(assets, regex) {
			return ResolveViaTags(ctx, client, owner, repo, token, regex, pkgname)
		}
	}
	if data.TagName == "" {
		return nil, nil
	}
	if checkBinary && regex != nil {
		if v := ExtractVersionFromAssets(assets, *regex); v != nil {
			return v, nil
		}
		c := checker.CleanVersion(data.TagName)
		return &c, nil
	}
	if regex != nil {
		if v := checker.ExtractVersionWithRegex(data.TagName, *regex); v != nil {
			return v, nil
		}
		if v := checker.ExtractVersionWithRegex(data.Name, *regex); v != nil {
			return v, nil
		}
		return CheckGitHubTags(ctx, client, owner, repo, token, regex, true)
	}
	c := checker.CleanVersion(data.TagName)
	return &c, nil
}

// ResolveViaTags 从 tags 筛选候选并逐个校验其 release 资产，首个命中即返回。
func ResolveViaTags(ctx context.Context, client *http.Client, owner, repo, token string, regex *string, pkgname string) (*string, error) {
	var assetRegex, tagRegex *string
	if regex != nil {
		if HasFileExtension(*regex) {
			assetRegex = regex
		} else {
			tagRegex = regex
		}
	}
	allTags := FillTags(ctx, client, owner, repo, token, nil, tagRegex, maxTagsPages)
	if len(allTags) == 0 {
		return nil, nil
	}
	candidates := selectCandidates(allTags, tagRegex, assetRegex)
	if len(candidates) == 0 {
		return nil, nil
	}
	for i := 0; i < len(candidates) && i < maxCandidateVerify; i++ {
		if v := verifyTagAssets(ctx, client, owner, repo, token, candidates[i], assetRegex, pkgname); v != nil {
			return v, nil
		}
	}
	return nil, nil
}

func selectCandidates(allTags []string, tagRegex, assetRegex *string) []string {
	if tagRegex != nil {
		re, err := regexp.Compile(*tagRegex)
		if err != nil {
			return nil
		}
		var out []string
		for _, t := range allTags {
			if re.MatchString(t) {
				out = append(out, t)
			}
		}
		return out
	}
	var ch *ReleaseChannel
	if assetRegex != nil {
		ch = ChannelFromAssetRegex(*assetRegex)
	}
	prefiltered := FilterByChannel(allTags, ch)
	var out []string
	for _, t := range prefiltered {
		if LooksLikeVersion(t) {
			out = append(out, t)
		}
	}
	return out
}

func verifyTagAssets(ctx context.Context, client *http.Client, owner, repo, token, tag string, assetRegex *string, pkgname string) *string {
	var data releaseJSON
	status, err := getJSON(ctx, client, ReleaseTagURL(owner, repo, tag), token, &data)
	if err != nil || status < 200 || status >= 300 {
		return nil
	}
	assets := assetNames(data)
	if len(assets) == 0 {
		return nil
	}
	if !HasLinuxBinary(assets, assetRegex) {
		return nil
	}
	if assetRegex != nil {
		if v := ExtractVersionFromAssets(assets, *assetRegex); v != nil {
			return v
		}
	}
	c := checker.CleanVersion(tag)
	return &c
}

// parseAssetsJSON 供测试/外部使用：解析 assets 数组名称。
func parseAssetsJSON(data []byte) []string {
	var arr []struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(data, &arr)
	out := make([]string, 0, len(arr))
	for _, a := range arr {
		out = append(out, a.Name)
	}
	return out
}
