// langinfer 根据 AUR 软件包的 depends / makedepends / optdepends 推断其移植技术栈
// （Electron、Rust、Go、C/C++、Dart、Java 等），用于软件管理页的编程语言筛选。
package langinfer

import (
	"encoding/json"
	"strings"
)

// 推断出的语言类别名称，与 enum_programming_languages.name 保持一致。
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

// Categories 是全部可推断的语言类别（固定展示/筛选顺序）。
var Categories = []string{
	Electron, TypeScript, Python, Go, C, Java, Kotlin, CSharp, Ruby, PHP, Rust, Dart,
}

// Infer 从三类依赖字段推断语言类别列表（按 Categories 顺序去重返回）。
// 无任何依赖时返回空切片。
func Infer(depends, makeDeps, optDeps *string) []string {
	pkgs := append(parseDeps(depends), parseDeps(makeDeps)...)
	pkgs = append(pkgs, parseDeps(optDeps)...)
	if len(pkgs) == 0 {
		return nil
	}
	has := func(match func(string) bool) bool {
		for _, p := range pkgs {
			if match(p) {
				return true
			}
		}
		return false
	}
	matched := map[string]bool{}
	if has(isElectron) {
		matched[Electron] = true
	}
	if has(isRust) {
		matched[Rust] = true
	}
	if has(isGo) {
		matched[Go] = true
	}
	if has(isDart) {
		matched[Dart] = true
	}
	if has(isJava) {
		matched[Java] = true
	}
	if has(isKotlin) {
		matched[Kotlin] = true
	}
	if has(isCSharp) {
		matched[CSharp] = true
	}
	if has(isPython) {
		matched[Python] = true
	}
	if has(isRuby) {
		matched[Ruby] = true
	}
	if has(isPHP) {
		matched[PHP] = true
	}
	// Electron 应用构建时也会依赖 npm/yarn/pnpm，命中 Electron 时不再归为 TypeScript。
	if !matched[Electron] && has(isTypeScript) {
		matched[TypeScript] = true
	}
	// C/C++ 编译工具链作为兜底：仅当没有命中更具体的语言类别时才标记。
	if len(matched) == 0 && has(isCToolchain) {
		matched[C] = true
	}
	out := make([]string, 0, len(matched))
	for _, name := range Categories {
		if matched[name] {
			out = append(out, name)
		}
	}
	return out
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

func isElectron(p string) bool {
	return strings.HasPrefix(p, "electron")
}

func isRust(p string) bool {
	return p == "rust" || p == "rustup" || p == "cargo" ||
		strings.HasPrefix(p, "rust-") || strings.HasPrefix(p, "cargo-")
}

func isGo(p string) bool {
	return p == "go" || p == "golang" || strings.HasPrefix(p, "golang-")
}

func isDart(p string) bool {
	return p == "dart" || strings.HasPrefix(p, "dart-") ||
		p == "flutter" || strings.HasPrefix(p, "flutter-")
}

func isJava(p string) bool {
	return p == "java-runtime" || p == "java-environment" ||
		strings.HasPrefix(p, "java-") || strings.HasPrefix(p, "jdk") ||
		strings.HasPrefix(p, "jre") || strings.HasPrefix(p, "openjdk") ||
		p == "maven" || p == "gradle" || p == "ant"
}

func isKotlin(p string) bool {
	return p == "kotlin" || strings.HasPrefix(p, "kotlin-")
}

func isCSharp(p string) bool {
	return strings.HasPrefix(p, "dotnet") || p == "mono" || strings.HasPrefix(p, "mono-")
}

func isPython(p string) bool {
	return p == "python" || strings.HasPrefix(p, "python-") ||
		strings.HasPrefix(p, "python2") || strings.HasPrefix(p, "python3") ||
		p == "pypy" || strings.HasPrefix(p, "pypy")
}

func isRuby(p string) bool {
	return p == "ruby" || strings.HasPrefix(p, "ruby-")
}

func isPHP(p string) bool {
	return p == "php" || strings.HasPrefix(p, "php-")
}

func isTypeScript(p string) bool {
	switch p {
	case "nodejs", "npm", "yarn", "pnpm", "nvm", "bun", "deno", "typescript":
		return true
	}
	return strings.HasPrefix(p, "nodejs-")
}

func isCToolchain(p string) bool {
	switch p {
	case "gcc", "clang", "g++", "cmake", "meson", "ninja", "make",
		"autoconf", "automake", "libtool", "pkgconf", "qmake",
		"extra-cmake-modules":
		return true
	}
	return strings.HasPrefix(p, "qt5-") || strings.HasPrefix(p, "qt6-")
}
