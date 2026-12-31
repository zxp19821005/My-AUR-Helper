// helpers.go 提供检查器结果收尾与日志策略（对应旧版 finish_check）。
package checker

import "log"

// MissingVersionLog 表示未找到版本时的日志策略。
type MissingVersionLog int

const (
	MissingDebug MissingVersionLog = iota
	MissingSilence
	MissingWarnURL
)

// FinishCheck 显式组装 CheckResult，保留全部字段并按策略记录日志。
func FinishCheck(pkgname string, version, license *string, languageNames []string, missing MissingVersionLog, upstreamURL string) *CheckResult {
	if languageNames == nil {
		languageNames = []string{}
	}
	if version != nil {
		log.Printf("[版本检查] 检查完成: %s -> 上游版本=%s", pkgname, *version)
	} else {
		switch missing {
		case MissingDebug:
			log.Printf("[版本检查] 检查完成: %s -> 未找到上游版本", pkgname)
		case MissingWarnURL:
			log.Printf("[版本检查] 未能从重定向 URL 提取版本: %s", upstreamURL)
		}
	}
	return &CheckResult{Version: version, License: license, LanguageNames: languageNames}
}
