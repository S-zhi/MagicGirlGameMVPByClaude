package agent

import (
	"context"
	"errors"
	"testing"
)

// recProvider 记录调用并返回预设结果 / 错误（模拟云端 PromptProvider）。
type recProvider struct {
	ret  string
	err  error
	keys []string
	vars []map[string]any
}

func (p *recProvider) Prompt(_ context.Context, key string, vars map[string]any) (string, error) {
	p.keys = append(p.keys, key)
	p.vars = append(p.vars, vars)
	return p.ret, p.err
}

func TestStaticPrompts(t *testing.T) {
	sp := StaticPrompts(map[string]string{"k1": "hello"})
	if got, err := sp.Prompt(context.Background(), "k1", nil); err != nil || got != "hello" {
		t.Fatalf("k1: got %q err %v", got, err)
	}
	if _, err := sp.Prompt(context.Background(), "missing", nil); err == nil {
		t.Fatal("未知 key 应报错")
	}
	// 空值视为缺失
	if _, err := StaticPrompts(map[string]string{"empty": ""}).Prompt(context.Background(), "empty", nil); err == nil {
		t.Fatal("空 prompt 应报错")
	}
}

func TestChainProviders(t *testing.T) {
	ctx := context.Background()
	local := StaticPrompts(map[string]string{"k": "LOCAL"})

	// 云端成功 → 用云端，且本地不被调用
	cloudOK := &recProvider{ret: "CLOUD"}
	if got, err := ChainProviders(cloudOK, local).Prompt(ctx, "k", nil); err != nil || got != "CLOUD" {
		t.Fatalf("云端成功应优先: got %q err %v", got, err)
	}

	// 云端报错 → 回落本地
	cloudErr := &recProvider{err: errors.New("down")}
	if got, err := ChainProviders(cloudErr, local).Prompt(ctx, "k", nil); err != nil || got != "LOCAL" {
		t.Fatalf("云端失败应回落本地: got %q err %v", got, err)
	}

	// 云端返回空 → 回落本地
	cloudEmpty := &recProvider{ret: ""}
	if got, err := ChainProviders(cloudEmpty, local).Prompt(ctx, "k", nil); err != nil || got != "LOCAL" {
		t.Fatalf("云端空结果应回落本地: got %q err %v", got, err)
	}

	// nil provider 被跳过
	if got, err := ChainProviders(nil, local).Prompt(ctx, "k", nil); err != nil || got != "LOCAL" {
		t.Fatalf("nil provider 应跳过: got %q err %v", got, err)
	}

	// 全部失败 → 报错
	if _, err := ChainProviders(cloudErr, StaticPrompts(nil)).Prompt(ctx, "k", nil); err == nil {
		t.Fatal("全部 provider 失败应报错")
	}
}
