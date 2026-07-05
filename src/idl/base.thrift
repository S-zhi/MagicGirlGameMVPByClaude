namespace go common.base


// =========================================================
//  通用错误码
// =========================================================

enum ErrCode {
    OK                    = 0,      // 成功

    // 通用 / 系统 (1xxx)
    INTERNAL              = 1000,   // 内部错误
    INVALID_PARAM         = 1001,   // 参数非法
    UNAUTHORIZED          = 1002,   // 未认证 / 无权限
    RATE_LIMITED          = 1003,   // 限流
    UPSTREAM_MODEL_ERROR  = 1004,   // 模型调用失败（LLM 上游异常）
    UPSTREAM_TIMEOUT      = 1005,   // 模型调用超时

    // 对局生命周期 (2xxx)
    MATCH_NOT_FOUND       = 2000,   // 对局不存在
    MATCH_ALREADY_ENDED   = 2001,   // 对局已结束
    NOT_MATCH_PLAYER      = 2002,   // 非本局参与者
    ROUND_NOT_FOUND       = 2003,   // 局号不存在 / 越界

    // 阶段与动作 (3xxx)
    PHASE_MISMATCH        = 3000,   // 当前阶段不允许该操作
    DIALOGUE_LIMIT_REACHED= 3001,   // 对话次数已用尽
    CHOICE_ALREADY_LOCKED = 3002,   // 选择已锁定，不可更改
    CHOICE_NOT_MADE       = 3003,   // 尚未做出选择
    NO_REVERSAL_TICKET    = 3004,   // 未持有反转奖券
    REVERSAL_ALREADY_USED = 3005,   // 反转奖券已使用
    ROUND_NOT_SETTLED     = 3006,   // 本局尚未结算
    ROUND_ALREADY_SETTLED = 3007,   // 本局已结算（幂等命中）
    ADVANCE_CONFLICT      = 3008,   // 推进冲突（from_round 与当前不符）
    NOT_YET_FINISHED      = 3009,   // 6局未结束，不能最终结算/处刑
    ALREADY_EXECUTED      = 3010,   // 已处刑
}

// =========================================================
//  通用请求 / 响应
// =========================================================

struct UserContext {
    1: string user_id,                       // 登录用户 ID
    2: optional string user_name,            // 用户昵称
    3: optional string role,                 // 用户角色，例如 user/admin
    4: optional string session_id,           // 会话 ID
    5: optional string access_token,         // 认证 token，可按实际网关设计决定是否传
}

struct BaseReq {
    1: UserContext user,                     // 基础用户信息
    2: optional string request_id,           // 请求 ID，便于排查问题
    3: optional string trace_id,             // 链路追踪 ID
    4: optional string client_ip,            // 客户端 IP
    5: optional string device_id,            // 设备 ID
    6: optional string client_version,       // 客户端版本
    7: optional i64    ts,                   // 客户端请求时间，毫秒时间戳
}

struct BaseResp {
    1: ErrCode code,                         // 响应码
    2: string  message,                      // 响应信息
    3: optional string request_id,           // 回传请求 ID
    4: optional string trace_id,             // 回传链路 ID
}
