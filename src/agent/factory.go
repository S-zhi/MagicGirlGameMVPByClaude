package agent

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"

	"magic-girl-game/src/agent/component"
	"magic-girl-game/src/agent/component/history"
	"magic-girl-game/src/agent/component/trace"
)

// TODO /Users/wenzhengfeng/code/agent/MagicGrilGame/src/agent/factory.go  整个函数的工厂方法太邪门，Agent工厂类，怎么只写一个 Factory 太泛化了，
// 整体修改命名
// Factory Agent 工厂：按配置批量生产单 Agent 对话实例（TurnLoop）。
type Factory struct {
	defaults FactoryConfig
}

// FactoryConfig 工厂级默认值，AgentConfig 未指定时回落到这里。
type FactoryConfig struct {
	Provider Provider // 空值默认 ProviderOpenAICompatible
	BaseURL  string   // 空值默认 DeepSeek 接入点
	APIKey   string   // 空值从环境变量 DEEPSEEK_API_KEY 读取
	Model    string   // 空值默认 deepseek-chat

	// Tracer 观测器：每个 TurnLoop 实例的所有轮次会串联成一棵 trace。
	// 空值用 noop（不观测）。接入 CozeLoop 时传 cozeloop.NewTracer()。
	Tracer Tracer
}

// NewFactory 创建工厂。
func NewFactory(defaults FactoryConfig) *Factory {
	return &Factory{defaults: defaults}
}

// NewTurnLoop 生产一个 Agent 对话实例。返回后需调用 Start 启动循环。
func (f *Factory) NewTurnLoop(ctx context.Context, cfg AgentConfig) (*TurnLoop, error) {
	if cfg.ID == "" {
		return nil, fmt.Errorf("factory: AgentConfig.ID 不能为空")
	}
	if cfg.Name == "" {
		cfg.Name = cfg.ID
	}

	cm, err := f.chatModel(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("factory: 创建 agent %q 的模型失败: %w", cfg.ID, err)
	}
	chatAgent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:        cfg.Name,
		Description: cfg.Brief,
		Instruction: cfg.SystemPrompt,
		Model:       cm,
	})
	if err != nil {
		return nil, fmt.Errorf("factory: 创建 agent %q 失败: %w", cfg.ID, err)
	}

	tracer := f.defaults.Tracer
	if tracer == nil {
		tracer = noopTracer{}
	}
	l := &TurnLoop{
		cfg:    cfg,
		hist:   history.NewMemory(),
		trail:  trace.NewLog(),
		tracer: tracer,
	}
	l.buildLoop(chatAgent)
	return l, nil
}

// NewTurnLoops 批量生产 Agent 对话实例（ID 不可重复）。
func (f *Factory) NewTurnLoops(ctx context.Context, cfgs []AgentConfig) ([]*TurnLoop, error) {
	if len(cfgs) == 0 {
		return nil, fmt.Errorf("factory: 至少需要一个 AgentConfig")
	}
	seen := make(map[string]struct{}, len(cfgs))
	out := make([]*TurnLoop, 0, len(cfgs))
	for _, cfg := range cfgs {
		if _, dup := seen[cfg.ID]; dup {
			return nil, fmt.Errorf("factory: AgentConfig.ID %q 重复", cfg.ID)
		}
		seen[cfg.ID] = struct{}{}
		l, err := f.NewTurnLoop(ctx, cfg)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

func (f *Factory) chatModel(ctx context.Context, cfg AgentConfig) (model.BaseChatModel, error) {
	if cfg.ChatModel != nil { // 直接注入的模型实例优先（测试 / 高级场景）
		return cfg.ChatModel, nil
	}
	provider := cfg.Provider
	if provider == "" {
		provider = f.defaults.Provider
	}
	modelName := cfg.Model
	if modelName == "" {
		modelName = f.defaults.Model
	}
	return component.New(ctx, component.Config{
		Provider:    string(provider),
		BaseURL:     f.defaults.BaseURL,
		APIKey:      f.defaults.APIKey,
		Model:       modelName,
		Temperature: cfg.Temperature,
		MaxTokens:   cfg.MaxTokens,
	})
}
