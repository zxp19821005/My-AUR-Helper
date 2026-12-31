// binary.go 提供 GitHub release 资产的 Linux 平台判定与版本提取。
package github

import (
	"regexp"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/checker"
)

func isNotLinuxPlatform(name string) bool {
	lower := strings.ToLower(name)
	return strings.Contains(lower, "darwin") || strings.Contains(lower, "macos") || strings.Contains(lower, "windows")
}

// HasLinuxBinary 判断资产列表是否含匹配过滤器的 Linux 平台文件。
func HasLinuxBinary(assets []string, assetFilter *string) bool {
	if assetFilter != nil {
		if re, err := regexp.Compile(*assetFilter); err == nil {
			for _, a := range assets {
				if !isNotLinuxPlatform(a) && re.MatchString(a) {
					return true
				}
			}
			return false
		}
	}
	for _, a := range assets {
		if !isNotLinuxPlatform(a) {
			return true
		}
	}
	return false
}

// ExtractVersionFromAssets 从首个匹配过滤器的非 Windows/macOS 资产名中提取版本。
func ExtractVersionFromAssets(assets []string, assetFilter string) *string {
	re, err := regexp.Compile(assetFilter)
	if err != nil {
		return nil
	}
	for _, a := range assets {
		if !isNotLinuxPlatform(a) && re.MatchString(a) {
			if v := checker.ExtractVersionWithRegex(a, assetFilter); v != nil {
				return v
			}
		}
	}
	return nil
}
