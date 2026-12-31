// parse.go 解析代理规则 JS 文件并规整代理 URL 与目标协议头约定。
package proxy

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// ExtractProxyName 提取 URL 主机作为代理名称。
func ExtractProxyName(url string) string {
	if idx := strings.Index(url, "://"); idx >= 0 {
		rest := url[idx+3:]
		if slash := strings.Index(rest, "/"); slash >= 0 {
			return rest[:slash]
		}
		return rest
	}
	return url
}

// NormalizeProxyURL 规整代理 URL 为源站基址并推断是否去除目标协议头。
func NormalizeProxyURL(raw string) (string, bool) {
	u := strings.TrimSpace(raw)
	schemeIdx := strings.Index(u, "://")
	if schemeIdx < 0 {
		return strings.TrimRight(u, "/?"), false
	}
	afterScheme := schemeIdx + 3
	rest := u[afterScheme:]
	sep := strings.IndexAny(rest, "/?")
	if sep < 0 {
		return u, false
	}
	suffix := rest[sep+1:]
	base := u[:afterScheme+sep]
	if suffix == "" {
		return base, false
	}
	strip := !(strings.Contains(suffix, "https://") || strings.Contains(suffix, "http://"))
	return base, strip
}

func makeProxy(raw string, t model.ProxyType) *model.ProxyInfo {
	raw = strings.Trim(raw, " \t\r\n'\"")
	if raw == "" {
		return nil
	}
	url, strip := NormalizeProxyURL(raw)
	expected := "http"
	if t == model.ProxySSH {
		expected = "ssh"
	}
	if !strings.HasPrefix(url, expected) {
		return nil
	}
	return &model.ProxyInfo{
		ProxyName: ExtractProxyName(url), ProxyType: t, URL: url,
		IsActive: true, StripTargetProtocol: strip,
	}
}

// ParseJSContent 解析代理 JS 文本为代理信息列表。
func ParseJSContent(content string) []model.ProxyInfo {
	proxies := []model.ProxyInfo{}
	add := func(entries []string, t model.ProxyType) {
		for _, e := range entries {
			if p := makeProxy(e, t); p != nil {
				proxies = append(proxies, *p)
			}
		}
	}
	for _, name := range []string{"download_url_us", "download_url"} {
		if arr := ExtractArray(content, name); arr != nil {
			add(arr, model.ProxyDownload)
			break
		}
	}
	if arr := ExtractArray(content, "clone_url"); arr != nil {
		add(arr, model.ProxyClone)
	}
	if arr := ExtractArray(content, "raw_url"); arr != nil {
		add(arr, model.ProxyRaw)
	}
	for _, name := range []string{"clone_ssh_url", "ssh_url"} {
		if arr := ExtractArray(content, name); arr != nil {
			add(arr, model.ProxySSH)
			break
		}
	}
	return proxies
}

// DefaultConfigDir 返回应用配置根目录（~/.config/my_aur_helper）。
func DefaultConfigDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "my_aur_helper")
}

// ProxyRulesPath 返回默认代理规则文件路径。
func ProxyRulesPath() string {
	return filepath.Join(DefaultConfigDir(), "tmp", "proxy_rules.js")
}

// ParseProxyFile 读取并解析指定路径的代理规则文件。
func ParseProxyFile(path string) ([]model.ProxyInfo, error) {
	if path == "" {
		path = ProxyRulesPath()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, apperr.Newf(apperr.CodeFileNotFound, "代理文件不存在: %s", path)
		}
		return nil, apperr.Newf(apperr.CodeFileOperation, "读取代理文件失败: %v", err)
	}
	return ParseJSContent(string(b)), nil
}
