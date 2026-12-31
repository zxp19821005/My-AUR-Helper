// proxy.go 实现代理源抓取、下载解析、增删改查、批量测试与测试结果持久化服务。
package service

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/proxy"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

const defaultProxyDownloadURL = "https://update.greasyfork.org/scripts/412245/Github%20%E5%A2%9E%E5%BC%BA%20-%20%E9%AB%98%E9%80%9F%E4%B8%8B%E8%BD%BD.user.js"

// ProxyService 封装代理管理操作。
type ProxyService struct {
	Store  *store.Store
	Client *http.Client
}

// NewProxyService 创建代理服务。
func NewProxyService(st *store.Store) *ProxyService {
	return &ProxyService{Store: st, Client: httpclient.Shared()}
}

// ProxyTestResult 是单个代理的测试结果。
type ProxyTestResult struct {
	ProxyID int64   `json:"proxy_id"`
	Success bool    `json:"success"`
	Latency *int64  `json:"latency"`
	Error   *string `json:"error"`
	TestURL string  `json:"test_url"`
}

// TestURLs 保存四类代理的测试目标地址。
type TestURLs struct {
	Download string
	Clone    string
	Raw      string
	SSH      string
}

// GetTestURLs 从设置读取测试目标地址，缺失时使用默认值。
func (s *ProxyService) GetTestURLs() TestURLs {
	return TestURLs{
		Download: settingString(s.Store, "proxy_test_download_url",
			"https://github.com/zxp19821005/My_AUR_Files/releases/latest/download/README.md"),
		Clone: settingString(s.Store, "proxy_test_clone_url",
			"https://github.com/zxp19821005/My_AUR_Files.git"),
		Raw: settingString(s.Store, "proxy_test_raw_url",
			"https://raw.githubusercontent.com/zxp19821005/My_AUR_Files/main/README.md"),
		SSH: settingString(s.Store, "proxy_test_ssh_url",
			"ssh://git@ssh.github.com:443/zxp19821005/My_AUR_Files"),
	}
}

// URLForType 按代理类型返回测试 URL。
func (u TestURLs) URLForType(t model.ProxyType) string {
	switch t {
	case model.ProxyClone:
		return u.Clone
	case model.ProxyRaw:
		return u.Raw
	case model.ProxySSH:
		return u.SSH
	default:
		return u.Download
	}
}

// GetProxies 返回全部代理（含最新测试统计）。
func (s *ProxyService) GetProxies() ([]model.ProxyInfo, error) {
	return s.Store.GetAllProxiesWithStats()
}

// FetchProxySources 从 Greasyfork 用户脚本抓取代理源并入库，返回成功条数。
func (s *ProxyService) FetchProxySources(ctx context.Context) (int, error) {
	fetched, err := proxy.FetchProxyListFromUSerscript(ctx, s.Client)
	if err != nil {
		return 0, httpclient.MapError(err)
	}
	count := 0
	for _, p := range fetched {
		info := &model.ProxyInfo{
			ProxyName:           proxy.ExtractProxyName(p.URL),
			ProxyType:           p.ProxyType,
			URL:                 p.URL,
			IsActive:            true,
			StripTargetProtocol: p.StripTargetProtocol,
		}
		if _, err := s.Store.InsertProxy(info); err != nil {
			continue
		}
		count++
	}
	return count, nil
}

// DownloadProxyFile 下载代理规则 JS 到本地，随后解析并入库，返回入库条数。
func (s *ProxyService) DownloadProxyFile(ctx context.Context) (int, error) {
	downloadURL := settingString(s.Store, "proxy_download_url", defaultProxyDownloadURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return 0, apperr.New(apperr.CodeNetworkError, err.Error())
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := s.Client.Do(req)
	if err != nil {
		return 0, httpclient.MapError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, apperr.Newf(apperr.CodeNetworkError, "下载代理文件失败，状态码: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, apperr.Newf(apperr.CodeNetworkError, "读取代理文件失败: %v", err)
	}
	path := proxy.ProxyRulesPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, apperr.Newf(apperr.CodeFileOperation, "创建代理文件目录失败: %v", err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		return 0, apperr.Newf(apperr.CodeFileOperation, "写入代理文件失败: %v", err)
	}
	return s.ParseProxyFile()
}

// ParseProxyFile 解析本地代理规则文件并入库，返回入库条数。
func (s *ProxyService) ParseProxyFile() (int, error) {
	proxies, err := proxy.ParseProxyFile("")
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range proxies {
		p := proxies[i]
		if _, err := s.Store.InsertProxy(&p); err != nil {
			continue
		}
		count++
	}
	return count, nil
}

// ClearProxyTables 清空代理表与测试表并重置自增 ID。
func (s *ProxyService) ClearProxyTables() (int, error) {
	return s.Store.ClearAllProxies()
}

// SetProxyActive 设置代理启用状态。
func (s *ProxyService) SetProxyActive(proxyID int64, active bool) error {
	return s.Store.UpdateProxyActive(proxyID, active)
}

// DeleteProxy 删除代理。
func (s *ProxyService) DeleteProxy(proxyID int64) error {
	return s.Store.DeleteProxy(proxyID)
}

// UpdateProxy 更新代理名称、URL 与类型（类型按未知值回落规则归一化）。
func (s *ProxyService) UpdateProxy(proxyID int64, name, url, proxyType string) error {
	t := model.ParseProxyType(proxyType)
	return s.Store.UpdateProxy(proxyID, name, url, string(t))
}

// TestProxy 测试单个代理 URL 的延迟（遗留入口，保留目标协议头）。
func (s *ProxyService) TestProxy(ctx context.Context, proxyURL string) (int64, error) {
	return proxy.TestProxyByType(ctx, 0, proxy.ExtractProxyName(proxyURL), proxyURL,
		model.ProxyDownload, "", false)
}

// TestProxiesBatch 有界并发测试指定或全部代理，并按完成顺序返回结果。
func (s *ProxyService) TestProxiesBatch(ctx context.Context, proxyIDs []int64) ([]ProxyTestResult, error) {
	all, err := s.Store.GetAllProxies()
	if err != nil {
		return nil, err
	}
	selected := all
	if proxyIDs != nil {
		want := make(map[int64]bool, len(proxyIDs))
		for _, id := range proxyIDs {
			want[id] = true
		}
		selected = selected[:0:0]
		for _, p := range all {
			if want[p.ProxyID] {
				selected = append(selected, p)
			}
		}
	}
	urls := s.GetTestURLs()
	sem := make(chan struct{}, proxy.MaxTestConcurrency)
	results := make(chan ProxyTestResult, len(selected))
	var wg sync.WaitGroup
	for _, p := range selected {
		p := p
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			results <- s.runProxyTest(ctx, p, urls)
		}()
	}
	go func() { wg.Wait(); close(results) }()
	out := make([]ProxyTestResult, 0, len(selected))
	for r := range results {
		out = append(out, r)
	}
	for _, r := range out {
		if err := s.persistTestResult(r); err != nil {
			return out, err
		}
	}
	return out, nil
}

// TestProxySingle 测试单个代理并持久化结果。
func (s *ProxyService) TestProxySingle(ctx context.Context, proxyID int64) (*ProxyTestResult, error) {
	all, err := s.Store.GetAllProxies()
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if p.ProxyID != proxyID {
			continue
		}
		r := s.runProxyTest(ctx, p, s.GetTestURLs())
		if err := s.persistTestResult(r); err != nil {
			return nil, err
		}
		return &r, nil
	}
	return nil, apperr.Newf(apperr.CodePackageNotFound, "代理 %d 不存在", proxyID)
}

func (s *ProxyService) runProxyTest(ctx context.Context, p model.ProxyInfo, urls TestURLs) ProxyTestResult {
	testURL := urls.URLForType(p.ProxyType)
	res := ProxyTestResult{ProxyID: p.ProxyID, TestURL: testURL}
	latency, err := proxy.TestProxyByType(ctx, p.ProxyID, p.ProxyName, p.URL, p.ProxyType, testURL, p.StripTargetProtocol)
	if err != nil {
		msg := err.Error()
		res.Error = &msg
		return res
	}
	res.Success = true
	res.Latency = &latency
	return res
}

func (s *ProxyService) persistTestResult(r ProxyTestResult) error {
	success, fail := int64(1), int64(0)
	status := "success"
	if !r.Success {
		success, fail = 0, 1
		status = "fail"
	}
	ts := time.Now().UTC().Format("2006-01-02 15:04:05.000")
	_, err := s.Store.InsertProxyTest(&model.ProxyTest{
		ProxyID:        r.ProxyID,
		TestTime:       &ts,
		AvgLatency:     r.Latency,
		SuccessCount:   success,
		FailCount:      fail,
		LastTestStatus: &status,
	})
	return err
}
