// config_test.go 覆盖 TEST_SEMANTICS T165–T166（共享客户端单例与默认配置）。
package httpclient

import "testing"

func TestT165SharedClientSingleton(t *testing.T) {
	if Shared() != Shared() {
		t.Fatal("shared client 应为进程级单例")
	}
}

func TestT166ClientConfigDefault(t *testing.T) {
	cfg := DefaultClientConfig()
	if cfg.TimeoutSecs != 30 || cfg.ConnectTimeoutSecs != 10 || cfg.UseProxy || !cfg.FollowRedirects {
		t.Fatalf("默认配置异常: %+v", cfg)
	}
	c, err := Build(cfg, "")
	if err != nil || c == nil {
		t.Fatalf("构建默认客户端失败: %v", err)
	}
}
