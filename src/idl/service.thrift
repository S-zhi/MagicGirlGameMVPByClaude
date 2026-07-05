namespace go game.v1

include "core_game_rb_cards.thrift"

service GameService {
    core_game_rb_cards.GetMatchStateResp      GetMatchState(1: core_game_rb_cards.GetMatchStateReq req)           throws (1: core_game_rb_cards.GameException e),   // I-1
    core_game_rb_cards.SendDialogueResp       SendDialogue(1: core_game_rb_cards.SendDialogueReq req)             throws (1: core_game_rb_cards.GameException e),   // I-2
    core_game_rb_cards.GetDialogueHistoryResp GetDialogueHistory(1: core_game_rb_cards.GetDialogueHistoryReq req) throws (1: core_game_rb_cards.GameException e),   // I-3
    core_game_rb_cards.ObserveOthersResp      ObserveOthers(1: core_game_rb_cards.ObserveOthersReq req)           throws (1: core_game_rb_cards.GameException e),   // I-4
    core_game_rb_cards.SubmitChoiceResp       SubmitChoice(1: core_game_rb_cards.SubmitChoiceReq req)             throws (1: core_game_rb_cards.GameException e),   // I-5
    core_game_rb_cards.UseReversalResp        UseReversal(1: core_game_rb_cards.UseReversalReq req)               throws (1: core_game_rb_cards.GameException e),   // I-6
    core_game_rb_cards.SettleRoundResp        SettleRound(1: core_game_rb_cards.SettleRoundReq req)               throws (1: core_game_rb_cards.GameException e),   // I-7
    core_game_rb_cards.FeedbackResp           FeedbackDialogue(1: core_game_rb_cards.FeedbackReq req)             throws (1: core_game_rb_cards.GameException e),   // I-8
    core_game_rb_cards.AdvanceResp            Advance(1: core_game_rb_cards.AdvanceReq req)                       throws (1: core_game_rb_cards.GameException e),   // I-9
    core_game_rb_cards.GetFinalResultResp     GetFinalResult(1: core_game_rb_cards.GetFinalResultReq req)         throws (1: core_game_rb_cards.GameException e),   // I-10
    core_game_rb_cards.ExecutePunishmentResp  ExecutePunishment(1: core_game_rb_cards.ExecutePunishmentReq req)   throws (1: core_game_rb_cards.GameException e),   // I-11
}