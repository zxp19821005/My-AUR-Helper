// pkgbuild.go 解析本地 AUR PKGBUILD 并推断包类型、检查器与上游地址。
package service

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

var (
	rePkgname  = regexp.MustCompile(`^pkgname=([a-zA-Z0-9@._+-]+)`)
	rePkgver   = regexp.MustCompile(`^pkgver=(.+)`)
	reURL      = regexp.MustCompile(`^url="([^"]*)"`)
	reGHURL    = regexp.MustCompile(`^_ghurl="([^"]*)"`)
	reGiteeURL = regexp.MustCompile(`^_giteeurl="([^"]*)"`)
	reGitlab   = regexp.MustCompile(`^_gitlaburl="([^"]*)"`)
	reDLURL    = regexp.MustCompile(`^_dlurl="([^"]*)"`)
	reSourceGH = regexp.MustCompile(`github\.com/([^/\s"')]+/[^/\s"')]+)`)
)

// ParsedPkgbuild 是 PKGBUILD 的解析与推断结果。
type ParsedPkgbuild struct {
	Pkgname           string
	Pkgver            string
	UpstreamURL       *string
	PackageType       model.PackageType
	CheckerType       model.CheckerType
	CheckTestVersions bool
	CheckBinaryFiles  bool
	AutoCheckEnabled  bool
}

// inferCheckerType 按上游 URL 域名推断检查器类型，默认 GitHubAPI。
func inferCheckerType(upstream string) model.CheckerType {
	lower := strings.ToLower(upstream)
	switch {
	case strings.Contains(lower, "github.com"):
		return model.CheckerGitHubAPI
	case strings.Contains(lower, "gitee.com"):
		return model.CheckerGitee
	case strings.Contains(lower, "gitlab.com"):
		return model.CheckerGitLab
	default:
		return model.CheckerGitHubAPI
	}
}

// packageTypeFromName 按包名后缀推断包类型。
func packageTypeFromName(pkgname string) model.PackageType {
	switch {
	case strings.HasSuffix(pkgname, "-bin"):
		return model.PackageBinary
	case strings.HasSuffix(pkgname, "-git"):
		return model.PackageGit
	case strings.HasSuffix(pkgname, "-appimage"):
		return model.PackageAppImage
	default:
		return model.PackageCompiled
	}
}

// trimQuotes 去掉首尾成对引号。
func trimQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

// ParsePKGBUILD 逐行解析 PKGBUILD 内容并推断软件包属性。
//
// 上游地址优先级：_ghurl > _giteeurl > _gitlaburl > _dlurl > url > source 中的 GitHub 仓库。
func ParsePKGBUILD(content, dirName string) *ParsedPkgbuild {
	p := &ParsedPkgbuild{AutoCheckEnabled: false}
	var urlVal, ghVal, giteeVal, gitlabVal, dlVal, sourceRepo string
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if m := rePkgname.FindStringSubmatch(line); m != nil {
			p.Pkgname = m[1]
		}
		if m := rePkgver.FindStringSubmatch(line); m != nil {
			p.Pkgver = trimQuotes(m[1])
		}
		if m := reURL.FindStringSubmatch(line); m != nil {
			urlVal = m[1]
		}
		if m := reGHURL.FindStringSubmatch(line); m != nil {
			ghVal = m[1]
		}
		if m := reGiteeURL.FindStringSubmatch(line); m != nil {
			giteeVal = m[1]
		}
		if m := reGitlab.FindStringSubmatch(line); m != nil {
			gitlabVal = m[1]
		}
		if m := reDLURL.FindStringSubmatch(line); m != nil {
			dlVal = m[1]
		}
		if strings.HasPrefix(line, "source=") && sourceRepo == "" {
			if m := reSourceGH.FindStringSubmatch(line); m != nil {
				sourceRepo = strings.TrimSuffix(m[1], ".git")
			}
		}
	}
	if p.Pkgname == "" {
		p.Pkgname = dirName
	}
	upstream := ""
	for _, cand := range []string{ghVal, giteeVal, gitlabVal, dlVal, urlVal} {
		if strings.TrimSpace(cand) != "" {
			upstream = strings.TrimSpace(cand)
			break
		}
	}
	if upstream == "" && sourceRepo != "" {
		upstream = "https://github.com/" + sourceRepo
	}
	if upstream != "" {
		p.UpstreamURL = &upstream
	}

	p.PackageType = packageTypeFromName(p.Pkgname)
	checker := inferCheckerType(upstream)
	if p.PackageType == model.PackageGit {
		checker = model.CheckerGitHubAPI
	} else if p.PackageType == model.PackageCompiled && checker == model.CheckerGitHubAPI {
		checker = model.CheckerGitHubTags
	}
	p.CheckerType = checker

	lowerVer := strings.ToLower(p.Pkgver)
	for _, kw := range []string{"beta", "alpha", "rc", "dev", "pre"} {
		if strings.Contains(lowerVer, kw) {
			p.CheckTestVersions = true
			break
		}
	}
	p.CheckBinaryFiles = p.PackageType == model.PackageBinary || p.PackageType == model.PackageAppImage
	return p
}

// PkgbuildSyncResult 汇总本地 PKGBUILD 同步结果。
type PkgbuildSyncResult struct {
	Synced  int
	Created int
	Updated int
	Failed  int
	Skipped int
	Errors  []string
}

// SyncFromPkgbuild 扫描本地 AUR 包目录并同步 PKGBUILD 推断字段。
// filterPkgname 非空时只同步该包。已有记录始终取 PKGBUILD 的推断字段，保留用户上游配置。
func SyncFromPkgbuild(st *store.Store, rootDir, filterPkgname string) (*PkgbuildSyncResult, error) {
	res := &PkgbuildSyncResult{}
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return res, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pkgbuildPath := filepath.Join(rootDir, entry.Name(), "PKGBUILD")
		data, err := os.ReadFile(pkgbuildPath)
		if err != nil {
			res.Skipped++
			continue
		}
		parsed := ParsePKGBUILD(string(data), entry.Name())
		if filterPkgname != "" && parsed.Pkgname != filterPkgname {
			continue
		}
		existing, err := st.GetSoftwareByName(parsed.Pkgname)
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, parsed.Pkgname+": "+err.Error())
			continue
		}
		var sw model.SoftwareInfo
		if existing == nil {
			sw = model.SoftwareInfo{
				Pkgname:           parsed.Pkgname,
				UpstreamURL:       parsed.UpstreamURL,
				PackageTypeID:     parsed.PackageType,
				CheckerTypeID:     parsed.CheckerType,
				CheckTestVersions: parsed.CheckTestVersions,
				CheckBinaryFiles:  parsed.CheckBinaryFiles,
				AutoCheckEnabled:  parsed.AutoCheckEnabled,
				LanguageIDs:       []int64{},
			}
		} else {
			sw = *existing
			sw.PackageTypeID = parsed.PackageType
			sw.CheckTestVersions = parsed.CheckTestVersions
			sw.CheckBinaryFiles = parsed.CheckBinaryFiles
			sw.AutoCheckEnabled = parsed.AutoCheckEnabled
			hasUpstream := existing.UpstreamURL != nil && strings.TrimSpace(*existing.UpstreamURL) != ""
			if !hasUpstream {
				sw.UpstreamURL = parsed.UpstreamURL
				sw.CheckerTypeID = parsed.CheckerType
			}
		}
		if err := st.UpsertSoftware(&sw); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, parsed.Pkgname+": "+err.Error())
			continue
		}
		res.Synced++
		if existing == nil {
			res.Created++
		} else {
			res.Updated++
		}
	}
	return res, nil
}
