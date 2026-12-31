// comparison.go 实现 ALPM 风格 + 项目自定义扩展的版本比较（vercmp）。
package version

import (
	"strconv"
	"strings"
)

// Comparison 是版本比较结果。
type Comparison int

const (
	LessThan Comparison = iota
	GreaterThan
	Equal
	Incomparable
)

// IsPrerelease 判断版本串是否包含预发布关键词。
func IsPrerelease(version string) bool {
	lower := strings.ToLower(version)
	for _, kw := range []string{"alpha", "beta", "rc", "pre", "dev", "snapshot"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// CompareVercmp 比较两个版本串（trim 后比较）。
func CompareVercmp(a, b string) Comparison {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == b {
		return Equal
	}

	if IsRFormat(a) && IsRFormat(b) {
		ac, aok := ExtractCommitCount(a)
		bc, bok := ExtractCommitCount(b)
		if aok && bok {
			switch {
			case ac < bc:
				return LessThan
			case ac > bc:
				return GreaterThan
			default:
				return Equal
			}
		}
		return Incomparable
	}

	aEpoch, aRest := SplitEpoch(a)
	bEpoch, bRest := SplitEpoch(b)
	switch {
	case aEpoch != nil && bEpoch != nil:
		if *aEpoch < *bEpoch {
			return LessThan
		}
		if *aEpoch > *bEpoch {
			return GreaterThan
		}
	case aEpoch != nil:
		return GreaterThan
	case bEpoch != nil:
		return LessThan
	}

	aVer, aPkgrel := splitPkgrel(aRest)
	bVer, bPkgrel := splitPkgrel(bRest)

	cmp := compareComponentsList(SplitComponents(aVer), SplitComponents(bVer))
	if cmp != Equal {
		return cmp
	}
	ap := aPkgrel
	bp := bPkgrel
	switch {
	case ap < bp:
		return LessThan
	case ap > bp:
		return GreaterThan
	default:
		return Equal
	}
}

// SplitEpoch 分离 epoch 前缀；无有效数字 epoch 时返回 (nil, version)。
func SplitEpoch(version string) (*uint32, string) {
	if idx := strings.Index(version, ":"); idx >= 0 {
		if v, err := strconv.ParseUint(version[:idx], 10, 32); err == nil {
			e := uint32(v)
			return &e, version[idx+1:]
		}
	}
	return nil, version
}

// splitPkgrel 将去掉 epoch 的版本串拆为 (pkgver, pkgrel)；末尾 '-' 后为纯数字才视为 pkgrel。
func splitPkgrel(rest string) (string, uint32) {
	if idx := strings.LastIndex(rest, "-"); idx >= 0 {
		tail := rest[idx+1:]
		if tail != "" && allASCIIDigits(tail) {
			if n, err := strconv.ParseUint(tail, 10, 32); err == nil {
				return rest[:idx], uint32(n)
			}
		}
	}
	return rest, 0
}

// SplitComponents 按数字/字母切换、~ 与非字母数字分隔符拆分为比较组件。
func SplitComponents(version string) []string {
	var components []string
	var current []rune
	prevIsDigit := false
	inTilde := false

	for _, c := range version {
		switch {
		case c == '~':
			if len(current) > 0 {
				components = append(components, string(current))
			}
			current = []rune{'~'}
			inTilde = true
			prevIsDigit = false
		case inTilde:
			if isASCIIAlphaNum(c) || c == '_' {
				current = append(current, c)
			} else {
				components = append(components, string(current))
				current = nil
				inTilde = false
				prevIsDigit = false
			}
		case c == '_':
			current = append(current, c)
			prevIsDigit = false
		case c >= '0' && c <= '9':
			if !prevIsDigit && len(current) > 0 && current[len(current)-1] != '_' {
				components = append(components, string(current))
				current = nil
			}
			current = append(current, c)
			prevIsDigit = true
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			if prevIsDigit && len(current) > 0 && current[len(current)-1] != '_' {
				components = append(components, string(current))
				current = nil
			}
			current = append(current, c)
			prevIsDigit = false
		default:
			if len(current) > 0 {
				components = append(components, string(current))
				current = nil
			}
			prevIsDigit = false
		}
	}
	if len(current) > 0 {
		components = append(components, string(current))
	}
	return components
}

// IsPrereleaseComponent 判断组件是否以预发布关键词开头。
func IsPrereleaseComponent(s string) bool {
	for _, kw := range []string{"alpha", "beta", "rc", "pre", "dev"} {
		if strings.HasPrefix(s, kw) {
			return true
		}
	}
	return false
}

// CompareComponent 比较单个版本组件。
func CompareComponent(a, b string) Comparison {
	aTilde := strings.HasPrefix(a, "~")
	bTilde := strings.HasPrefix(b, "~")
	if aTilde && !bTilde {
		return LessThan
	}
	if !aTilde && bTilde {
		return GreaterThan
	}

	aClean := strings.TrimLeft(a, "~")
	bClean := strings.TrimLeft(b, "~")
	if aClean == "" && bClean == "" {
		return Equal
	}
	if aClean == "" {
		return LessThan
	}
	if bClean == "" {
		return GreaterThan
	}

	aPre := IsPrereleaseComponent(aClean)
	bPre := IsPrereleaseComponent(bClean)
	if aPre && !bPre {
		return LessThan
	}
	if !aPre && bPre {
		return GreaterThan
	}

	aNum, aErr := strconv.ParseInt(aClean, 10, 64)
	bNum, bErr := strconv.ParseInt(bClean, 10, 64)
	switch {
	case aErr == nil && bErr == nil:
		if aNum < bNum {
			return LessThan
		}
		if aNum > bNum {
			return GreaterThan
		}
		return Equal
	case aErr == nil:
		return LessThan
	case bErr == nil:
		return GreaterThan
	default:
		if aClean < bClean {
			return LessThan
		}
		if aClean > bClean {
			return GreaterThan
		}
		return Equal
	}
}

func compareComponentsList(a, b []string) Comparison {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		switch CompareComponent(a[i], b[i]) {
		case LessThan:
			return LessThan
		case GreaterThan:
			return GreaterThan
		}
	}
	if len(a) == len(b) {
		return Equal
	}
	if len(a) > len(b) {
		if hasPrereleaseExtra(a[len(b):]) {
			return LessThan
		}
		return GreaterThan
	}
	if hasPrereleaseExtra(b[len(a):]) {
		return GreaterThan
	}
	return LessThan
}

func hasPrereleaseExtra(extra []string) bool {
	for _, c := range extra {
		if strings.HasPrefix(c, "~") || IsPrereleaseComponent(c) {
			return true
		}
	}
	return false
}

func parseUint64(s string) (uint64, error) {
	return strconv.ParseUint(s, 10, 64)
}
