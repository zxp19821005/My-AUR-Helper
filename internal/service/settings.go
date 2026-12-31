// settings.go 提供设置项读取/保存服务（读走内存缓存，写库后失效缓存）。
package service

import (
	"github.com/zxp19821005/My-AUR-Helper/internal/cache"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// SettingsService 封装设置项业务操作。
type SettingsService struct {
	Store *store.Store
	Cache *cache.Manager
}

// GetSettings 返回全部设置（命中内存缓存时不回源数据库）。
func (s *SettingsService) GetSettings() ([]model.Setting, error) {
	if s.Cache == nil {
		return s.Store.GetAllSettings()
	}
	return cache.GetOrLoad(s.Cache, cache.DomainSettings, func() ([]model.Setting, error) {
		return s.Store.GetAllSettings()
	})
}

// GetSetting 返回单个设置项；不存在返回 (nil, nil)。
func (s *SettingsService) GetSetting(key string) (*model.Setting, error) {
	all, err := s.GetSettings()
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].Key == key {
			v := all[i]
			return &v, nil
		}
	}
	return nil, nil
}

// SetSetting 新增或更新设置项，并失效 Settings 缓存。
func (s *SettingsService) SetSetting(key, value string) error {
	if err := s.Store.SetSetting(key, value); err != nil {
		return err
	}
	if s.Cache != nil {
		s.Cache.Invalidate(cache.DomainSettings)
	}
	return nil
}

// SetSettingWithMeta 新增设置项时登记描述与分类（已存在仅更新值），并失效缓存。
func (s *SettingsService) SetSettingWithMeta(key, value, description, category string) error {
	if err := s.Store.SetSettingWithMeta(key, value, description, category); err != nil {
		return err
	}
	if s.Cache != nil {
		s.Cache.Invalidate(cache.DomainSettings)
	}
	return nil
}
