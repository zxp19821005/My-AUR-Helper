// snapshot.go 解析 GraphQL 仓库快照与版本挑选。
package github

import (
	"encoding/json"

	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

// ReleaseData 是精简 release 数据。
type ReleaseData struct {
	TagName      string
	Name         string
	IsPrerelease bool
	IsDraft      bool
	CreatedAt    string
	Assets       []string
}

// RepoSnapshot 是单个仓库的 GraphQL 快照。
type RepoSnapshot struct {
	Tags      []string
	Releases  []ReleaseData
	License   *string
	Languages []string
}

type gqlRepo struct {
	LicenseInfo *struct {
		SpdxID *string `json:"spdxId"`
	} `json:"licenseInfo"`
	Languages struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"languages"`
	Refs struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"refs"`
	Releases struct {
		Nodes []struct {
			TagName       string `json:"tagName"`
			Name          string `json:"name"`
			IsPrerelease  bool   `json:"isPrerelease"`
			IsDraft       bool   `json:"isDraft"`
			CreatedAt     string `json:"createdAt"`
			ReleaseAssets struct {
				Nodes []struct {
					Name string `json:"name"`
				} `json:"nodes"`
			} `json:"releaseAssets"`
		} `json:"nodes"`
	} `json:"releases"`
}

// ParseSnapshot 把 GraphQL repository 对象解析为快照。
func ParseSnapshot(raw json.RawMessage) RepoSnapshot {
	var r gqlRepo
	_ = json.Unmarshal(raw, &r)
	s := RepoSnapshot{
		Tags:      []string{},
		Releases:  []ReleaseData{},
		Languages: []string{},
	}
	for _, n := range r.Refs.Nodes {
		if n.Name != "" {
			s.Tags = append(s.Tags, n.Name)
		}
	}
	for _, rn := range r.Releases.Nodes {
		assets := make([]string, 0, len(rn.ReleaseAssets.Nodes))
		for _, a := range rn.ReleaseAssets.Nodes {
			if a.Name != "" {
				assets = append(assets, a.Name)
			}
		}
		s.Releases = append(s.Releases, ReleaseData{
			TagName: rn.TagName, Name: rn.Name, IsPrerelease: rn.IsPrerelease,
			IsDraft: rn.IsDraft, CreatedAt: rn.CreatedAt, Assets: assets,
		})
	}
	for _, n := range r.Languages.Nodes {
		if n.Name != "" {
			s.Languages = append(s.Languages, n.Name)
		}
	}
	if r.LicenseInfo != nil && r.LicenseInfo.SpdxID != nil {
		id := *r.LicenseInfo.SpdxID
		if id != "" && id != "NOASSERTION" {
			s.License = &id
		}
	}
	return s
}

// BatchItem 是单个 GitHub 软件包的批量检查输入。
type BatchItem struct {
	Pkgname             string
	SoftwareID          int64
	Owner               string
	Repo                string
	CheckTestVersions   bool
	CheckBinaryFiles    bool
	VersionExtractRegex *string
}

// BatchOutcome 是批量检查结果。
type BatchOutcome struct {
	Pkgname       string
	SoftwareID    int64
	Version       *string
	License       *string
	LanguageNames []string
}

// RepoCache 保存仓库快照与完整 tag 列表。
type RepoCache struct {
	Snapshot RepoSnapshot
	AllTags  []string
}

func maxByVercmp(current *string, candidate string) *string {
	if current == nil {
		return &candidate
	}
	if version.CompareVersions(*current, candidate) == version.LessThan {
		return &candidate
	}
	return current
}

func tagsMaxVersion(tags []string, regex *string, includePrerelease bool, maxSearch int) *string {
	limit := len(tags)
	if maxSearch > 0 && maxSearch < limit {
		limit = maxSearch
	}
	var best *string
	for i := 0; i < limit; i++ {
		tag := tags[i]
		if !includePrerelease && version.IsPrerelease(tag) {
			continue
		}
		var v *string
		if regex != nil {
			v = checker.ExtractVersionWithRegex(tag, *regex)
		} else if LooksLikeVersion(tag) {
			c := checker.CleanVersion(tag)
			v = &c
		}
		if v != nil {
			best = maxByVercmp(best, *v)
		}
	}
	return best
}

func releasesMaxVersion(releases []ReleaseData, regex *string, includePrerelease bool) *string {
	var best *string
	for _, r := range releases {
		if r.IsDraft || (!includePrerelease && r.IsPrerelease) {
			continue
		}
		var v *string
		if regex != nil {
			v = checker.ExtractVersionWithRegex(r.TagName, *regex)
			if v == nil {
				v = checker.ExtractVersionWithRegex(r.Name, *regex)
			}
		} else {
			c := checker.CleanVersion(r.TagName)
			v = &c
		}
		if v != nil {
			best = maxByVercmp(best, *v)
		}
	}
	return best
}

// SelectVersion 按软件包选项从仓库快照中挑选上游版本。
func SelectVersion(snap *RepoSnapshot, item *BatchItem, allTags []string) *string {
	regex := item.VersionExtractRegex
	isAssetRegex := regex != nil && HasFileExtension(*regex)
	tagsToScan := snap.Tags
	if allTags != nil {
		tagsToScan = allTags
	}

	if item.CheckTestVersions {
		var best *string
		for _, r := range snap.Releases {
			if r.IsDraft || isAssetRegex {
				continue
			}
			var v *string
			if regex != nil {
				v = checker.ExtractVersionWithRegex(r.TagName, *regex)
				if v == nil {
					v = checker.ExtractVersionWithRegex(r.Name, *regex)
				}
			} else {
				c := checker.CleanVersion(r.TagName)
				v = &c
			}
			if v != nil {
				best = maxByVercmp(best, *v)
			}
		}
		if best != nil {
			return best
		}
		return tagsMaxVersion(tagsToScan, regex, true, 0)
	}

	if item.CheckBinaryFiles {
		sorted := make([]ReleaseData, 0, len(snap.Releases))
		for _, r := range snap.Releases {
			if !r.IsDraft {
				sorted = append(sorted, r)
			}
		}
		// createdAt 降序；同时间按 tag_name 升序，最后取后者即字典序较大者
		for i := 1; i < len(sorted); i++ {
			for j := i; j > 0; j-- {
				a, b := sorted[j-1], sorted[j]
				less := b.CreatedAt < a.CreatedAt || (b.CreatedAt == a.CreatedAt && a.TagName > b.TagName)
				if !less {
					break
				}
				sorted[j-1], sorted[j] = sorted[j], sorted[j-1]
			}
		}
		for _, r := range sorted {
			if HasLinuxBinary(r.Assets, regex) {
				if regex != nil {
					if v := ExtractVersionFromAssets(r.Assets, *regex); v != nil {
						return v
					}
				}
				c := checker.CleanVersion(r.TagName)
				return &c
			}
		}
		return tagsMaxVersion(tagsToScan, regex, false, 0)
	}

	var latest *ReleaseData
	for i := range snap.Releases {
		r := &snap.Releases[i]
		if r.IsDraft || r.IsPrerelease {
			continue
		}
		if latest == nil || r.CreatedAt > latest.CreatedAt || (r.CreatedAt == latest.CreatedAt && r.TagName > latest.TagName) {
			latest = r
		}
	}
	if latest != nil {
		if regex != nil {
			if v := checker.ExtractVersionWithRegex(latest.TagName, *regex); v != nil {
				return v
			}
			if v := checker.ExtractVersionWithRegex(latest.Name, *regex); v != nil {
				return v
			}
			if v := releasesMaxVersion(snap.Releases, regex, true); v != nil {
				return v
			}
			return tagsMaxVersion(tagsToScan, regex, true, 0)
		}
		c := checker.CleanVersion(latest.TagName)
		return &c
	}
	return tagsMaxVersion(tagsToScan, regex, false, 0)
}
