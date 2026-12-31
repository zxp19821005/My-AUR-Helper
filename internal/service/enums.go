// enums.go 提供 License 与编程语言枚举管理服务（含 SPDX 同步）。
package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/cache"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

const spdxLicensesURL = "https://raw.githubusercontent.com/spdx/license-list-data/main/json/licenses.json"

// EnumService 封装枚举值管理。
type EnumService struct {
	Store *store.Store
	Cache *cache.Manager
}

func (s *EnumService) invalidate(d cache.Domain) {
	if s.Cache != nil {
		s.Cache.Invalidate(d)
	}
}

// GetLicenses 返回全部 License（走 Licenses 缓存）。
func (s *EnumService) GetLicenses() ([]model.EnumLicense, error) {
	load := func() ([]model.EnumLicense, error) { return s.Store.GetAllLicenses() }
	if s.Cache == nil {
		return load()
	}
	return cache.GetOrLoad(s.Cache, cache.DomainLicenses, load)
}

// GetLicense 按 ID 从缓存整域查找。
func (s *EnumService) GetLicense(id int64) (*model.EnumLicense, error) {
	all, err := s.GetLicenses()
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			v := all[i]
			return &v, nil
		}
	}
	return nil, nil
}

// AddLicense 新增/更新 License 并失效缓存。
func (s *EnumService) AddLicense(spdxID, fullName string) (int64, error) {
	id, err := s.Store.UpsertLicense(&model.EnumLicense{SPDXID: spdxID, FullName: fullName})
	if err != nil {
		return 0, err
	}
	s.invalidate(cache.DomainLicenses)
	return id, nil
}

// UpdateLicense 按 ID 更新 License 并失效缓存。
func (s *EnumService) UpdateLicense(id int64, spdxID, fullName string) error {
	if err := s.Store.UpdateLicense(&model.EnumLicense{ID: id, SPDXID: spdxID, FullName: fullName}); err != nil {
		return err
	}
	s.invalidate(cache.DomainLicenses)
	return nil
}

// DeleteLicense 删除 License 并失效缓存。
func (s *EnumService) DeleteLicense(id int64) error {
	if err := s.Store.DeleteLicenseByID(id); err != nil {
		return err
	}
	s.invalidate(cache.DomainLicenses)
	return nil
}

// SyncLicensesFromSPDX 从 SPDX 官方列表同步 License（不删除自定义项）。
func (s *EnumService) SyncLicensesFromSPDX(ctx context.Context, client *http.Client) (int, error) {
	if client == nil {
		timeout := settingInt(s.Store, "http_timeout", httpclient.DefaultTimeoutSecs)
		client = httpclient.BuildProxy(timeout, "")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spdxLicensesURL, nil)
	if err != nil {
		return 0, apperr.New(apperr.CodeNetworkError, err.Error())
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return 0, httpclient.MapError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, apperr.Newf(apperr.CodeNetworkError, "SPDX 请求失败，状态码: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, apperr.Newf(apperr.CodeNetworkError, "SPDX 响应读取失败: %v", err)
	}
	var payload struct {
		Licenses []struct {
			LicenseID string `json:"licenseId"`
			Name      string `json:"name"`
		} `json:"licenses"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, apperr.New(apperr.CodeParseError, "SPDX 数据格式错误")
	}
	count := 0
	for _, lic := range payload.Licenses {
		if lic.LicenseID == "" || lic.Name == "" {
			continue
		}
		if _, err := s.Store.UpsertLicense(&model.EnumLicense{SPDXID: lic.LicenseID, FullName: lic.Name}); err == nil {
			count++
		}
	}
	s.invalidate(cache.DomainLicenses)
	return count, nil
}

// GetLanguages 返回全部编程语言（走 Languages 缓存）。
func (s *EnumService) GetLanguages() ([]model.EnumProgrammingLanguage, error) {
	load := func() ([]model.EnumProgrammingLanguage, error) { return s.Store.GetAllLanguages() }
	if s.Cache == nil {
		return load()
	}
	return cache.GetOrLoad(s.Cache, cache.DomainLanguages, load)
}

// UpsertLanguage 新增或更新编程语言（含判定关键词规则），重算全部软件语言并失效缓存。
func (s *EnumService) UpsertLanguage(lang *model.EnumProgrammingLanguage) (int64, error) {
	id, err := s.Store.UpsertLanguage(lang)
	if err != nil {
		return 0, err
	}
	if err := s.Store.RecomputeAllLanguages(); err != nil {
		return id, err
	}
	s.invalidate(cache.DomainLanguages)
	return id, nil
}

// DeleteLanguage 按名称删除编程语言，重算全部软件语言并失效缓存。
func (s *EnumService) DeleteLanguage(name string) error {
	if err := s.Store.DeleteLanguage(name); err != nil {
		return err
	}
	if err := s.Store.RecomputeAllLanguages(); err != nil {
		return err
	}
	s.invalidate(cache.DomainLanguages)
	return nil
}
