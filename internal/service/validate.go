// validate.go 实现上游 URL 可用性校验（10 并发、单请求 10 秒超时）。
package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// ValidateConcurrency 上游 URL 校验并发上限。
const ValidateConcurrency = 10

// ValidateTimeout 单个上游 URL 校验超时。
const ValidateTimeout = 10 * time.Second

// ValidateResult 汇总上游 URL 校验结果。
type ValidateResult struct {
	Total   int `json:"total"`
	Updated int `json:"updated"`
}

// classifyURLStatus 将 HTTP 状态码映射为 UpstreamUrlStatus。
func classifyURLStatus(code int) model.UpstreamUrlStatus {
	switch {
	case code >= 200 && code < 300:
		return model.URLStatusOK
	case code == http.StatusNotFound:
		return model.URLStatusNotFound
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return model.URLStatusForbidden
	case code >= 300 && code < 400:
		return model.URLStatusRedirected
	case code >= 500 && code < 600:
		return model.URLStatusServerError
	default:
		return model.URLStatusOtherError
	}
}

// classifyURLError 将网络错误映射为 UpstreamUrlStatus。
func classifyURLError(err error) model.UpstreamUrlStatus {
	if httpclient.IsTimeout(err) {
		return model.URLStatusTimeout
	}
	if httpclient.IsConnectError(err) {
		return model.URLStatusConnectionError
	}
	return model.URLStatusOtherError
}

// ValidateUpstreamURLs 校验所有已配置 upstream_url 的软件包并更新 upstream_url_status。
func ValidateUpstreamURLs(ctx context.Context, st *store.Store) (*ValidateResult, error) {
	all, err := st.GetAllSoftware()
	if err != nil {
		return nil, err
	}
	type target struct {
		id  int64
		url string
	}
	var targets []target
	for _, sw := range all {
		if sw.UpstreamURL == nil {
			continue
		}
		u := strings.TrimSpace(*sw.UpstreamURL)
		if u != "" {
			targets = append(targets, target{id: sw.SoftwareID, url: u})
		}
	}
	client := &http.Client{
		Timeout: ValidateTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	sem := make(chan struct{}, ValidateConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	res := &ValidateResult{Total: len(targets)}
	for _, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(t target) {
			defer wg.Done()
			defer func() { <-sem }()
			status := probeUpstreamURL(ctx, client, t.url)
			if err := st.UpdateUpstreamURLStatus(t.id, status); err == nil {
				mu.Lock()
				res.Updated++
				mu.Unlock()
			}
		}(t)
	}
	wg.Wait()
	return res, nil
}

// probeUpstreamURL 发送 HEAD 请求判定状态（部分服务器不支持 HEAD 时回退 GET）。
func probeUpstreamURL(ctx context.Context, client *http.Client, u string) model.UpstreamUrlStatus {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	if err != nil {
		return model.URLStatusOtherError
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return classifyURLError(err)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode == http.StatusMethodNotAllowed {
		req2, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return model.URLStatusOtherError
		}
		req2.Header.Set("User-Agent", httpclient.DefaultUserAgent)
		resp2, err := client.Do(req2)
		if err != nil {
			return classifyURLError(err)
		}
		io.Copy(io.Discard, io.LimitReader(resp2.Body, 4096))
		resp2.Body.Close()
		return classifyURLStatus(resp2.StatusCode)
	}
	return classifyURLStatus(resp.StatusCode)
}
