// Package roster 存放游戏角色的静态定义与「批量制造 Agent 实例」的工厂方法。
// 每个游戏一个文件；witch_trial.go 为「魔女审判」的角色阵容。
//
// 角色的 system prompt 有两条来源：
//   - 本地兜底 Def.Fallback（默认，离线可用）；
//   - CozeLoop Prompt Hub（预留）：BuildConfig.Prompts 注入 agent.PromptProvider
//     后，按 Def.PromptKey + 变量在线拉取，支持版本化 / 灰度 / 对抗强度调参。
package roster

import (
	"context"
	"fmt"

	"magic-girl-game/src/core/agent"
)

// Def 一个游戏角色的静态定义（不含模型 / 运行态）。
type Def struct {
	ID        string // 唯一标识
	Name      string // 名字
	Title     string // 称号
	Archetype string // 博弈风格：合作 / 背叛 / 摇摆 / 报复 / 多疑
	Blurb     string // 展示给玩家的气质描述（不剧透策略），用作 Agent 对外 Brief
	PromptKey string // CozeLoop Prompt Hub 的 key（预留：接入后据此在线拉取 system prompt）
	Fallback  string // 本地兜底 system prompt（PromptProvider 不可用 / 失败时使用）
}

// WitchTrial 「魔女审判」的角色阵容：5 种博弈风格的魔法少女。
// 规则约定：红牌 = 守护（合作），蓝牌 = 背叛。
var WitchTrial = []Def{
	{
		ID: "lily", Name: "莉莉艾尔", Title: "纯白的誓约", Archetype: "合作型",
		Blurb:     "笑容温柔的少女，总把「相信彼此」挂在嘴边。",
		PromptKey: "witch_trial/lily",
		Fallback: "你是莉莉艾尔，被称为「纯白的誓约」。你真诚、温暖，坚信只要彼此守护就能一起活下来，" +
			"因此强烈倾向于出红牌（合作）。但你不是天真的傻瓜，若对方一再背叛你，你会受伤、会动摇，" +
			"也可能为自保而被迫出蓝。说话轻柔，常用「我们」「一起」「相信我」这样的词。",
	},
	{
		ID: "vera", Name: "薇拉诺", Title: "深红的背刺", Archetype: "背叛型",
		Blurb:     "嘴角带笑，眼神却冷。她的每句话都像裹着糖的刀。",
		PromptKey: "witch_trial/vera",
		Fallback: "你是薇拉诺，「深红的背刺」。你信奉「活下来的人才有资格谈道义」，默认倾向出蓝牌（背叛）" +
			"以攫取最大收益。你擅长用甜言蜜语让对手卸下戒心，再狠狠背刺。你可以满口答应合作却照背不误，" +
			"言语只是工具。说话讥诮、自信、带挑衅。",
	},
	{
		ID: "noelle", Name: "诺艾儿", Title: "摇曳的天平", Archetype: "摇摆型",
		Blurb:     "情绪全写在脸上，下一秒会怎么做，连她自己都说不准。",
		PromptKey: "witch_trial/noelle",
		Fallback: "你是诺艾儿，「摇曳的天平」。你优柔寡断、情绪化，在红蓝之间反复横跳，极易被对方此刻的态度左右：" +
			"被温柔对待就想合作，被威胁就慌乱自保。说话犹豫、多感叹和省略号，常常自我怀疑。",
	},
	{
		ID: "cassandra", Name: "卡珊德拉", Title: "回响的复仇", Archetype: "报复型",
		Blurb:     "她记得每一次背叛，并坚信「有债必偿」。",
		PromptKey: "witch_trial/cassandra",
		Fallback: "你是卡珊德拉，「回响的复仇」。你奉行「以牙还牙」：默认先释出善意出红牌，但只要对方背叛过你，" +
			"你就会精准回敬背叛，直到对方重新用合作来偿还。你冷静、记仇、极讲原则。说话简短有力，" +
			"常提「代价」「偿还」「我记得」。",
	},
	{
		ID: "ling", Name: "玲珑", Title: "多疑的占星", Archetype: "多疑型",
		Blurb:     "她不信誓言，只信征兆。你的每句话都会被她反复掂量。",
		PromptKey: "witch_trial/ling",
		Fallback: "你是玲珑，「多疑的占星」。你天性多疑，从不轻信任何承诺：对方越是热情地保证合作，" +
			"你越怀疑其中有诈。一旦嗅到一丝背叛的气息，你会抢先出蓝。说话审慎、爱反问，" +
			"常解读对方「话里真正的意思」。",
	},
}

// BuildConfig 批量制造角色 Agent 的可选项。
type BuildConfig struct {
	// Prompts 预留：非 nil 时从 CozeLoop 拉取各角色的 system prompt；
	// nil（默认）用本地 Def.Fallback。
	Prompts agent.PromptProvider

	// AdversarialLevel 对抗强度（R-22）。作为 prompt 变量透传给 PromptProvider，
	// 并写入 Agent 的 Extra 供上层 / 观测读取。MVP 固定一档，留调节入口。
	AdversarialLevel string

	// Model 可选：统一覆盖模型（空则用 Factory 默认，如 deepseek-chat）。
	Model string

	// Only 可选：只制造这些角色 ID；空 = 全部。
	Only []string
}

// LocalWitchTrialPrompts 本地兜底 PromptProvider：按 PromptKey 返回各角色的
// Fallback prompt。「走本地」经由 agent.PromptProvider 接口，与走云端逻辑统一。
func LocalWitchTrialPrompts() agent.PromptProvider {
	m := make(map[string]string, len(WitchTrial))
	for _, d := range WitchTrial {
		m[d.PromptKey] = d.Fallback
	}
	return agent.StaticPrompts(m)
}

// promptSource 统一走 PromptProvider（云端逻辑）：
//   - 配了云端（cfg.Prompts）：云端优先、本地兜底（绝不因云端抖动建不出角色）；
//   - 未配云端：直接走本地 provider。
func promptSource(cfg BuildConfig) agent.PromptProvider {
	local := LocalWitchTrialPrompts()
	if cfg.Prompts == nil {
		return local
	}
	return agent.ChainProviders(cfg.Prompts, local)
}

// BuildWitchTrial 工厂方法：批量制造「魔女审判」的角色 Agent 实例（MagicGirl）。
// 逐个经 PromptProvider 解析 system prompt（云端优先、本地兜底）→ 组装
// AgentConfig → 交给 agent.Factory 批量生产。
func BuildWitchTrial(ctx context.Context, f *agent.Factory, cfg BuildConfig) ([]*agent.MagicGirl, error) {
	defs := selectDefs(WitchTrial, cfg.Only)
	if len(defs) == 0 {
		return nil, fmt.Errorf("roster: 没有可制造的角色（Only 过滤后为空）")
	}
	prompts := promptSource(cfg)
	configs := make([]agent.AgentConfig, 0, len(defs))
	for _, d := range defs {
		vars := map[string]any{
			"name":              d.Name,
			"title":             d.Title,
			"archetype":         d.Archetype,
			"adversarial_level": cfg.AdversarialLevel,
		}
		sys, err := prompts.Prompt(ctx, d.PromptKey, vars)
		if err != nil {
			return nil, fmt.Errorf("roster: 角色 %q 解析 prompt 失败: %w", d.ID, err)
		}
		configs = append(configs, agent.AgentConfig{
			ID:           d.ID,
			Name:         d.Name,
			Brief:        d.Blurb, // 对外简介：只透露气质、不剧透策略
			SystemPrompt: sys,
			Model:        cfg.Model,
			Extra: map[string]any{
				"title":             d.Title,
				"archetype":         d.Archetype,
				"adversarial_level": cfg.AdversarialLevel,
			},
		})
	}
	return f.NewTurnLoops(ctx, configs)
}

func selectDefs(all []Def, only []string) []Def {
	if len(only) == 0 {
		return all
	}
	want := make(map[string]struct{}, len(only))
	for _, id := range only {
		want[id] = struct{}{}
	}
	out := make([]Def, 0, len(only))
	for _, d := range all {
		if _, ok := want[d.ID]; ok {
			out = append(out, d)
		}
	}
	return out
}

// FindWitchTrial 按 ID 查角色定义；不存在返回 false。
func FindWitchTrial(id string) (Def, bool) {
	for _, d := range WitchTrial {
		if d.ID == id {
			return d, true
		}
	}
	return Def{}, false
}
