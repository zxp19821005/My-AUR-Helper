// langinfer 根据用户自定义的语言规则，从 AUR 软件包的 depends / makedepends /
// optdepends 推断其技术栈类别（Electron、Rust、Go、C/C++、Dart、Java 等），
// 用于软件管理页的编程语言筛选。
package langinfer

import (
	"encoding/json"
	"strings"
)

// 默认语言类别名称，与 enum_programming_languages.name 保持一致。
const (
	Electron   = "Electron"
	TypeScript = "TypeScript"
	Python     = "Python"
	Go         = "Go"
	C          = "C/C++"
	Java       = "Java"
	Kotlin     = "Kotlin"
	CSharp     = "C#"
	Ruby       = "Ruby"
	PHP        = "PHP"
	Rust       = "Rust"
	Dart       = "Dart"
)

// Categories 是全部默认可推断的语言类别（固定展示顺序）。
var Categories = []string{
	Electron, TypeScript, Python, Go, C, Java, Kotlin, CSharp, Ruby, PHP, Rust, Dart,
}

// Rule 描述一条语言判定规则：依赖包名命中任一关键词，且未命中任一排除关键词，
// 即判定为该语言；Fallback 为真时仅在没有命中其他任何语言时才生效。
type Rule struct {
	Name            string
	Keywords        string
	ExcludeKeywords string
	Fallback        bool
}

// DefaultRules 返回预置的默认语言规则（与旧版硬编码推断语义保持一致）。
func DefaultRules() []Rule {
	return []Rule{
		{Name: Electron, Keywords: "electron*"},
		{Name: TypeScript, Keywords: "nodejs, nodejs-*, npm, yarn, pnpm, nvm, bun, deno, typescript", ExcludeKeywords: "electron*"},
		{Name: Python, Keywords: "python, python-*, python2*, python3*, pypy*"},
		{Name: Go, Keywords: "go, golang, golang-*"},
		{Name: C, Keywords: "gcc, clang, g++, cmake, meson, ninja, make, autoconf, automake, libtool, pkgconf, qmake, extra-cmake-modules, qt5-*, qt6-*", Fallback: true},
		{Name: Java, Keywords: "java-runtime, java-environment, java-*, jdk*, jre*, openjdk*, maven, gradle, ant"},
		{Name: Kotlin, Keywords: "kotlin, kotlin-*"},
		{Name: CSharp, Keywords: "dotnet*, mono, mono-*"},
		{Name: Ruby, Keywords: "ruby, ruby-*"},
		{Name: PHP, Keywords: "php, php-*"},
		{Name: Rust, Keywords: "rust, rustup, cargo, rust-*, cargo-*"},
		{Name: Dart, Keywords: "dart, dart-*, flutter, flutter-*"},
	}
}

// Infer 使用默认规则从三类依赖字段推断语言类别列表。
func Infer(depends, makeDeps, optDeps *string) []string {
	return InferWithRules(depends, makeDeps, optDeps, DefaultRules())
}

// InferWithRules 按给定规则从三类依赖字段推断语言类别列表（按规则顺序去重返回）。
// 无任何依赖或未命中规则时返回 nil。
func InferWithRules(depends, makeDeps, optDeps *string, rules []Rule) []string {
	pkgs := append(parseDeps(depends), parseDeps(makeDeps)...)
	pkgs = append(pkgs, parseDeps(optDeps)...)
	if len(pkgs) == 0 || len(rules) == 0 {
		return nil
	}
	matched := map[string]bool{}
	// 先匹配普通规则。
	for _, r := range rules {
		if r.Fallback || r.Name == "" {
			continue
		}
		if matchRule(pkgs, r) {
			matched[r.Name] = true
		}
	}
	// 再匹配兜底规则（仅当没有任何普通规则命中）。
	if len(matched) == 0 {
		for _, r := range rules {
			if !r.Fallback || r.Name == "" {
				continue
			}
			if matchRule(pkgs, r) {
				matched[r.Name] = true
			}
		}
	}
	out := make([]string, 0, len(matched))
	seen := map[string]bool{}
	for _, r := range rules {
		if matched[r.Name] && !seen[r.Name] {
			seen[r.Name] = true
			out = append(out, r.Name)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// matchRule 判断依赖包列表是否命中规则：至少命中一个关键词，且未命中任一排除关键词。
func matchRule(pkgs []string, r Rule) bool {
	keywords := SplitKeywords(r.Keywords)
	if len(keywords) == 0 {
		return false
	}
	excludes := SplitKeywords(r.ExcludeKeywords)
	for _, p := range pkgs {
		for _, kw := range excludes {
			if MatchKeyword(p, kw) {
				return false
			}
		}
	}
	for _, p := range pkgs {
		for _, kw := range keywords {
			if MatchKeyword(p, kw) {
				return true
			}
		}
	}
	return false
}

// SplitKeywords 将关键词文本按逗号、斜杠、顿号、分号或空白拆分为小写关键词列表。
func SplitKeywords(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', '，', '/', '、', ';', '；', ' ', '\t', '\n', '\r':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if kw := strings.ToLower(strings.TrimSpace(f)); kw != "" {
			out = append(out, kw)
		}
	}
	return out
}

// MatchKeyword 判断规范化后的依赖包名是否命中小写关键词。
// 支持：
//   - 精确匹配（rust）
//   - 以 * 结尾的前缀匹配（electron*、qt5-*）
//   - 以 - 结尾的前缀匹配（java-）
//   - 默认包名前缀：关键词后紧跟 "-" 或数字（electron 命中 electron22-bin，python 命中 python3）
func MatchKeyword(dep, kw string) bool {
	if dep == "" || kw == "" {
		return false
	}
	if strings.HasSuffix(kw, "*") {
		return strings.HasPrefix(dep, strings.TrimSuffix(kw, "*"))
	}
	if strings.HasSuffix(kw, "-") {
		return strings.HasPrefix(dep, kw)
	}
	if dep == kw {
		return true
	}
	if strings.HasPrefix(dep, kw) && len(dep) > len(kw) {
		c := dep[len(kw)]
		if c == '-' || (c >= '0' && c <= '9') {
			return true
		}
	}
	return false
}

// parseDeps 解析 JSON 数组（或普通分隔文本）形式的依赖列表，返回规范化包名。
func parseDeps(raw *string) []string {
	if raw == nil {
		return nil
	}
	text := strings.TrimSpace(*raw)
	if text == "" {
		return nil
	}
	var arr []string
	if err := json.Unmarshal([]byte(text), &arr); err != nil {
		arr = strings.FieldsFunc(text, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '\n'
		})
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		name := normalizeDep(item)
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// normalizeDep 去除 optdepends 描述、版本约束与首尾空白，转为小写包名。
func normalizeDep(item string) string {
	s := strings.TrimSpace(item)
	if s == "" {
		return ""
	}
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexAny(s, "<>=:"); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(strings.TrimSpace(s))
}
