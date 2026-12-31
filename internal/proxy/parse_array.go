// parse_array.go 从代理规则 JS 中用状态机精确提取数组字符串元素与数组条目。
package proxy

import (
	"regexp"
)

// ExtractArray 提取指定数组声明中的所有字符串元素；括号不匹配或无元素返回 nil。
func ExtractArray(content, arrayName string) []string {
	pattern := regexp.QuoteMeta(arrayName) + `\s*=\s*\[`
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	loc := re.FindStringIndex(content)
	if loc == nil {
		return nil
	}
	start := loc[1] - 1
	bytes := []byte(content)
	i := start + 1
	depth := 1
	inString := false
	var quote byte
	for i < len(bytes) && depth > 0 {
		ch := bytes[i]
		if !inString && ch == '/' && i+1 < len(bytes) && bytes[i+1] == '/' {
			for i < len(bytes) && bytes[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			if inString && ch == quote {
				inString = false
			} else if !inString {
				inString = true
				quote = ch
			}
			i++
			continue
		}
		if inString && ch == '\\' && i+1 < len(bytes) {
			i += 2
			continue
		}
		if !inString {
			if ch == '[' {
				depth++
			} else if ch == ']' {
				depth--
			}
		}
		if depth > 0 {
			i++
		}
	}
	if depth != 0 {
		return nil
	}
	arrayContent := content[start+1 : i]
	items := []string{}
	ab := []byte(arrayContent)
	pos := 0
	for pos < len(ab) {
		if ab[pos] == ' ' || ab[pos] == '\n' || ab[pos] == '\r' || ab[pos] == '\t' {
			pos++
			continue
		}
		if ab[pos] == '/' && pos+1 < len(ab) && ab[pos+1] == '/' {
			for pos < len(ab) && ab[pos] != '\n' {
				pos++
			}
			continue
		}
		if ab[pos] == '\'' || ab[pos] == '"' {
			q := ab[pos]
			s := pos + 1
			pos++
			for pos < len(ab) && ab[pos] != q {
				if ab[pos] == '\\' && pos+1 < len(ab) {
					pos += 2
				} else {
					pos++
				}
			}
			if pos < len(ab) {
				items = append(items, string(ab[s:pos]))
				pos++
			}
		} else {
			pos++
		}
	}
	if len(items) == 0 {
		return nil
	}
	return items
}
