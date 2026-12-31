// proxies.go 实现代理源与代理测试结果表的增删改查及测试统计关联查询。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// InsertProxy 插入代理记录（URL 冲突时忽略）；返回新 ID，已存在时返回 0。
func (s *Store) InsertProxy(p *model.ProxyInfo) (int64, error) {
	res, err := s.db.Exec(
		`INSERT OR IGNORE INTO proxies_info (proxy_name, proxy_type, url, is_active, strip_target_protocol)
		 VALUES (?1, ?2, ?3, ?4, ?5)`,
		p.ProxyName, string(p.ProxyType), p.URL, boolToInt(p.IsActive), boolToInt(p.StripTargetProtocol),
	)
	if err != nil {
		return 0, dbErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, dbErr(err)
	}
	if n == 0 {
		return 0, nil
	}
	return res.LastInsertId()
}

// GetAllProxiesWithStats 返回全部代理并附带最新测试统计（按名称排序）。
func (s *Store) GetAllProxiesWithStats() ([]model.ProxyInfo, error) {
	const q = `SELECT p.proxy_id, p.proxy_name, p.proxy_type, p.url, p.is_active,
		COALESCE(t.success_count, 0), COALESCE(t.fail_count, 0),
		t.avg_latency, t.last_test_status, p.strip_target_protocol
		FROM proxies_info p
		LEFT JOIN (
			SELECT proxy_id, success_count, fail_count, avg_latency, last_test_status
			FROM proxies_test t1
			WHERE test_time = (SELECT MAX(test_time) FROM proxies_test t2 WHERE t2.proxy_id = t1.proxy_id)
		) t ON p.proxy_id = t.proxy_id
		ORDER BY p.proxy_name`
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.ProxyInfo
	for rows.Next() {
		p, err := scanProxyInfo(rows, true)
		if err != nil {
			return nil, dbErr(err)
		}
		out = append(out, p)
	}
	return out, dbErr(rows.Err())
}

// GetAllProxies 返回全部代理（不含测试统计，按名称排序）。
func (s *Store) GetAllProxies() ([]model.ProxyInfo, error) {
	rows, err := s.db.Query(
		"SELECT proxy_id, proxy_name, proxy_type, url, is_active, strip_target_protocol FROM proxies_info ORDER BY proxy_name")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.ProxyInfo
	for rows.Next() {
		p, err := scanProxyInfo(rows, false)
		if err != nil {
			return nil, dbErr(err)
		}
		out = append(out, p)
	}
	return out, dbErr(rows.Err())
}

func scanProxyInfo(row rowScanner, withStats bool) (model.ProxyInfo, error) {
	var p model.ProxyInfo
	var ptype string
	var active int
	if withStats {
		var status sql.NullString
		var avg sql.NullInt64
		if err := row.Scan(&p.ProxyID, &p.ProxyName, &ptype, &p.URL, &active,
			&p.SuccessCount, &p.FailCount, &avg, &status, &p.StripTargetProtocol); err != nil {
			return p, err
		}
		if avg.Valid {
			p.AvgLatency = &avg.Int64
		}
		if status.Valid {
			p.LastTestStatus = &status.String
		}
	} else {
		if err := row.Scan(&p.ProxyID, &p.ProxyName, &ptype, &p.URL, &active, &p.StripTargetProtocol); err != nil {
			return p, err
		}
	}
	p.ProxyType = model.ParseProxyType(ptype)
	p.IsActive = active != 0
	return p, nil
}

// GetActiveProxies 返回指定类型的已启用代理。
func (s *Store) GetActiveProxies(proxyType model.ProxyType) ([]model.ProxyInfo, error) {
	rows, err := s.db.Query(
		"SELECT proxy_id, proxy_name, proxy_type, url, is_active, strip_target_protocol FROM proxies_info WHERE is_active=1 AND proxy_type=?1 ORDER BY proxy_name",
		string(proxyType))
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.ProxyInfo
	for rows.Next() {
		p, err := scanProxyInfo(rows, false)
		if err != nil {
			return nil, dbErr(err)
		}
		out = append(out, p)
	}
	return out, dbErr(rows.Err())
}

// UpdateProxy 更新代理名称、URL 与类型。
func (s *Store) UpdateProxy(proxyID int64, name, url, proxyType string) error {
	_, err := s.db.Exec("UPDATE proxies_info SET proxy_name=?1, url=?2, proxy_type=?3 WHERE proxy_id=?4",
		name, url, proxyType, proxyID)
	return dbErr(err)
}

// UpdateProxyName 仅更新代理名称。
func (s *Store) UpdateProxyName(proxyID int64, name string) error {
	_, err := s.db.Exec("UPDATE proxies_info SET proxy_name=?1 WHERE proxy_id=?2", name, proxyID)
	return dbErr(err)
}

// UpdateProxyActive 更新代理启用状态。
func (s *Store) UpdateProxyActive(proxyID int64, active bool) error {
	_, err := s.db.Exec("UPDATE proxies_info SET is_active=?1 WHERE proxy_id=?2", boolToInt(active), proxyID)
	return dbErr(err)
}

// DeleteProxy 删除代理记录。
func (s *Store) DeleteProxy(proxyID int64) error {
	_, err := s.db.Exec("DELETE FROM proxies_info WHERE proxy_id=?1", proxyID)
	return dbErr(err)
}

// ClearAllProxies 清空代理表与测试表并重置 proxies_info 自增序列。
func (s *Store) ClearAllProxies() (int, error) {
	if _, err := s.db.Exec("DELETE FROM proxies_test"); err != nil {
		return 0, dbErr(err)
	}
	res, err := s.db.Exec("DELETE FROM proxies_info")
	if err != nil {
		return 0, dbErr(err)
	}
	n, _ := res.RowsAffected()
	_, _ = s.db.Exec("DELETE FROM sqlite_sequence WHERE name = 'proxies_info'")
	return int(n), nil
}

// InsertProxyTest 插入一条代理测试结果记录。
func (s *Store) InsertProxyTest(t *model.ProxyTest) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO proxies_test (proxy_id, test_time, avg_latency, success_count, fail_count, last_test_status)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6)`,
		t.ProxyID, t.TestTime, t.AvgLatency, t.SuccessCount, t.FailCount, t.LastTestStatus,
	)
	if err != nil {
		return 0, dbErr(err)
	}
	return res.LastInsertId()
}

// GetProxyTests 返回指定代理的全部测试记录（按时间降序）。
func (s *Store) GetProxyTests(proxyID int64) ([]model.ProxyTest, error) {
	rows, err := s.db.Query(
		"SELECT id, proxy_id, test_time, avg_latency, success_count, fail_count, last_test_status FROM proxies_test WHERE proxy_id=?1 ORDER BY test_time DESC",
		proxyID)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.ProxyTest
	for rows.Next() {
		t, err := scanProxyTest(rows)
		if err != nil {
			return nil, dbErr(err)
		}
		out = append(out, t)
	}
	return out, dbErr(rows.Err())
}

// GetLatestProxyTest 返回指定代理的最新测试记录；无记录返回 (nil, nil)。
func (s *Store) GetLatestProxyTest(proxyID int64) (*model.ProxyTest, error) {
	row := s.db.QueryRow(
		"SELECT id, proxy_id, test_time, avg_latency, success_count, fail_count, last_test_status FROM proxies_test WHERE proxy_id=?1 ORDER BY test_time DESC LIMIT 1",
		proxyID)
	t, err := scanProxyTest(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	return &t, nil
}

func scanProxyTest(row rowScanner) (model.ProxyTest, error) {
	var t model.ProxyTest
	var testTime, status sql.NullString
	var avg sql.NullInt64
	if err := row.Scan(&t.ID, &t.ProxyID, &testTime, &avg, &t.SuccessCount, &t.FailCount, &status); err != nil {
		return t, err
	}
	if testTime.Valid {
		t.TestTime = &testTime.String
	}
	if avg.Valid {
		t.AvgLatency = &avg.Int64
	}
	if status.Valid {
		t.LastTestStatus = &status.String
	}
	return t, nil
}
