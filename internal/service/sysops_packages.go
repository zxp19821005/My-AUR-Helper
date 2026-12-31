// sysops_packages.go 实现包信息查询、安装、缓存清理与 GitHub tags 缓存管理。
package service

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// pacmanWriteMu 串行化所有 pacman 写事务（安装），避免争抢 db.lck。
var pacmanWriteMu sync.Mutex

// cacheFileSuffixes 是自定义缓存目录中可安全删除的文件后缀白名单。
var cacheFileSuffixes = []string{".pkg.tar.zst", ".SRCINFO", "PKGBUILD"}

// cacheSubdirWhitelist 是自定义缓存目录中可安全删除的子目录白名单。
var cacheSubdirWhitelist = map[string]bool{"pkg": true, "src": true, ".BUILD": true, ".SRCINFO": true}

func execTimeout(ctx context.Context, name string, args ...string) (string, string, error) {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// PacmanPackageInfo 查询本地包文件元信息（pacman -Qip）。
func PacmanPackageInfo(ctx context.Context, packagePath string) (string, error) {
	stdout, stderr, err := execTimeout(ctx, "pacman", "-Qip", packagePath)
	if err != nil {
		return "", apperr.Newf(apperr.CodeSystemCommand, "pacman -Qip 失败: %s", strings.TrimSpace(stderr))
	}
	return stdout, nil
}

// InstallPackageLocked 在全局写锁保护下执行 sudo pacman -U --noconfirm <path>。
func InstallPackageLocked(ctx context.Context, packagePath, logContext string) (string, error) {
	pacmanWriteMu.Lock()
	defer pacmanWriteMu.Unlock()
	stdout, stderr, err := execTimeout(ctx, "sudo", "pacman", "-U", "--noconfirm", packagePath)
	if err != nil {
		return "", apperr.Newf(apperr.CodeSystemCommand, "安装失败:\n%s", stderr)
	}
	_ = logContext
	return stdout, nil
}

// cacheAllowedRoots 返回缓存包路径校验允许的根目录（启用的缓存目录 + 系统缓存）。
func cacheAllowedRoots(st *store.Store) []string {
	var roots []string
	for _, d := range GetCacheDirs(st) {
		roots = append(roots, d.Path)
	}
	const system = "/var/cache/pacman/pkg"
	found := false
	for _, r := range roots {
		if filepath.Clean(r) == system {
			found = true
			break
		}
	}
	if !found {
		roots = append(roots, system)
	}
	return roots
}

// CheckSudoersConfig 检测备份安装 sudoers 免密配置是否可用。
func CheckSudoersConfig(ctx context.Context, st *store.Store) bool {
	backupDir := ReadBackupDir(st)
	return IsRuleEffective(ctx, pacmanInstallBase(backupDir))
}

// GetSudoersCommand 生成备份安装 sudoers 追加命令。
func GetSudoersCommand(ctx context.Context, st *store.Store) (string, error) {
	username, err := CurrentUsername(ctx)
	if err != nil {
		return "", err
	}
	backupDir := ReadBackupDir(st)
	rule := BuildPacmanInstallRules(backupDir)
	line := username + " ALL=(ALL) NOPASSWD: " + rule
	return BuildSudoersAppendCommand(rule, line), nil
}

// CheckCacheInstallSudoers 检测缓存安装 sudoers 免密配置是否可用。
func CheckCacheInstallSudoers(ctx context.Context, st *store.Store) bool {
	var bases []string
	for _, d := range cacheAllowedRoots(st) {
		bases = append(bases, pacmanInstallBase(d))
	}
	return IsAnyRuleEffective(ctx, bases)
}

// GetCacheInstallSudoersCommand 生成缓存安装 sudoers 追加命令。
func GetCacheInstallSudoersCommand(ctx context.Context, st *store.Store) (string, error) {
	username, err := CurrentUsername(ctx)
	if err != nil {
		return "", err
	}
	dirs := cacheAllowedRoots(st)
	var bases, rules []string
	for _, d := range dirs {
		bases = append(bases, pacmanInstallBase(d))
		rules = append(rules, BuildPacmanInstallRules(d))
	}
	if AreAllRulesEffective(ctx, bases) {
		return "sudoers 配置已包含缓存安装规则，无需重复配置", nil
	}
	rule := strings.Join(rules, ", ")
	line := username + " ALL=(ALL) NOPASSWD: " + rule
	return BuildSudoersAppendCommand(rule, line), nil
}

// CheckCacheCleanupSudoers 检测缓存清理 sudoers 配置是否可用。
func CheckCacheCleanupSudoers(ctx context.Context) bool {
	if _, err := os.Stat("/var/cache/pacman/pkg"); err != nil {
		return true
	}
	return IsRuleEffective(ctx, CacheCleanupRule)
}

// GetCacheCleanupSudoersCommand 生成缓存清理 sudoers 追加命令。
func GetCacheCleanupSudoersCommand(ctx context.Context) (string, error) {
	if IsRuleEffective(ctx, CacheCleanupRule) {
		return "sudoers 配置已包含缓存清理规则，无需重复配置", nil
	}
	username, err := CurrentUsername(ctx)
	if err != nil {
		return "", err
	}
	line := username + " ALL=(ALL) NOPASSWD: " + CacheCleanupRule
	return BuildSudoersAppendCommand(CacheCleanupRule, line), nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func validPkgname(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("@._+-", c) {
			continue
		}
		return false
	}
	return true
}

// GetPackageVersion 返回已安装包的版本号（pacman -Qi）。
func GetPackageVersion(ctx context.Context, pkgname string) (string, error) {
	if !validPkgname(pkgname) {
		return "", apperr.Newf(apperr.CodeInvalidInput, "无效的包名: %s", pkgname)
	}
	stdout, stderr, err := execTimeout(ctx, "pacman", "-Qi", pkgname)
	if err != nil {
		return "", apperr.Newf(apperr.CodePackageNotFound, "软件包未安装: %s", strings.TrimSpace(stderr))
	}
	for _, line := range strings.Split(stdout, "\n") {
		if v, ok := strings.CutPrefix(line, "Version        : "); ok {
			return v, nil
		}
	}
	return "", apperr.New(apperr.CodeParseError, "无法解析版本号")
}

// ListInstalledPackages 返回所有已安装包名（pacman -Qq）。
func ListInstalledPackages(ctx context.Context) ([]string, error) {
	stdout, stderr, err := execTimeout(ctx, "pacman", "-Qq")
	if err != nil {
		return nil, apperr.New(apperr.CodeSystemCommand, strings.TrimSpace(stderr))
	}
	var out []string
	for _, line := range strings.Split(stdout, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out, nil
}

// ClearGitHubTagCache 清除全部 GitHub tags 缓存。
func ClearGitHubTagCache(st *store.Store) (int64, error) {
	return st.ClearAllCaches()
}

// ClearExpiredGitHubTagCache 清除已过期的 GitHub tags 缓存。
func ClearExpiredGitHubTagCache(st *store.Store) (int64, error) {
	return st.ClearExpiredCaches()
}

// GitHubTagCacheStats 是 tags 缓存统计结果。
type GitHubTagCacheStats struct {
	Count      int64 `json:"count"`
	TTLSeconds int64 `json:"ttl_seconds"`
}

// GetGitHubTagCacheStats 返回 tags 缓存条数与 TTL。
func GetGitHubTagCacheStats(st *store.Store) (*GitHubTagCacheStats, error) {
	count, err := st.CacheCount()
	if err != nil {
		return nil, err
	}
	ttl, err := st.GetCacheTTLSeconds()
	if err != nil {
		return nil, err
	}
	return &GitHubTagCacheStats{Count: count, TTLSeconds: ttl}, nil
}
