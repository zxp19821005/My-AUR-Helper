// github_tag_cache_parse.go 从缓存 data_json 提取 tags 并按包正则重算版本。
package store

import (
	"encoding/json"
	"regexp"
)

// DecodeTags 从缓存 JSON 构建 tags 列表（兼容 {"tags":[...]} 与扁平数组）。
func DecodeTags(dataJSON string) []string {
	var value any
	if err := json.Unmarshal([]byte(dataJSON), &value); err != nil {
		return nil
	}
	if obj, ok := value.(map[string]any); ok {
		if tags, ok := obj["tags"].([]any); ok {
			return toStringSlice(tags)
		}
		return nil
	}
	if arr, ok := value.([]any); ok {
		return toStringSlice(arr)
	}
	return nil
}

func toStringSlice(arr []any) []string {
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// RecomputeVersionFromTags 从 tags 列表按正则提取版本（有捕获组取第 1 组，否则取整段匹配）。
//
// 关键约束：配置了正则却无任何 tag 命中（或正则非法）时返回 nil，绝不回退到首个 tag；
// 仅当 regex 为 nil（未配置正则）时才取第一个 tag。
func RecomputeVersionFromTags(tags []string, regex *string) *string {
	if len(tags) == 0 {
		return nil
	}
	if regex == nil {
		v := tags[0]
		return &v
	}
	re, err := regexp.Compile(*regex)
	if err != nil {
		return nil
	}
	for _, tag := range tags {
		m := re.FindStringSubmatch(tag)
		if m == nil {
			continue
		}
		var v string
		if len(m) > 1 {
			v = m[1]
		} else {
			v = m[0]
		}
		return &v
	}
	return nil
}

// RecomputeVersionFromCache 基于缓存 data_json 的便捷封装。
func RecomputeVersionFromCache(dataJSON string, regex *string) *string {
	return RecomputeVersionFromTags(DecodeTags(dataJSON), regex)
}
