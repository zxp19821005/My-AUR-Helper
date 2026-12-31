// cache_test.go 覆盖 TEST_SEMANTICS T124–T129（内存缓存生命周期）。
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testConfig(dir string) Config {
	return Config{
		Enabled:           true,
		MaxEntries:        100,
		TTLSecs:           300,
		WriteIntervalSecs: 0,
		Dir:               dir,
	}
}

func tempDir(t *testing.T, tag string) string {
	t.Helper()
	dir := filepath.Join(os.TempDir(), "my_aur_helper_cache_test_"+tag+"_"+time.Now().Format("150405.000000000"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestT124GetOrLoadMissThenHit(t *testing.T) {
	dir := tempDir(t, "miss_hit")
	cm := NewManager(testConfig(dir))
	loads := 0
	data, err := GetOrLoad(cm, DomainLanguages, func() ([]int, error) {
		loads++
		return []int{1, 2, 3}, nil
	})
	if err != nil || len(data) != 3 || loads != 1 {
		t.Fatalf("首次 miss 结果异常: data=%v loads=%d err=%v", data, loads, err)
	}
	data2, err := GetOrLoad(cm, DomainLanguages, func() ([]int, error) {
		loads++
		return []int{9}, nil
	})
	if err != nil || len(data2) != 3 || data2[0] != 1 || loads != 1 {
		t.Fatalf("第二次应命中缓存: data=%v loads=%d err=%v", data2, loads, err)
	}
}

func TestT125InvalidateForcesReload(t *testing.T) {
	dir := tempDir(t, "invalidate")
	cm := NewManager(testConfig(dir))
	if _, err := GetOrLoad(cm, DomainSettings, func() (int, error) { return 1, nil }); err != nil {
		t.Fatal(err)
	}
	cm.Invalidate(DomainSettings)
	data, err := GetOrLoad(cm, DomainSettings, func() (int, error) { return 2, nil })
	if err != nil || data != 2 {
		t.Fatalf("invalidate 后应重新加载: data=%d err=%v", data, err)
	}
}

func TestT126FlushAndLoadFromDisk(t *testing.T) {
	dir := tempDir(t, "flush")
	cm := NewManager(testConfig(dir))
	if _, err := GetOrLoad(cm, DomainLicenses, func() ([]int, error) { return []int{10, 20}, nil }); err != nil {
		t.Fatal(err)
	}
	written, err := cm.Flush()
	if err != nil || written != 1 {
		t.Fatalf("Flush = (%d,%v), want (1,nil)", written, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "licenses.json")); err != nil {
		t.Fatalf("licenses.json 未生成: %v", err)
	}

	cm2 := NewManager(testConfig(dir))
	if err := cm2.LoadFromDisk(); err != nil {
		t.Fatal(err)
	}
	data, err := GetOrLoad(cm2, DomainLicenses, func() ([]int, error) { return []int{0}, nil })
	if err != nil || len(data) != 2 || data[0] != 10 || data[1] != 20 {
		t.Fatalf("应从磁盘恢复数据: data=%v err=%v", data, err)
	}
}

func TestT127ExpiredEntryDroppedOnDiskLoad(t *testing.T) {
	dir := tempDir(t, "expired")
	cm := NewManager(testConfig(dir))
	if _, err := GetOrLoad(cm, DomainLanguages, func() ([]int, error) { return []int{1}, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Flush(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "languages.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var pc Persisted
	if err := json.Unmarshal(content, &pc); err != nil {
		t.Fatal(err)
	}
	pc.Meta.ExpiresAt = 1
	updated, err := json.Marshal(pc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, updated, 0o644); err != nil {
		t.Fatal(err)
	}

	cm2 := NewManager(testConfig(dir))
	if err := cm2.LoadFromDisk(); err != nil {
		t.Fatal(err)
	}
	data, err := GetOrLoad(cm2, DomainLanguages, func() ([]int, error) { return []int{2}, nil })
	if err != nil || len(data) != 1 || data[0] != 2 {
		t.Fatalf("过期条目应丢弃并回源: data=%v err=%v", data, err)
	}
}

func TestT128DisabledCacheAlwaysLoads(t *testing.T) {
	dir := tempDir(t, "disabled")
	cfg := testConfig(dir)
	cfg.Enabled = false
	cm := NewManager(cfg)
	loads := 0
	for i := 0; i < 2; i++ {
		if _, err := GetOrLoad(cm, DomainSettings, func() (int, error) {
			loads++
			return 42, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if loads != 2 {
		t.Fatalf("禁用缓存时 loader 应执行 2 次，实际 %d", loads)
	}
}

func TestT129SettingsDomainNotPersisted(t *testing.T) {
	dir := tempDir(t, "settings_no_persist")
	cm := NewManager(testConfig(dir))
	if _, err := GetOrLoad(cm, DomainSettings, func() (int, error) { return 1, nil }); err != nil {
		t.Fatal(err)
	}
	written, err := cm.Flush()
	if err != nil || written != 0 {
		t.Fatalf("Flush = (%d,%v), want (0,nil)", written, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json")); !os.IsNotExist(err) {
		t.Fatal("settings.json 不应被写出")
	}
}
