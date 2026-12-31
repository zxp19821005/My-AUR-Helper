// sysops_sudoers.go 提供 sudoers 规则模板、免密探测与系统用户名读取。
package service

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
)

// CacheCleanupRule 是缓存清理实际执行的 sudo 规则（与 CACHE_CLEANUP_ARGS 逐 token 一致）。
const CacheCleanupRule = "/usr/bin/find /var/cache/pacman/pkg/ -mindepth 1 -delete"

// CacheCleanupArgs 是 clean_system_cache 传给 sudo 的完整参数表。
var CacheCleanupArgs = []string{
	"-n", "/usr/bin/find", "/var/cache/pacman/pkg/", "-mindepth", "1", "-delete",
}

// sudoersFile 是备份安装 / 缓存安装 / 缓存清理三个入口共用的片段文件。
const sudoersFile = "/etc/sudoers.d/aur-helper-backup"

// sudoTimeout 是探测/系统命令的默认超时。
const sudoTimeout = 30 * time.Second

// BuildSudoersAppendCommand 生成幂等追加一条 sudoers 规则的提权命令。
func BuildSudoersAppendCommand(rule, line string) string {
	return "sudo sh -c 'grep -qF \"" + rule + "\" " + sudoersFile +
		" || printf \"%s\\n\" \"" + line + "\" >> " + sudoersFile +
		"; chmod 440 " + sudoersFile + "'"
}

// SudoPrivilegesText 免交互列出当前用户生效的 sudo 权限文本。
func SudoPrivilegesText(ctx context.Context) (string, bool) {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), sudoTimeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "sudo", "-n", "-l")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", false
	}
	return string(out), true
}

// HasNopasswdRule 判断 sudo -n -l 输出中是否存在包含指定命令片段的 NOPASSWD 规则行。
func HasNopasswdRule(text, rule string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "NOPASSWD:") && strings.Contains(line, rule) {
			return true
		}
	}
	return false
}

// IsRuleEffective 判断单条规则是否已对当前用户生效。
func IsRuleEffective(ctx context.Context, rule string) bool {
	text, ok := SudoPrivilegesText(ctx)
	if !ok {
		return false
	}
	return HasNopasswdRule(text, rule)
}

// AreAllRulesEffective 判断一组规则是否全部生效。
func AreAllRulesEffective(ctx context.Context, rules []string) bool {
	text, ok := SudoPrivilegesText(ctx)
	if !ok {
		return false
	}
	for _, r := range rules {
		if !HasNopasswdRule(text, r) {
			return false
		}
	}
	return true
}

// IsAnyRuleEffective 判断一组规则中是否至少一条生效。
func IsAnyRuleEffective(ctx context.Context, rules []string) bool {
	text, ok := SudoPrivilegesText(ctx)
	if !ok {
		return false
	}
	for _, r := range rules {
		if HasNopasswdRule(text, r) {
			return true
		}
	}
	return false
}

// CurrentUsername 读取当前用户名（whoami stdout 去首尾空白）。
func CurrentUsername(ctx context.Context) (string, error) {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), sudoTimeout)
		defer cancel()
	}
	out, err := exec.CommandContext(ctx, "whoami").Output()
	if err != nil {
		return "", apperr.Newf(apperr.CodeSystemCommand, "获取用户名失败: %v", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// BuildPacmanInstallRules 生成对 dir 下至多三层执行 pacman -U 的 NOPASSWD 规则片段。
func BuildPacmanInstallRules(dir string) string {
	d := strings.TrimRight(dir, "/")
	return "/usr/bin/pacman -U --noconfirm " + d + "/*, /usr/bin/pacman -U --noconfirm " + d + "/*/*, /usr/bin/pacman -U --noconfirm " + d + "/*/*/*"
}

// pacmanInstallBase 返回某目录的基础免密匹配片段。
func pacmanInstallBase(dir string) string {
	return "/usr/bin/pacman -U --noconfirm " + strings.TrimRight(dir, "/")
}
