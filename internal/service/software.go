// software.go 实现软件包 CRUD、列表视图、详情与批量删除服务。
package service

import (
	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// SoftwareService 封装软件包相关业务操作。
type SoftwareService struct {
	Store *store.Store
}

// NewSoftwareService 创建软件服务。
func NewSoftwareService(st *store.Store) *SoftwareService {
	return &SoftwareService{Store: st}
}

// SoftwareFormInput 是新增/更新软件包的入参（与旧版 SoftwareFormInput 对齐）。
type SoftwareFormInput struct {
	SoftwareID          *int64  `json:"software_id"`
	Pkgname             string  `json:"pkgname"`
	UpstreamURL         *string `json:"upstream_url"`
	PackageTypeID       int     `json:"package_type_id"`
	CheckerTypeID       int     `json:"checker_type_id"`
	IsOutdated          *bool   `json:"is_outdated"`
	CheckTestVersions   bool    `json:"check_test_versions"`
	CheckBinaryFiles    bool    `json:"check_binary_files"`
	AutoCheckEnabled    bool    `json:"auto_check_enabled"`
	SkipCheckUpstream   bool    `json:"skip_check_upstream"`
	LanguageIDs         []int64 `json:"language_ids"`
	VersionExtractRegex *string `json:"version_extract_regex"`
}

// toSoftware 将入参转换为实体；defaultOutdated 为新增时 is_outdated 默认值。
func (in SoftwareFormInput) toSoftware(id *int64, defaultOutdated bool) model.SoftwareInfo {
	outdated := defaultOutdated
	if in.IsOutdated != nil {
		outdated = *in.IsOutdated
	}
	ids := in.LanguageIDs
	if ids == nil {
		ids = []int64{}
	}
	return model.SoftwareInfo{
		SoftwareID:          derefInt64(id),
		Pkgname:             in.Pkgname,
		UpstreamURL:         in.UpstreamURL,
		PackageTypeID:       model.PackageTypeFromID(in.PackageTypeID),
		CheckerTypeID:       model.CheckerTypeFromID(in.CheckerTypeID),
		IsOutdated:          outdated,
		CheckTestVersions:   in.CheckTestVersions,
		CheckBinaryFiles:    in.CheckBinaryFiles,
		AutoCheckEnabled:    in.AutoCheckEnabled,
		SkipCheckUpstream:   in.SkipCheckUpstream,
		LanguageIDs:         ids,
		VersionExtractRegex: in.VersionExtractRegex,
	}
}

func derefInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

// ListSoftware 返回全部软件记录。
func (s *SoftwareService) ListSoftware() ([]model.SoftwareInfo, error) {
	return s.Store.GetAllSoftware()
}

// ListSoftwareView 返回软件列表视图条目（含 AUR/上游信息）。
func (s *SoftwareService) ListSoftwareView() ([]model.SoftwareListEntry, error) {
	return s.Store.GetSoftwareListEntries()
}

// GetSoftwareListEntry 按包名获取列表视图条目；不存在返回 (nil, nil)。
func (s *SoftwareService) GetSoftwareListEntry(pkgname string) (*model.SoftwareListEntry, error) {
	return s.Store.GetSoftwareListEntry(pkgname)
}

// GetSoftware 按包名获取软件记录；不存在返回 (nil, nil)。
func (s *SoftwareService) GetSoftware(pkgname string) (*model.SoftwareInfo, error) {
	return s.Store.GetSoftwareByName(pkgname)
}

// GetSoftwareDetail 按包名获取完整详情；不存在返回 (nil, nil)。
func (s *SoftwareService) GetSoftwareDetail(pkgname string) (*model.SoftwareDetail, error) {
	return s.Store.GetSoftwareDetailByName(pkgname)
}

// GetPrevNextSoftware 返回按包名排序的前一个/后一个包名。
func (s *SoftwareService) GetPrevNextSoftware(pkgname string) (*string, *string, error) {
	return s.Store.GetPrevNextSoftware(pkgname)
}

// SearchSoftware 按包名或上游地址模糊搜索。
func (s *SoftwareService) SearchSoftware(keyword string) ([]model.SoftwareInfo, error) {
	return s.Store.SearchSoftware(keyword)
}

// AddSoftware 新增软件包并返回新 ID。
func (s *SoftwareService) AddSoftware(in SoftwareFormInput) (int64, error) {
	sw := in.toSoftware(nil, false)
	return s.Store.InsertSoftware(&sw)
}

// UpdateSoftware 更新软件包（要求提供 software_id）。
// LanguageIDs 为 nil 时保留现有语言（编辑表单不涉及语言字段），显式空切片才清空。
func (s *SoftwareService) UpdateSoftware(in SoftwareFormInput) error {
	if in.SoftwareID == nil {
		return apperr.New(apperr.CodeInvalidInput, "缺少 softwareId")
	}
	if in.LanguageIDs == nil {
		if cur, err := s.Store.GetSoftwareByName(in.Pkgname); err == nil && cur != nil {
			in.LanguageIDs = cur.LanguageIDs
		}
	}
	sw := in.toSoftware(in.SoftwareID, false)
	return s.Store.UpsertSoftware(&sw)
}

// SetSoftwareLicense 设置软件 AUR License（JSON 数组字符串或 nil）。
func (s *SoftwareService) SetSoftwareLicense(softwareID int64, licenseID *string) error {
	return s.Store.SetAurLicense(softwareID, licenseID)
}

// SetSoftwareLanguage 兼容旧接口：写入单个语言 ID（nil 清空）。
func (s *SoftwareService) SetSoftwareLanguage(softwareID int64, languageID *int64) error {
	return s.Store.UpdateSoftwareLanguage(softwareID, languageID)
}

// DeleteSoftware 按 software_id 删除软件。
func (s *SoftwareService) DeleteSoftware(softwareID int64) error {
	return s.Store.DeleteSoftware(softwareID)
}

// BatchDeleteSoftware 按包名批量删除，返回删除成功数量。
func (s *SoftwareService) BatchDeleteSoftware(pkgnameList []string) (int64, error) {
	var count int64
	for _, pkgname := range pkgnameList {
		sw, err := s.Store.GetSoftwareByName(pkgname)
		if err != nil {
			return count, err
		}
		if sw == nil {
			continue
		}
		if err := s.Store.DeleteSoftware(sw.SoftwareID); err == nil {
			count++
		}
	}
	return count, nil
}
