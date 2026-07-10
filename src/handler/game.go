// Package handler API 网关层：实现 Kitex GameService 的 RPC Handler。
// 只做协议转换与基础校验，业务流程编排在 service 层。
package handler

import (
	"context"
	v1 "magic-girl-game/src/kitex_gen/game/v1"
)

// GameServiceImpl implements the last service interface defined in the IDL.
type GameServiceImpl struct{}

// GetMatchState implements the GameServiceImpl interface.
func (s *GameServiceImpl) GetMatchState(ctx context.Context, req *v1.GetMatchStateReq) (resp *v1.GetMatchStateResp, err error) {
	// TODO: Your code here...
	return
}

// SendDialogue implements the GameServiceImpl interface.
func (s *GameServiceImpl) SendDialogue(ctx context.Context, req *v1.SendDialogueReq) (resp *v1.SendDialogueResp, err error) {
	// TODO: Your code here...
	return
}

// GetDialogueHistory implements the GameServiceImpl interface.
func (s *GameServiceImpl) GetDialogueHistory(ctx context.Context, req *v1.GetDialogueHistoryReq) (resp *v1.GetDialogueHistoryResp, err error) {
	// TODO: Your code here...
	return
}

// ObserveOthers implements the GameServiceImpl interface.
func (s *GameServiceImpl) ObserveOthers(ctx context.Context, req *v1.ObserveOthersReq) (resp *v1.ObserveOthersResp, err error) {
	// TODO: Your code here...
	return
}

// SubmitChoice implements the GameServiceImpl interface.
func (s *GameServiceImpl) SubmitChoice(ctx context.Context, req *v1.SubmitChoiceReq) (resp *v1.SubmitChoiceResp, err error) {
	// TODO: Your code here...
	return
}

// UseReversal implements the GameServiceImpl interface.
func (s *GameServiceImpl) UseReversal(ctx context.Context, req *v1.UseReversalReq) (resp *v1.UseReversalResp, err error) {
	// TODO: Your code here...
	return
}

// SettleRound implements the GameServiceImpl interface.
func (s *GameServiceImpl) SettleRound(ctx context.Context, req *v1.SettleRoundReq) (resp *v1.SettleRoundResp, err error) {
	// TODO: Your code here...
	return
}

// FeedbackDialogue implements the GameServiceImpl interface.
func (s *GameServiceImpl) FeedbackDialogue(ctx context.Context, req *v1.FeedbackReq) (resp *v1.FeedbackResp, err error) {
	// TODO: Your code here...
	return
}

// Advance implements the GameServiceImpl interface.
func (s *GameServiceImpl) Advance(ctx context.Context, req *v1.AdvanceReq) (resp *v1.AdvanceResp, err error) {
	// TODO: Your code here...
	return
}

// GetFinalResult_ implements the GameServiceImpl interface.
func (s *GameServiceImpl) GetFinalResult_(ctx context.Context, req *v1.GetFinalResultReq) (resp *v1.GetFinalResultResp, err error) {
	// TODO: Your code here...
	return
}

// ExecutePunishment implements the GameServiceImpl interface.
func (s *GameServiceImpl) ExecutePunishment(ctx context.Context, req *v1.ExecutePunishmentReq) (resp *v1.ExecutePunishmentResp, err error) {
	// TODO: Your code here...
	return
}
