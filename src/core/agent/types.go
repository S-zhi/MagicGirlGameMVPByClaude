// Package agent 提供 Agent Factory：批量生产「带完整生命周期管理的单 Agent
// 对话实例（MagicGirl）」。
//
// 分层约定：本层只负责单个 Agent 的对话循环（入队 → 组装上下文 → 模型调用 →
// 事件消费 → 历史落地 → 链路记录）；多个 Agent 之间的消息编排由上层游戏
// 编排层持有多个 MagicGirl 实例来完成。
package agent

import (
	"github.com/cloudwego/eino/components/model"
)

// Provider 模型厂商协议类型（R-17 抽象层预留：MVP 只实现 OpenAI 兼容协议）。
type Provider string

const (
	// ProviderOpenAICompatible OpenAI 兼容协议（DeepSeek / 通义 / 豆包 等）。
	ProviderOpenAICompatible Provider = "openai"
	// ProviderAnthropic Anthropic 协议（预留，MVP 未实现）。
	ProviderAnthropic Provider = "anthropic"
)

// AgentConfig 创建单个 Agent 对话实例的配置。后续按需在此透传更多字段。
type AgentConfig struct {
	ID   string // 唯一标识
	Name string // 展示名（对话里的署名）

	// Brief 简要信息：本 Agent 的消息送达其他参与者时附带的自我介绍。
	Brief string

	// SystemPrompt 人格 / 角色设定，作为 ChatModelAgent 的 Instruction 注入。
	SystemPrompt string

	// —— R-17 预留：每角色可指定模型 ——
	Provider Provider // 空值默认 ProviderOpenAICompatible
	Model    string   // 空值默认 factory 级默认模型（deepseek-chat）

	Temperature *float32 // 空值用厂商默认 主要用于设置模型的稳定性,对于角色扮演类,推荐越高：越发散、有创意，适合角色扮演、文案、脑暴。
	MaxTokens   *int     // 空值用厂商默认

	// ChatModel 直接注入模型实例（可选）。非空时优先于 Provider/Model 字段，
	// 供测试注入 fake 模型或上层自行构造模型时使用。
	ChatModel model.BaseChatModel

	// OnReply 每轮回复产出后的观测回调（可选）。DealMessage 的同步返回不依赖它。
	OnReply func(Message)

	// Extra 透传预留口：上层编排（对抗强度 R-22 等）后续放这里，本层不解读。
	Extra map[string]any
}

// Brief 消息来源方的简要信息，消息送达时一并注入接收方上下文。
type Brief struct {
	ID   string
	Name string
	Info string // 对应 AgentConfig.Brief
}

// Message 一次发言的产物。
type Message struct {
	SpeakerID   string
	SpeakerName string
	Content     string
}

// Input 推入底层 adk 循环、要求 Agent 发言一轮的输入项（DealMessage 内部构造）。
type Input struct {
	// From 来源参与者（其他 Agent 的 Brief、真人玩家、或系统）。
	From Brief
	// Content 来源方说的话；可为空（配合 Instruction 做纯指令驱动的发言）。
	Content string
	// Instruction 本轮临时指令（如「现在请回应对方」），只作用于本轮，
	// 不写入长期历史。
	Instruction string

	reply chan turnResult // DealMessage 同步等待用
}

// SendOption SendMessage 的可选参数，用于区分投递方式（默认进待处理缓存）。
type SendOption func(*sendOptions)

type sendOptions struct {
	history bool
}

// WithHistory 让本次 SendMessage 直接写入目标的历史（不进待处理缓存、
// 默认不触发对方回复），用于告知 / 铺垫上下文。DealMessage 的回复回送即走它。
func WithHistory() SendOption {
	return func(o *sendOptions) { o.history = true }
}

// DealOption DealMessage 的可选参数（后续人物角色等扩展也从这里进）。
type DealOption func(*dealOptions)

type dealOptions struct {
	instruction string
}

// WithInstruction 为本轮追加临时指令（不写入长期历史）。
func WithInstruction(s string) DealOption {
	return func(o *dealOptions) { o.instruction = s }
}

type turnResult struct {
	msg Message
	err error
}
