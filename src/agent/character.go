package agent

import "context"

// Character 对话参与者的抽象：真人玩家（Person）与 AI（TurnLoop）都是 Character。
// 上层编排只需面向本接口即可让「任意角色 → 任意角色」发消息。
//
// 两个「发」原语（均在本接口）：
//   - SendMessage：把 content 投递进目标的待处理缓存。注意这只是「送到」，
//     对 Agent 而言并未真正处理——目标需在 DealMessage 时才会处理并回复。
//   - SendMessageHistory：把 content 直接写入目标的历史，默认不产生回复
//     （用于告知/铺垫上下文，不触发一轮对话）。
//
// 所有消息方法都带 ctx：投递/收信需在调用方的 trace 上下文内进行，ctx 从发送
// 侧一路透传到收信侧，避免链路断裂（观测不完整）。
//
// 收信侧为未导出方法：Character 是「密封接口」，只能由本包内类型（Person /
// TurnLoop）实现；外部无法凭空构造 Character，收信细节也不对外暴露。
type Character interface {
	ID() string
	Brief() Brief

	SendMessage(ctx context.Context, to Character, content string)
	SendMessageHistory(ctx context.Context, to Character, content string)

	receiveMessage(ctx context.Context, from Brief, content string) // 收 → 待处理缓存（SendMessage 投递）
	receiveHistory(ctx context.Context, from Brief, content string) // 收 → 历史（SendMessageHistory 投递）
}
