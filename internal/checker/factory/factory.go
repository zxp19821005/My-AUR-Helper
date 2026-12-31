// factory.go 按检查器类型构造对应实现。
package factory

import (
	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
	"github.com/zxp19821005/My-AUR-Helper/internal/checker/github"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// CheckerSettings 汇总各平台 Token。
type CheckerSettings struct {
	GitHubToken string
	GiteeToken  string
	GitLabToken string
}

// GetChecker 根据检查器类型创建实例。
func GetChecker(t model.CheckerType, s CheckerSettings) checker.VersionChecker {
	switch t {
	case model.CheckerGitHubTags:
		return github.GitHubTagsChecker{Token: s.GitHubToken}
	case model.CheckerGitHubAPI:
		return github.GitHubAPIChecker{Token: s.GitHubToken}
	case model.CheckerGitee:
		return checker.GiteeChecker{Token: s.GiteeToken}
	case model.CheckerGitLab:
		return checker.GitLabChecker{Token: s.GitLabToken}
	case model.CheckerRedirect:
		return checker.RedirectChecker{}
	case model.CheckerHTTP:
		return checker.HttpChecker{}
	case model.CheckerBrowser:
		return checker.BrowserChecker{}
	default:
		return checker.ManualChecker{}
	}
}
