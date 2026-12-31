// fetch.go 从 Greasyfork 用户脚本抓取并解析代理列表。
package proxy

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

const proxySourceURL = "https://update.greasyfork.org/scripts/412245/Github%20%E5%A2%9E%E5%BC%BA%20-%20%E9%AB%98%E9%80%9F%E4%B8%8B%E8%BD%BD.user.js"

// FetchedProxy 是从用户脚本解析出的代理条目。
type FetchedProxy struct {
	URL                 string
	Region              *string
	Description         *string
	ProxyType           model.ProxyType
	StripTargetProtocol bool
}

// FetchProxyListFromUSerscript 下载用户脚本并解析代理数组。
func FetchProxyListFromUSerscript(ctx context.Context, client *http.Client) ([]FetchedProxy, error) {
	if client == nil {
		client = httpclient.Shared()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, proxySourceURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return ParseUserscriptArrays(string(b)), nil
}

func extractArrayEntries(text, arrayName string) []string {
	pattern := regexp.QuoteMeta(arrayName) + `\s*=\s*\[`
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	loc := re.FindStringIndex(text)
	if loc == nil {
		return nil
	}
	bytes := []byte(text)
	start := loc[1] - 1
	depth := 1
	end := start + 1
	for end < len(bytes) && depth > 0 {
		if bytes[end] == '/' && end+1 < len(bytes) && bytes[end+1] == '/' {
			for end < len(bytes) && bytes[end] != '\n' {
				end++
			}
			continue
		}
		switch bytes[end] {
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth > 0 {
			end++
		}
	}
	if depth != 0 {
		return nil
	}
	content := text[start+1 : end]
	cb := []byte(content)
	var entries []string
	for i := 0; i < len(cb); {
		if cb[i] == ' ' || cb[i] == '\n' || cb[i] == '\r' || cb[i] == '\t' {
			i++
			continue
		}
		if cb[i] == '/' && i+1 < len(cb) && cb[i+1] == '/' {
			for i < len(cb) && cb[i] != '\n' {
				i++
			}
			continue
		}
		if cb[i] == '[' {
			d := 1
			entryStart := i + 1
			j := entryStart
			found := false
			entryEnd := entryStart
			for j < len(cb) && d > 0 {
				switch cb[j] {
				case '[':
					d++
				case ']':
					d--
					if d == 0 {
						entryEnd = j
						found = true
					}
				}
				if d == 0 && found {
					break
				}
				j++
			}
			if found {
				entries = append(entries, content[entryStart:entryEnd])
				i = entryEnd + 1
			} else {
				i = j + 1
			}
			continue
		}
		i++
	}
	if len(entries) == 0 {
		return nil
	}
	return entries
}

func parseProxyEntry(entry string) *FetchedProxy {
	parts := strings.Split(entry, ",")
	if len(parts) == 0 {
		return nil
	}
	clean := func(s string) string { return strings.Trim(strings.TrimSpace(s), "'\"") }
	base := clean(parts[0])
	url, strip := NormalizeProxyURL(base)
	if url == "" || (!strings.HasPrefix(url, "http") && !strings.HasPrefix(url, "ssh")) {
		return nil
	}
	p := &FetchedProxy{URL: url, StripTargetProtocol: strip, ProxyType: model.ProxyDownload}
	if len(parts) > 1 {
		r := clean(parts[1])
		p.Region = &r
	}
	if len(parts) > 2 {
		d := clean(parts[2])
		p.Description = &d
	}
	return p
}

// ParseUserscriptArrays 解析用户脚本中的代理数组为代理列表。
func ParseUserscriptArrays(text string) []FetchedProxy {
	proxies := []FetchedProxy{}
	add := func(entries []string, t model.ProxyType) {
		for _, e := range entries {
			if p := parseProxyEntry(e); p != nil {
				p.ProxyType = t
				proxies = append(proxies, *p)
			}
		}
	}
	for _, name := range []string{"download_url_us", "download_url"} {
		if arr := extractArrayEntries(text, name); arr != nil {
			add(arr, model.ProxyDownload)
			break
		}
	}
	if arr := extractArrayEntries(text, "clone_url"); arr != nil {
		add(arr, model.ProxyClone)
	}
	for _, name := range []string{"clone_ssh_url", "ssh_url"} {
		if arr := extractArrayEntries(text, name); arr != nil {
			add(arr, model.ProxySSH)
			break
		}
	}
	if arr := extractArrayEntries(text, "raw_url"); arr != nil {
		add(arr, model.ProxyRaw)
	}
	return proxies
}
