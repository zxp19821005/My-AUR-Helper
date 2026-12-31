// domain.go 定义内存缓存域（Settings / Licenses / Languages）。
package cache

// Domain 是缓存域标识。
type Domain string

const (
	DomainSettings  Domain = "settings"
	DomainLicenses  Domain = "licenses"
	DomainLanguages Domain = "languages"
)

// AllDomains 返回全部缓存域（遍历初始化/统计用）。
func AllDomains() []Domain {
	return []Domain{DomainSettings, DomainLicenses, DomainLanguages}
}

// FileName 返回磁盘文件名（不含扩展名，白名单映射）。
func (d Domain) FileName() string {
	switch d {
	case DomainSettings:
		return "settings"
	case DomainLicenses:
		return "licenses"
	case DomainLanguages:
		return "languages"
	default:
		return string(d)
	}
}

// Persistent 该域是否允许落盘（Settings 含 token，不落盘）。
func (d Domain) Persistent() bool {
	return d != DomainSettings
}

// Label 返回中文展示名。
func (d Domain) Label() string {
	switch d {
	case DomainSettings:
		return "系统设置"
	case DomainLicenses:
		return "License 枚举"
	case DomainLanguages:
		return "编程语言枚举"
	default:
		return string(d)
	}
}
