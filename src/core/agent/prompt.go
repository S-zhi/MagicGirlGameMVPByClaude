package agent

import (
	"context"
	"fmt"
)

// PromptProvider 解析 Agent 的 system prompt。整条链路统一走本接口（云端逻辑）：
// 「走本地」也是一个 PromptProvider 实现（见 StaticPrompts），而非特判分支。
//
// 设计意图（对应 R-17 / R-22）：
//   - 把「人格 prompt」从代码里挪到云端 Prompt 管理，可版本化 / 灰度 / 回滚；
//   - 对抗强度等可调项通过 vars 透传（如 vars["adversarial_level"]），
//     实现「把对抗性写成可调 prompt 变量」。
//
// CozeLoop 版实现见 tool/cozeloop；本包只定义接口与两个通用组合器。
type PromptProvider interface {
	// Prompt 按 key 拉取模板并用 vars 渲染，返回最终 system prompt。
	Prompt(ctx context.Context, key string, vars map[string]any) (string, error)
}

// StaticPrompts 返回一个按 key 取预置 prompt 的本地 PromptProvider（不触网）。
// 让「走本地兜底」也经由 PromptProvider 接口，与走云端逻辑统一。
func StaticPrompts(m map[string]string) PromptProvider {
	cp := make(staticPrompts, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

type staticPrompts map[string]string

func (s staticPrompts) Prompt(_ context.Context, key string, _ map[string]any) (string, error) {
	if v, ok := s[key]; ok && v != "" {
		return v, nil
	}
	return "", fmt.Errorf("prompt: 无本地 prompt, key=%q", key)
}

// ChainProviders 依次尝试各 PromptProvider，返回首个「无错且非空」的结果；
// 全部失败返回最后一个错误。用于「云端（CozeLoop）优先、本地兜底」，
// 从而绝不因云端抖动而拿不到 prompt。nil provider 会被跳过。
func ChainProviders(providers ...PromptProvider) PromptProvider {
	return chainPrompts(providers)
}

type chainPrompts []PromptProvider

func (c chainPrompts) Prompt(ctx context.Context, key string, vars map[string]any) (string, error) {
	var lastErr error
	for _, p := range c {
		if p == nil {
			continue
		}
		s, err := p.Prompt(ctx, key, vars)
		if err == nil && s != "" {
			return s, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("prompt: 无可用 provider（key=%q）", key)
	}
	return "", lastErr
}
