package langinfer

import (
	"reflect"
	"testing"
)

func ptr(s string) *string { return &s }

func TestInferFromDeps(t *testing.T) {
	tests := []struct {
		name                    string
		depends, make_, optDeps *string
		want                    []string
	}{
		{
			name:    "electron 包",
			depends: ptr(`["electron22-bin","gtk3"]`),
			make_:   ptr(`["npm","yarn"]`),
			want:    []string{Electron},
		},
		{
			name:    "rust 编译包（makedepends 命中）",
			depends: ptr(`["glibc","openssl"]`),
			make_:   ptr(`["rustup","cargo","git"]`),
			want:    []string{Rust},
		},
		{
			name:    "go 运行时依赖",
			depends: ptr(`["glibc","go"]`),
			want:    []string{Go},
		},
		{
			name:  "dart/flutter",
			make_: ptr(`["flutter"]`),
			want:  []string{Dart},
		},
		{
			name:    "java 版本约束与描述",
			depends: ptr(`["java-runtime>=17","gtk3"]`),
			optDeps: ptr(`["maven: build helper"]`),
			want:    []string{Java},
		},
		{
			name:    "c/c++ 兜底",
			depends: ptr(`["gtk3","glibc"]`),
			make_:   ptr(`["cmake","ninja","gcc"]`),
			want:    []string{C},
		},
		{
			name:    "命中具体语言时不追加 C/C++ 兜底",
			depends: ptr(`["electron30"]`),
			make_:   ptr(`["gcc","cmake"]`),
			want:    []string{Electron},
		},
		{
			name:    "python 依赖",
			depends: ptr(`["python","python-pyqt6"]`),
			want:    []string{Python},
		},
		{
			name:    "nodejs 应用归 TypeScript",
			depends: ptr(`["nodejs","npm"]`),
			want:    []string{TypeScript},
		},
		{
			name:    "无依赖",
			depends: ptr(`[]`),
			want:    nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Infer(tc.depends, tc.make_, tc.optDeps)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Infer = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInferNonJSONText(t *testing.T) {
	got := Infer(ptr("python, gtk3"), nil, nil)
	if !reflect.DeepEqual(got, []string{Python}) {
		t.Fatalf("非 JSON 依赖解析失败: %v", got)
	}
}
