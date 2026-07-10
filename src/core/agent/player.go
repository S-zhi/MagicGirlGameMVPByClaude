package agent

import "context"

// Player 对话参与者的抽象：真人玩家（Person）与 AI（MagicGirl）都是 Player。
// 上层编排只需面向本接口即可让「任意角色 → 任意角色」发消息。
//
// 两个消息原语（均在本接口）：
//   - SendMessage：把 content 发送给目标。默认投递进对方待处理缓存——只是
//     「送到」，对 Agent 而言并未真正处理，目标需在 DealMessage 时才会处理并
//     回复；带 WithHistory 选项时改为直接写入对方历史（不进缓存、默认不产生
//     回复，用于告知/铺垫上下文）。
//   - DealMessage：结算「我」的待处理缓存并回复。player 为缓存消息的发送方
//     （回复以历史形式回送给它；无需回送传 nil）。返回本轮回复与错误，
//     opts（如 WithInstruction）为本轮临时指令等扩展口。
//
// 所有消息方法都带 ctx：投递/收信需在调用方的 trace 上下文内进行，ctx 从发送
// 侧一路透传到收信侧，避免链路断裂（观测不完整）。
//
// 收信侧为未导出方法：Player 是「密封接口」，只能由本包内类型（Person /
// MagicGirl）实现；外部无法凭空构造 Player，收信细节也不对外暴露。
type Player interface {
	ID() string
	Name() string
	Brief() Brief

	SendMessage(ctx context.Context, to Player, content string, opts ...SendOption)
	DealMessage(ctx context.Context, player Player, opts ...DealOption) (Message, error)
	receiveMessage(ctx context.Context, from Brief, content string) // 收 → 待处理缓存（SendMessage 默认投递）
	receiveHistory(ctx context.Context, from Brief, content string) // 收 → 历史（SendMessage + WithHistory 投递）
}

// dispatchSend 按 SendOption 把消息分发到目标的对应收信侧（Person / MagicGirl
// 共用的发送实现）。
func dispatchSend(ctx context.Context, from Brief, to Player, content string, opts []SendOption) {
	var o sendOptions
	for _, opt := range opts {
		opt(&o)
	}
	if o.history {
		to.receiveHistory(ctx, from, content)
		return
	}
	to.receiveMessage(ctx, from, content)
}
