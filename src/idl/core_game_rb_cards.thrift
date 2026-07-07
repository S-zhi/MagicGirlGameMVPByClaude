include "base.thrift"
namespace go game.v1



enum Card {
    UNKNOWN = 0,
    RED     = 1,   // 红
    BLUE    = 2,   // 蓝
}

// 对局阶段（状态机）
enum Phase {
    RULE_INTRO   = 0,   // 规则 Agent 介绍
    DIALOGUE     = 1,   // 对话阶段
    CHOICE       = 2,   // 抉择阶段
    ITEM         = 3,   // 道具阶段（反转奖券）
    ROUND_SETTLE = 4,   // 本局翻牌结算
    FEEDBACK     = 5,   // 反馈对话（仅用户可见）
    FINAL_SETTLE = 6,   // 最终结算
    EXECUTION    = 7,   // 处刑
    ENDED        = 8,   // 已结束
}

// =========================================================
//  基础实体
// =========================================================

struct Player {
    1: string  player_id,
    2: string  name,
    3: string  character_id,        // 使用的角色
    4: i32     score,
    5: bool    is_user,             // 是否为真人用户
    6: bool    has_reversal_ticket, // 本局是否持有反转奖券
    7: bool    is_eliminated,
}

struct Pairing {
    1: i32    round_no,             // 第几局（1..6）
    2: string player_a_id,
    3: string player_b_id,
}

struct DialogueMessage {
    1: string speaker_id,
    2: string speaker_name,
    3: string content,
    4: i64    ts,                   // 毫秒时间戳
}

struct PairDialogue {
    1: Pairing               pairing,
    2: list<DialogueMessage> messages,
}

struct RoundResult {
    1:  i32    round_no,
    2:  string player_a_id,
    3:  string player_b_id,
    4:  Card   a_card,              // 翻转后的最终卡片
    5:  Card   b_card,
    6:  bool   reversal_used,
    7:  string reversal_by,         // 使用者 player_id（未使用则空）
    8:  i32    a_delta,
    9:  i32    b_delta,
    10: i32    a_total,
    11: i32    b_total,
}

struct RankEntry {
    1: i32    rank,
    2: string player_id,
    3: string name,
    4: i32    score,
    5: bool   is_eliminated,        // 后 3 名 = true
}

struct MatchState {
    1:  string        match_id,
    2:  i32           current_round,
    3:  Phase         phase,
    4:  list<Player>  players,
    5:  Pairing       current_pairing,      // 用户当前对手
    6:  optional Card my_locked_card,       // 用户已锁定的选择（未锁定则空）
    7:  bool          my_has_ticket,        // 用户本局是否持券
    8:  i32           dialogue_used,
    9:  i32           dialogue_limit,
    10: i64           phase_deadline_ts,    // 0 = 不限时
}

struct FinalRanking {
    1: list<RankEntry> rankings,
    2: list<string>    eliminated_ids,      // 被处刑（后 3 名）
    3: bool            executed,            // 处刑是否已执行
}

// =========================================================
//  请求 / 响应
// =========================================================

// I-1
struct GetMatchStateReq {
    1: base.BaseReq base,
    2: string  match_id,
}

struct GetMatchStateResp {
    1: base.BaseResp  base,
    2: optional MatchState state,
}

// I-2 用户发言（R-07 / R-09）
struct SendDialogueReq {
    1: base.BaseReq base,
    2: string  match_id,
    3: string  content,
}

struct SendDialogueResp {
    1: base.BaseResp             base,
    2: list<DialogueMessage> replies,      // AI 回复（可多条）
    3: i32                  remaining,     // 剩余对话次数
    4: bool                 phase_ended,   // 是否已达限制、进入抉择
}

// I-3
struct GetDialogueHistoryReq {
    1: base.BaseReq base,
    2: string  match_id,
}

struct GetDialogueHistoryResp {
    1: base.BaseResp             base,
    2: list<DialogueMessage> messages,
}

// I-4 观看其他组 NPC 对话（R-08）
struct ObserveOthersReq {
    1: base.BaseReq base,
    2: string  match_id,
}

struct ObserveOthersResp {
    1: base.BaseResp          base,
    2: list<PairDialogue> pairs,
}

// I-5 抉择：提交并锁定（R-10，幂等）
struct SubmitChoiceReq {
    1: base.BaseReq        base,
    2: string         match_id,
    3: Card           card,
    4: optional string client_token,      // 幂等键：重复提交返回已锁定结果
}

struct SubmitChoiceResp {
    1: base.BaseResp base,
    2: Card     locked_card,
    3: bool     already_locked,           // 是否为重复提交
}

// I-6 反转奖券（R-11，幂等）
struct UseReversalReq {
    1: base.BaseReq        base,
    2: string         match_id,
    3: bool           use,                // true=使用 / false=放弃
    4: optional string client_token,
}

struct UseReversalResp {
    1: base.BaseResp base,
    2: bool     applied,
    3: Card     opponent_card_after,      // 翻转后对手卡片（若使用）
}

// I-7 本局结算（R-12，幂等：按 round_no）
struct SettleRoundReq {
    1: base.BaseReq base,
    2: string  match_id,
    3: i32     round_no,
}

struct SettleRoundResp {
    1: base.BaseResp           base,
    2: optional RoundResult result,
}

// I-8 反馈对话（R-13，仅用户可见、不入 AI 记忆）
struct FeedbackReq {
    1: base.BaseReq base,
    2: string  match_id,
    3: string  content,                   // 为空 = 仅拉取 AI 反馈
}

struct FeedbackResp {
    1: base.BaseResp             base,
    2: list<DialogueMessage> messages,
    3: bool                 can_continue,
}

// I-9 推进局 / 阶段（R-14，幂等：按 from_round）
struct AdvanceReq {
    1: base.BaseReq base,
    2: string  match_id,
    3: i32     from_round,
}

struct AdvanceResp {
    1: base.BaseResp  base,
    2: optional MatchState state,
}

// I-10 最终结算（R-15）
struct GetFinalResultReq {
    1: base.BaseReq base,
    2: string  match_id,
}

struct GetFinalResultResp {
    1: base.BaseResp       base,
    2: optional FinalRanking result,
}

// I-11 处刑（R-16，幂等）
struct ExecutePunishmentReq {
    1: base.BaseReq base,
    2: string  match_id,
}

struct ExecutePunishmentResp {
    1: base.BaseResp       base,
    2: optional FinalRanking result,
}

// =========================================================
//  异常
// =========================================================

exception GameException {
    1: base.ErrCode code,
    2: string  message,
    3: optional string request_id,
    4: optional string trace_id,
}
