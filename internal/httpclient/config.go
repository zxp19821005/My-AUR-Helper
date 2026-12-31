// config.go 定义共享 HTTP 客户端的默认配置与单例构建逻辑。
package httpclient

import (
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// DefaultUserAgent 所有出站请求的统一 UA，避免 Anubis 反爬返回 200+HTML。
const DefaultUserAgent = "my-aur-helper/0.1 (+https://github.com/zxp19821005/My-AUR-Helper)"

// DefaultTimeoutSecs 默认请求超时（秒）。
const DefaultTimeoutSecs = 30

// DefaultConnectTimeoutSecs 默认连接超时（秒）。
const DefaultConnectTimeoutSecs = 10

// ClientConfig 是 HTTP 客户端配置。
type ClientConfig struct {
	TimeoutSecs        int
	ConnectTimeoutSecs int
	UseProxy           bool
	FollowRedirects    bool
}

// DefaultClientConfig 返回默认客户端配置。
func DefaultClientConfig() ClientConfig {
	return ClientConfig{
		TimeoutSecs:        DefaultTimeoutSecs,
		ConnectTimeoutSecs: DefaultConnectTimeoutSecs,
		UseProxy:           false,
		FollowRedirects:    true,
	}
}

var (
	sharedOnce sync.Once
	shared     *http.Client
)

// Shared 返回进程级默认 HTTP 客户端单例。
func Shared() *http.Client {
	sharedOnce.Do(func() {
		shared = MustBuild(DefaultClientConfig(), "")
	})
	return shared
}

// MustBuild 构建客户端，失败时回退为默认传输配置。
func MustBuild(cfg ClientConfig, proxyURL string) *http.Client {
	c, err := Build(cfg, proxyURL)
	if err != nil {
		return &http.Client{Timeout: time.Duration(cfg.TimeoutSecs) * time.Second}
	}
	return c
}

// Build 按配置构建客户端；proxyURL 非空且 cfg.UseProxy 时启用 HTTP 代理。
func Build(cfg ClientConfig, proxyURL string) (*http.Client, error) {
	if cfg.TimeoutSecs <= 0 {
		cfg.TimeoutSecs = DefaultTimeoutSecs
	}
	if cfg.ConnectTimeoutSecs <= 0 {
		cfg.ConnectTimeoutSecs = DefaultConnectTimeoutSecs
	}
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   time.Duration(cfg.ConnectTimeoutSecs) * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if cfg.UseProxy && proxyURL != "" {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return nil, err
		}
		tr.Proxy = http.ProxyURL(u)
	}
	c := &http.Client{Timeout: time.Duration(cfg.TimeoutSecs) * time.Second, Transport: tr}
	if !cfg.FollowRedirects {
		c.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return c, nil
}

// BuildProxy 构建带代理的客户端（超时秒数、连接超时 10s）。
func BuildProxy(timeoutSecs int, proxyURL string) *http.Client {
	cfg := DefaultClientConfig()
	cfg.TimeoutSecs = timeoutSecs
	cfg.UseProxy = proxyURL != ""
	return MustBuild(cfg, proxyURL)
}
