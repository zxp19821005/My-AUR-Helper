// model.go 定义与旧版 SQLite 模型对齐的核心数据类型与枚举映射。
package model

// CheckerType 版本检查器类型（对应 software_info.checker_type_id）。
type CheckerType int

const (
	CheckerGitHubTags CheckerType = 1
	CheckerGitHubAPI  CheckerType = 2
	CheckerGitee      CheckerType = 3
	CheckerGitLab     CheckerType = 4
	CheckerRedirect   CheckerType = 5
	CheckerHTTP       CheckerType = 6
	CheckerManual     CheckerType = 7
	CheckerBrowser    CheckerType = 8
)

// CheckerTypeFromID 按旧版规则转换 ID，未知 ID 回落 Manual。
func CheckerTypeFromID(id int) CheckerType {
	switch id {
	case 1, 2, 3, 4, 5, 6, 7, 8:
		return CheckerType(id)
	default:
		return CheckerManual
	}
}

// IsGitHub 判断是否为 GitHub 检查器。
func (c CheckerType) IsGitHub() bool {
	return c == CheckerGitHubTags || c == CheckerGitHubAPI
}

// PackageType 包类型（对应 software_info.package_type_id）。
type PackageType int

const (
	PackageCompiled PackageType = 1
	PackageBinary   PackageType = 2
	PackageGit      PackageType = 3
	PackageAppImage PackageType = 4
)

// PackageTypeFromID 按旧版规则转换 ID，未知 ID 回落 Compiled。
func PackageTypeFromID(id int) PackageType {
	switch id {
	case 1, 2, 3, 4:
		return PackageType(id)
	default:
		return PackageCompiled
	}
}

// UpstreamUrlStatus 上游 URL 验证状态。
type UpstreamUrlStatus string

const (
	URLStatusOK              UpstreamUrlStatus = "ok"
	URLStatusNotFound        UpstreamUrlStatus = "not_found"
	URLStatusForbidden       UpstreamUrlStatus = "forbidden"
	URLStatusRedirected      UpstreamUrlStatus = "redirected"
	URLStatusServerError     UpstreamUrlStatus = "server_error"
	URLStatusTimeout         UpstreamUrlStatus = "timeout"
	URLStatusConnectionError UpstreamUrlStatus = "connection_error"
	URLStatusOtherError      UpstreamUrlStatus = "other_error"
)

// ParseUpstreamURLStatus 将字符串解析为状态，未知值回落 other_error。
func ParseUpstreamURLStatus(s string) UpstreamUrlStatus {
	switch UpstreamUrlStatus(s) {
	case URLStatusOK, URLStatusNotFound, URLStatusForbidden, URLStatusRedirected,
		URLStatusServerError, URLStatusTimeout, URLStatusConnectionError:
		return UpstreamUrlStatus(s)
	default:
		return URLStatusOtherError
	}
}

// ProxyType 代理类型。
type ProxyType string

const (
	ProxyDownload ProxyType = "download"
	ProxyClone    ProxyType = "clone"
	ProxyRaw      ProxyType = "raw"
	ProxySSH      ProxyType = "ssh"
)

// ParseProxyType 将字符串解析为代理类型，未知值回落 download。
func ParseProxyType(s string) ProxyType {
	switch ProxyType(s) {
	case ProxyDownload, ProxyClone, ProxyRaw, ProxySSH:
		return ProxyType(s)
	default:
		return ProxyDownload
	}
}

// SoftwareInfo 对应 software_info 表。
type SoftwareInfo struct {
	SoftwareID          int64
	Pkgname             string
	UpstreamURL         *string
	PackageTypeID       PackageType
	CheckerTypeID       CheckerType
	IsOutdated          bool
	CheckTestVersions   bool
	CheckBinaryFiles    bool
	AutoCheckEnabled    bool
	SkipCheckUpstream   bool
	LanguageIDs         []int64
	VersionExtractRegex *string
}

// AurInfo 对应 aur_info 表。
type AurInfo struct {
	SoftwareID    int64
	Pkgdesc       *string
	AurVersion    *string
	LicenseID     *string
	LastUpdated   *int64
	Depends       *string
	MakeDepends   *string
	OptDepends    *string
	OutOfDate     *bool
	LastSyncError *string
}

// UpstreamInfo 对应 upstream_info 表。
type UpstreamInfo struct {
	SoftwareID        int64
	UpstreamVersion   *string
	UpstreamLicenseID *string
	LastChecked       *int64
	UpstreamURLStatus *UpstreamUrlStatus
	LastCheckError    *string
}

// BackupSoftware 对应 backup_software 表。
type BackupSoftware struct {
	ID           int64
	Name         string
	Filename     string
	Epoch        int64
	Pkgver       string
	Pkgrel       string
	Arch         string
	Subdirectory *string
	FullPath     string
}

// CacheSoftware 对应 cache_software 表。
type CacheSoftware struct {
	ID             int64
	Name           string
	Filename       string
	Epoch          int64
	Pkgver         string
	Pkgrel         string
	Arch           string
	CacheDirectory string
	FullPath       string
}

// Setting 对应 settings 表。
type Setting struct {
	ID          int64
	Key         string
	Value       string
	Description *string
	Category    string
	CreatedAt   *string
}

// GitHubTagCache 对应 github_tag_cache 表。
type GitHubTagCache struct {
	Owner         string
	Repo          string
	LastSyncedAt  int64
	TagCount      int
	DataJSON      string
	CachedVersion *string
}

// ProxyInfo 对应 proxies_info 表（含测试统计）。
type ProxyInfo struct {
	ProxyID             int64
	ProxyName           string
	ProxyType           ProxyType
	URL                 string
	IsActive            bool
	SuccessCount        int64
	FailCount           int64
	AvgLatency          *int64
	LastTestStatus      *string
	StripTargetProtocol bool
}

// SoftwareListEntry 是软件列表视图条目（software_info + aur_info + upstream_info）。
type SoftwareListEntry struct {
	SoftwareID          int64
	Pkgname             string
	PackageTypeID       PackageType
	CheckerTypeID       CheckerType
	IsOutdated          bool
	AurVersion          *string
	AurLastUpdated      *int64
	UpstreamVersion     *string
	UpstreamLastChecked *int64
	UpstreamURL         *string
	UpstreamURLStatus   *UpstreamUrlStatus
	UpstreamLicenseID   *string
	AurSyncError        *string
	UpstreamCheckError  *string
	LanguageIDs         []int64
}

// CacheSoftwareEntry 是缓存列表展示条目（name 为空时从文件名解析 pkgname）。
type CacheSoftwareEntry struct {
	ID             int64
	Pkgname        string
	Filename       string
	Epoch          int64
	Pkgver         string
	Pkgrel         string
	Arch           string
	CacheDirectory string
	FullPath       string
}

// BackupSoftwareEntry 是备份列表展示条目（含解析出的 pkgname）。
type BackupSoftwareEntry struct {
	ID           int64
	Pkgname      string
	Name         string
	Filename     string
	Epoch        int64
	Pkgver       string
	Pkgrel       string
	Arch         string
	Subdirectory *string
	FullPath     string
}
