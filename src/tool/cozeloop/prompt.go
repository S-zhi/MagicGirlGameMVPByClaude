package cozeloop

import (
	"context"
	"strings"

	"github.com/coze-dev/cozeloop-go"
	"github.com/coze-dev/cozeloop-go/entity"

	"magic-girl-game/src/core/agent"
)

// promptProvider 用 CozeLoop Prompt Hub 解析 system prompt（实现 agent.PromptProvider）。
//
// 预留说明：代码已就绪，但需先在扣子罗盘「Prompt 管理」为各角色创建对应
// PromptKey 的模板（可在模板里用变量占位，如 {{adversarial_level}}），并已
// 调用过 Setup / NewClient（设置默认 client）。未配置时调用会报错，
// roster 层会自动回落到本地兜底 prompt。
type promptProvider struct {
	version string // 可选：指定 prompt 版本（空 = 最新）
}

// NewPromptProvider 返回 CozeLoop 版 PromptProvider，注入 roster.BuildConfig.Prompts
// 即可让角色 system prompt 改由云端 Prompt Hub 提供。
func NewPromptProvider() agent.PromptProvider { return promptProvider{} }

// NewPromptProviderWithVersion 指定 prompt 版本（灰度 / 回滚用）。
func NewPromptProviderWithVersion(version string) agent.PromptProvider {
	return promptProvider{version: version}
}

// Prompt 按 key 拉取模板 → 用 vars 渲染 → 取渲染后的 system 消息内容返回。
func (p promptProvider) Prompt(ctx context.Context, key string, vars map[string]any) (string, error) {
	prompt, err := cozeloop.GetPrompt(ctx, cozeloop.GetPromptParam{
		PromptKey: key,
		Version:   p.version,
	})
	if err != nil {
		return "", err
	}
	msgs, err := cozeloop.PromptFormat(ctx, prompt, vars)
	if err != nil {
		return "", err
	}
	// 取渲染后的 system 消息内容（多条则按顺序拼接）
	var b strings.Builder
	for _, m := range msgs {
		if m == nil || m.Content == nil || m.Role != entity.RoleSystem {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(*m.Content)
	}
	return b.String(), nil
}
