// comparison_test.go 覆盖 TEST_SEMANTICS T001–T012（vercmp 版本比较）。
package version

import (
	"os/exec"
	"strings"
	"testing"
)

func assertCmp(t *testing.T, a, b string, want Comparison) {
	t.Helper()
	if got := CompareVercmp(a, b); got != want {
		t.Errorf("CompareVercmp(%q, %q) = %v, want %v", a, b, got, want)
	}
}

func TestT001Equal(t *testing.T) {
	assertCmp(t, "1.2.3", "1.2.3", Equal)
	assertCmp(t, "2:1.2.3", "2:1.2.3", Equal)
	assertCmp(t, "1.2.3-1", "1.2.3-1", Equal)
}

func TestT002SimpleComparison(t *testing.T) {
	assertCmp(t, "1.2.3", "1.2.4", LessThan)
	assertCmp(t, "1.2.4", "1.2.3", GreaterThan)
	assertCmp(t, "1.3.0", "1.2.9", GreaterThan)
	assertCmp(t, "2.0.0", "1.9.9", GreaterThan)
}

func TestT003Epoch(t *testing.T) {
	assertCmp(t, "2:1.0.0", "1:1.0.0", GreaterThan)
	assertCmp(t, "1:1.0.0", "2:1.0.0", LessThan)
	assertCmp(t, "1:1.0.0", "1:1.0.0", Equal)
	assertCmp(t, "1:1.0.0", "1.0.0", GreaterThan)
	assertCmp(t, "1.0.0", "1:1.0.0", LessThan)
}

func TestT004Tilde(t *testing.T) {
	assertCmp(t, "1.2.3~beta", "1.2.3", LessThan)
	assertCmp(t, "1.2.3", "1.2.3~beta", GreaterThan)
	assertCmp(t, "1.2.3~alpha", "1.2.3~beta", LessThan)
}

func TestT005AlphaNumeric(t *testing.T) {
	assertCmp(t, "1.2.3a", "1.2.3", GreaterThan)
	assertCmp(t, "1.2.3", "1.2.3a", LessThan)
	assertCmp(t, "1.2.3a", "1.2.3b", LessThan)
	assertCmp(t, "1.2.3b", "1.2.3a", GreaterThan)
}

func TestT006ReleaseCandidate(t *testing.T) {
	assertCmp(t, "1.2.3rc1", "1.2.3", LessThan)
	assertCmp(t, "1.2.3", "1.2.3rc1", GreaterThan)
	assertCmp(t, "1.2.3rc2", "1.2.3rc1", GreaterThan)
}

func TestT007BuildMetadata(t *testing.T) {
	assertCmp(t, "1.2.3+build1", "1.2.3", GreaterThan)
	assertCmp(t, "1.2.3", "1.2.3+build1", LessThan)
}

func TestT008Underscore(t *testing.T) {
	assertCmp(t, "1.2.3_beta", "1.2.3", GreaterThan)
	assertCmp(t, "1.2.3_beta1", "1.2.3_beta2", LessThan)
}

func TestT009DifferentLengths(t *testing.T) {
	assertCmp(t, "1.2", "1.2.3", LessThan)
	assertCmp(t, "1.2.3", "1.2", GreaterThan)
	assertCmp(t, "1.2.0", "1.2", GreaterThan)
}

func TestT010Complex(t *testing.T) {
	assertCmp(t, "2:1.2.3~alpha-1", "2:1.2.3", LessThan)
	assertCmp(t, "2:1.2.3_beta", "1:1.2.3", GreaterThan)
	assertCmp(t, "1.2.3-1", "1.2.3-2", LessThan)
}

func TestT011PkgrelNotPositional(t *testing.T) {
	assertCmp(t, "2:9.0.1-1", "2:9.0-5", GreaterThan)
	assertCmp(t, "2:9.0-5", "2:9.0.1", LessThan)
	assertCmp(t, "1.2-5", "1.2.3-1", LessThan)
	assertCmp(t, "1.2.3-1", "1.2.3-5", LessThan)
	assertCmp(t, "1.2.3-5", "1.2.3-1", GreaterThan)
	assertCmp(t, "1.2.3-1", "1.2.3", GreaterThan)
}

func TestT012MatchesSystemVercmp(t *testing.T) {
	if _, err := exec.LookPath("vercmp"); err != nil {
		t.Skip("当前环境无系统 vercmp 命令，跳过一致性对照")
	}
	cases := []struct {
		a, b string
		want Comparison
	}{
		{"1.2.3", "1.2.4", LessThan},
		{"1.2.10", "1.2.9", GreaterThan},
		{"1.0", "1.0.0", LessThan},
		{"1.0b", "1.0a", GreaterThan},
		{"1.0rc1", "1.0", LessThan},
		{"1.0-1", "1.0-2", LessThan},
		{"2:1.0", "1:9.9", GreaterThan},
		{"9.0.1-1", "9.0-5", GreaterThan},
		{"1.0", "1.0", Equal},
		{"1.0+build1", "1.0", GreaterThan},
		{"2.0.1.r0.g30a6260", "2.0.1.r5.g9a27946", LessThan},
	}
	for _, c := range cases {
		out, err := exec.Command("vercmp", c.a, c.b).Output()
		if err != nil {
			t.Fatalf("vercmp %q %q 执行失败: %v", c.a, c.b, err)
		}
		sys := strings.TrimSpace(string(out))
		var sysCmp Comparison
		switch sys {
		case "-1":
			sysCmp = LessThan
		case "0":
			sysCmp = Equal
		case "1":
			sysCmp = GreaterThan
		default:
			t.Fatalf("vercmp 输出异常: %q", sys)
		}
		if sysCmp != c.want {
			t.Errorf("系统 vercmp 基准值变化: %q vs %q = %q, want %d", c.a, c.b, sys, c.want)
		}
		assertCmp(t, c.a, c.b, c.want)
	}
}
