// dashboard.go 提供仪表盘统计服务。
package service

import (
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// DashboardService 封装仪表盘统计查询。
type DashboardService struct {
	Store *store.Store
}

// GetDashboardStats 返回各模块计数。
func (s *DashboardService) GetDashboardStats() (*model.DashboardStats, error) {
	return s.Store.GetDashboardStats()
}
