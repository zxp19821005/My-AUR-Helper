// stats.go 实现仪表盘统计的单条聚合查询（各表行数与条件计数）。
package store

import "github.com/zxp19821005/My-AUR-Helper/internal/model"

// GetDashboardStats 通过一次 SQL 往返返回所有模块计数。
func (s *Store) GetDashboardStats() (*model.DashboardStats, error) {
	const q = `SELECT
		(SELECT COUNT(*) FROM software_info),
		(SELECT COUNT(*) FROM software_info WHERE is_outdated = 1),
		(SELECT COUNT(*) FROM backup_software),
		(SELECT COUNT(*) FROM cache_software),
		(SELECT COUNT(*) FROM proxies_info),
		(SELECT COUNT(*) FROM proxies_info WHERE is_active = 1),
		(SELECT COUNT(*) FROM enum_licenses),
		(SELECT COUNT(*) FROM enum_programming_languages)`
	var st model.DashboardStats
	var outdated int64
	err := s.db.QueryRow(q).Scan(
		&st.PkgTotal, &outdated, &st.BackupTotal, &st.CacheTotal,
		&st.ProxyTotal, &st.ProxyActive, &st.LicenseTotal, &st.LanguageTotal,
	)
	if err != nil {
		return nil, dbErr(err)
	}
	st.PkgOutdated = outdated
	st.PkgUpdated = st.PkgTotal - outdated
	return &st, nil
}
