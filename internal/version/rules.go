// rules.go 负责上游版本归一化的前缀/后缀清洗规则。
package version

// CleanupRules 定义上游版本串清洗时剥离的前缀与后缀集合。
type CleanupRules struct {
	Prefixes []string
	Suffixes []string
}

// DefaultCleanupRules 返回默认规则（与旧版 versions/rules.rs 一致）。
func DefaultCleanupRules() CleanupRules {
	return CleanupRules{
		Prefixes: []string{
			"release-", "v", "V", "version-", "ver-", "tag-",
		},
		Suffixes: []string{
			"-release", "-uos", "-arch", "-linux", "-debian", "-ubuntu",
			"-fedora", "-centos", "-alpha", "-beta", "-rc", "-pre", "-dev",
			"-stable", "-latest",
		},
	}
}

// AddPrefix 追加前缀（已存在则不重复添加）。
func (r *CleanupRules) AddPrefix(prefix string) {
	for _, p := range r.Prefixes {
		if p == prefix {
			return
		}
	}
	r.Prefixes = append(r.Prefixes, prefix)
}

// RemovePrefix 移除指定前缀的所有出现。
func (r *CleanupRules) RemovePrefix(prefix string) {
	out := r.Prefixes[:0]
	for _, p := range r.Prefixes {
		if p != prefix {
			out = append(out, p)
		}
	}
	r.Prefixes = out
}

// AddSuffix 追加后缀（已存在则不重复添加）。
func (r *CleanupRules) AddSuffix(suffix string) {
	for _, s := range r.Suffixes {
		if s == suffix {
			return
		}
	}
	r.Suffixes = append(r.Suffixes, suffix)
}

// RemoveSuffix 移除指定后缀的所有出现。
func (r *CleanupRules) RemoveSuffix(suffix string) {
	out := r.Suffixes[:0]
	for _, s := range r.Suffixes {
		if s != suffix {
			out = append(out, s)
		}
	}
	r.Suffixes = out
}

// ClearPrefixes 清空前缀集合。
func (r *CleanupRules) ClearPrefixes() { r.Prefixes = nil }

// ClearSuffixes 清空后缀集合。
func (r *CleanupRules) ClearSuffixes() { r.Suffixes = nil }

// ExtendPrefixes 批量追加前缀。
func (r *CleanupRules) ExtendPrefixes(prefixes ...string) {
	for _, p := range prefixes {
		r.AddPrefix(p)
	}
}

// ExtendSuffixes 批量追加后缀。
func (r *CleanupRules) ExtendSuffixes(suffixes ...string) {
	for _, s := range suffixes {
		r.AddSuffix(s)
	}
}
