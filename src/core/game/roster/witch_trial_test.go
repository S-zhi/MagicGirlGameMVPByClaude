package roster_test

import (
	"context"
	"errors"
	"testing"

	"magic-girl-game/src/core/agent"
	"magic-girl-game/src/core/game/roster"
	"magic-girl-game/src/tool/chatmodel"
)

// recProvider 记录调用并返回预设结果 / 错误（模拟云端 CozeLoop provider）。
type recProvider struct {
	ret  string
	err  error
	vars []map[string]any
}

func (p *recProvider) Prompt(_ context.Context, _ string, vars map[string]any) (string, error) {
	p.vars = append(p.vars, vars)
	return p.ret, p.err
}

// fakeKey 让 Factory 能离线构造模型（不触网、不调用）。
func fakeKey(t *testing.T) {
	t.Helper()
	t.Setenv(chatmodel.EnvAPIKey, "test-key")
}

func loops2map(loops []*agent.MagicGirl) map[string]*agent.MagicGirl {
	m := make(map[string]*agent.MagicGirl, len(loops))
	for _, l := range loops {
		m[l.ID()] = l
	}
	return m
}

// TestLocalWitchTrialPrompts 本地 provider 按 key 返回各角色 Fallback。
func TestLocalWitchTrialPrompts(t *testing.T) {
	lp := roster.LocalWitchTrialPrompts()
	for _, d := range roster.WitchTrial {
		got, err := lp.Prompt(context.Background(), d.PromptKey, nil)
		if err != nil || got != d.Fallback {
			t.Fatalf("key %q: got %q err %v，期望本地 Fallback", d.PromptKey, got, err)
		}
	}
	if _, err := lp.Prompt(context.Background(), "no-such-key", nil); err == nil {
		t.Fatal("未知 key 应报错")
	}
}

// TestBuildWitchTrial_Local 未配云端：全部走本地 provider，5 个角色齐全，
// SystemPrompt = 本地 Fallback，Extra 带 archetype / adversarial_level。
func TestBuildWitchTrial_Local(t *testing.T) {
	fakeKey(t)
	f := agent.NewFactory(agent.FactoryConfig{})
	loops, err := roster.BuildWitchTrial(context.Background(), f, roster.BuildConfig{AdversarialLevel: "standard"})
	if err != nil {
		t.Fatalf("BuildWitchTrial: %v", err)
	}
	if len(loops) != len(roster.WitchTrial) {
		t.Fatalf("角色数 = %d, 期望 %d", len(loops), len(roster.WitchTrial))
	}
	byID := loops2map(loops)
	for _, d := range roster.WitchTrial {
		l := byID[d.ID]
		if l == nil {
			t.Fatalf("缺少角色 %q", d.ID)
		}
		cfg := l.Config()
		if cfg.SystemPrompt != d.Fallback {
			t.Fatalf("角色 %q SystemPrompt 应为本地 Fallback", d.ID)
		}
		if cfg.Name != d.Name || cfg.Brief != d.Blurb {
			t.Fatalf("角色 %q Name/Brief 异常: %+v", d.ID, cfg)
		}
		if cfg.Extra["archetype"] != d.Archetype || cfg.Extra["adversarial_level"] != "standard" {
			t.Fatalf("角色 %q Extra 异常: %+v", d.ID, cfg.Extra)
		}
	}
}

// TestBuildWitchTrial_CloudPreferred 配了云端：SystemPrompt 用云端返回值，
// 且对抗强度作为变量透传给云端 provider。
func TestBuildWitchTrial_CloudPreferred(t *testing.T) {
	fakeKey(t)
	f := agent.NewFactory(agent.FactoryConfig{})
	cloud := &recProvider{ret: "CLOUD-PROMPT"}

	loops, err := roster.BuildWitchTrial(context.Background(), f, roster.BuildConfig{
		Prompts: cloud, AdversarialLevel: "hard", Only: []string{"lily"},
	})
	if err != nil {
		t.Fatalf("BuildWitchTrial: %v", err)
	}
	if len(loops) != 1 || loops[0].Config().SystemPrompt != "CLOUD-PROMPT" {
		t.Fatalf("应使用云端 prompt: %+v", loops[0].Config())
	}
	if len(cloud.vars) == 0 || cloud.vars[0]["adversarial_level"] != "hard" {
		t.Fatalf("对抗强度未透传给云端 provider: %+v", cloud.vars)
	}
}

// TestBuildWitchTrial_CloudFailFallback 云端报错：回落本地兜底，绝不建不出角色。
func TestBuildWitchTrial_CloudFailFallback(t *testing.T) {
	fakeKey(t)
	f := agent.NewFactory(agent.FactoryConfig{})
	cloud := &recProvider{err: errors.New("cloud down")}

	loops, err := roster.BuildWitchTrial(context.Background(), f, roster.BuildConfig{
		Prompts: cloud, Only: []string{"lily"},
	})
	if err != nil {
		t.Fatalf("云端失败不应导致建角色失败: %v", err)
	}
	lily, _ := roster.FindWitchTrial("lily")
	if loops[0].Config().SystemPrompt != lily.Fallback {
		t.Fatalf("云端失败应回落本地兜底，实际: %q", loops[0].Config().SystemPrompt)
	}
}

// TestBuildWitchTrial_Only 只造子集。
func TestBuildWitchTrial_Only(t *testing.T) {
	fakeKey(t)
	f := agent.NewFactory(agent.FactoryConfig{})
	loops, err := roster.BuildWitchTrial(context.Background(), f, roster.BuildConfig{Only: []string{"lily", "vera"}})
	if err != nil {
		t.Fatalf("BuildWitchTrial: %v", err)
	}
	if len(loops) != 2 {
		t.Fatalf("Only 过滤后应为 2, 得 %d", len(loops))
	}
	if _, err := roster.BuildWitchTrial(context.Background(), f, roster.BuildConfig{Only: []string{"nobody"}}); err == nil {
		t.Fatal("Only 全不匹配应报错")
	}
}
