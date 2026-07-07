package cozeloop

import (
	"context"
	"testing"
)

// TestSetup_DisabledWhenUnconfigured 未配置 token/workspace 时应静默跳过：
// 不启用、不报错、返回可安全调用的 no-op shutdown（保障开发 / mock 体验）。
// 本用例不触发任何网络调用。
func TestSetup_DisabledWhenUnconfigured(t *testing.T) {
	t.Setenv(EnvAPIToken, "")
	t.Setenv(EnvWorkspaceID, "")

	shutdown, enabled, err := Setup(context.Background(), Config{})
	if err != nil {
		t.Fatalf("未配置时不应报错: %v", err)
	}
	if enabled {
		t.Fatal("未配置时不应启用上报")
	}
	if shutdown == nil {
		t.Fatal("shutdown 不应为 nil")
	}
	shutdown() // no-op，可安全调用
}

// TestSetup_DisabledWhenPartial 只配置了一半（缺 workspace）也应跳过，
// 避免半配置导致 client 初始化失败阻塞启动。
func TestSetup_DisabledWhenPartial(t *testing.T) {
	t.Setenv(EnvAPIToken, "some-token")
	t.Setenv(EnvWorkspaceID, "")

	_, enabled, err := Setup(context.Background(), Config{})
	if err != nil {
		t.Fatalf("半配置时不应报错: %v", err)
	}
	if enabled {
		t.Fatal("缺少 workspace 时不应启用上报")
	}
}
