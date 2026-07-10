// Package cozeloop 把 Eino 的组件调用（ChatModel / Agent / Tool / Graph）自动
// 上报到 CozeLoop（扣子罗盘）观测看板。
//
// 接入方式遵循官方文档 https://docs.coze.cn/cozeloop_eino_trace_report ：
// 创建 client → 注册为 Eino 全局回调 handler，之后本项目 agent 层的每次模型
// 调用都会自动产出 span（含 input/output/token/latency/model），无需改业务代码。
//
// 与 DEEPSEEK_API_KEY / GitHub OAuth 一致，上报是「可选」的：未配置
// COZELOOP_API_TOKEN + COZELOOP_WORKSPACE_ID 时静默跳过，不阻塞启动
// （开发 / mock 体验）。
package cozeloop

import (
	"context"
	"log"
	"os"
	"strings"

	clc "github.com/cloudwego/eino-ext/callbacks/cozeloop"
	"github.com/cloudwego/eino/callbacks"
	"github.com/coze-dev/cozeloop-go"
)

const (
	// EnvAPIToken CozeLoop 访问令牌（PAT），在项目根目录 .env 配置。
	EnvAPIToken = "COZELOOP_API_TOKEN"
	// EnvWorkspaceID CozeLoop 空间 ID。
	EnvWorkspaceID = "COZELOOP_WORKSPACE_ID"
)

// Config CozeLoop 接入配置。字段留空时回落到对应环境变量。
type Config struct {
	APIToken    string
	WorkspaceID string
}

// Setup 初始化 CozeLoop 上报并注册为 Eino 全局 handler。
//
// 返回的 shutdown 必须在程序退出前调用（内部 client.Close 会 flush 队列里
// 未上报的 span，防止丢数据）；未配置上报时返回一个 no-op shutdown。
// enabled 表示是否真正启用了上报，便于调用方打日志。
func Setup(ctx context.Context, cfg Config) (shutdown func(), enabled bool, err error) {
	token := cfg.APIToken
	if token == "" {
		token = strings.TrimSpace(os.Getenv(EnvAPIToken))
	}
	workspaceID := cfg.WorkspaceID
	if workspaceID == "" {
		workspaceID = strings.TrimSpace(os.Getenv(EnvWorkspaceID))
	}

	// 两个都未配置：静默跳过（开发 / mock 体验）
	if token == "" || workspaceID == "" {
		return func() {}, false, nil
	}

	client, err := cozeloop.NewClient(
		cozeloop.WithAPIToken(token),
		cozeloop.WithWorkspaceID(workspaceID),
	)
	if err != nil {
		return func() {}, false, err
	}

	// 注册全局回调：此后所有 Eino 组件调用自动上报到 CozeLoop
	callbacks.AppendGlobalHandlers(clc.NewLoopHandler(client))

	shutdown = func() {
		// Close 会 flush 队列中未上报的 span，务必在退出前调用
		client.Close(context.Background())
	}
	return shutdown, true, nil
}

// MustSetup 是 Setup 的便捷封装：初始化失败只记日志、不 panic（观测是旁路
// 能力，不应因它挂掉主服务），并把是否启用打到日志。
func MustSetup(ctx context.Context, cfg Config) func() {
	shutdown, enabled, err := Setup(ctx, cfg)
	switch {
	case err != nil:
		log.Printf("[cozeloop] 初始化失败，跳过上报: %v", err)
	case enabled:
		log.Printf("[cozeloop] 已启用 Eino trace 上报（workspace 已配置）")
	default:
		log.Printf("[cozeloop] 未配置 %s / %s，跳过上报", EnvAPIToken, EnvWorkspaceID)
	}
	return shutdown
}
