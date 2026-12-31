// types_extra.go 定义仪表盘、枚举表、代理测试、软件更新与软件详情的模型。
package model

// DashboardStats 是仪表盘统计结果（一次聚合查询返回所有模块计数）。
type DashboardStats struct {
	PkgTotal      int64 `json:"pkg_total"`
	PkgUpdated    int64 `json:"pkg_updated"`
	PkgOutdated   int64 `json:"pkg_outdated"`
	BackupTotal   int64 `json:"backup_total"`
	CacheTotal    int64 `json:"cache_total"`
	ProxyTotal    int64 `json:"proxy_total"`
	ProxyActive   int64 `json:"proxy_active"`
	LicenseTotal  int64 `json:"license_total"`
	LanguageTotal int64 `json:"language_total"`
}

// EnumLicense 对应 enum_licenses 表。
type EnumLicense struct {
	ID       int64  `json:"id"`
	SPDXID   string `json:"spdx_id"`
	FullName string `json:"full_name"`
}

// EnumProgrammingLanguage 对应 enum_programming_languages 表。
type EnumProgrammingLanguage struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	ShortName       *string `json:"short_name"`
	DependsKeywords string  `json:"depends_keywords"`
	ExcludeKeywords string  `json:"exclude_keywords"`
	IsFallback      bool    `json:"is_fallback"`
}

// ProxyTest 对应 proxies_test 表的一条测试记录。
type ProxyTest struct {
	ID             int64   `json:"id"`
	ProxyID        int64   `json:"proxy_id"`
	TestTime       *string `json:"test_time"`
	AvgLatency     *int64  `json:"avg_latency"`
	SuccessCount   int64   `json:"success_count"`
	FailCount      int64   `json:"fail_count"`
	LastTestStatus *string `json:"last_test_status"`
}

// SoftwareDetail 是软件详情页的完整数据（software_info + aur_info + upstream_info）。
type SoftwareDetail struct {
	SoftwareInfo
	AurVersion          *string `json:"aur_version"`
	AurLastUpdated      *int64  `json:"aur_last_updated"`
	AurPkgdesc          *string `json:"aur_pkgdesc"`
	Depends             *string `json:"depends"`
	MakeDepends         *string `json:"makedepends"`
	OptDepends          *string `json:"optdepends"`
	AurLicenseName      *string `json:"aur_license_name"`
	UpstreamVersion     *string `json:"upstream_version"`
	UpstreamLastChecked *int64  `json:"upstream_last_checked"`
	UpstreamLicenseName *string `json:"upstream_license_name"`
}

// SoftwareUpdateStatus 是软件更新工作台的写回状态。
type SoftwareUpdateStatus string

const (
	UpdatePending      SoftwareUpdateStatus = "pending"
	UpdateLocalUpdated SoftwareUpdateStatus = "local_updated"
	UpdateMissing      SoftwareUpdateStatus = "missing"
	UpdateNoUpstream   SoftwareUpdateStatus = "no_upstream"
)

// UpdateCandidateRow 是软件更新候选项的跨表只读查询结果。
type UpdateCandidateRow struct {
	SoftwareID      int64
	Pkgname         string
	AurVersion      *string
	OutOfDate       bool
	UpstreamVersion *string
	LastChecked     *int64
}

// SoftwareUpdateItem 是软件更新工作台列表行。
type SoftwareUpdateItem struct {
	SoftwareID      int64                `json:"software_id"`
	Pkgname         string               `json:"pkgname"`
	AurVersion      *string              `json:"aur_version"`
	UpstreamVersion *string              `json:"upstream_version"`
	TargetVersion   string               `json:"target_version"`
	LocalPkgver     *string              `json:"local_pkgver"`
	LocalPkgrel     *string              `json:"local_pkgrel"`
	PkgbuildPath    *string              `json:"pkgbuild_path"`
	AurOutOfDate    bool                 `json:"aur_out_of_date"`
	Status          SoftwareUpdateStatus `json:"status"`
	LastChecked     *int64               `json:"last_checked"`
}

// SoftwareUpdatePreview 是 dry-run 预览条目（不执行任何写操作）。
type SoftwareUpdatePreview struct {
	Pkgname      string  `json:"pkgname"`
	PkgbuildPath string  `json:"pkgbuild_path"`
	OldPkgver    string  `json:"old_pkgver"`
	NewPkgver    string  `json:"new_pkgver"`
	OldPkgrel    string  `json:"old_pkgrel"`
	NewPkgrel    string  `json:"new_pkgrel"`
	Diff         string  `json:"diff"`
	Error        *string `json:"error"`
}

// SoftwareUpdateApplyResult 是单个软件包的写回结果。
type SoftwareUpdateApplyResult struct {
	Pkgname    string  `json:"pkgname"`
	Success    bool    `json:"success"`
	Message    string  `json:"message"`
	BackupPath *string `json:"backup_path"`
}
