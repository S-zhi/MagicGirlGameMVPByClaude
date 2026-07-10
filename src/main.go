package main

import (
	"context"
	"log/slog"

	"github.com/joho/godotenv"

	"magic-girl-game/src/handler"
	v1 "magic-girl-game/src/kitex_gen/game/v1/gameservice"
	"magic-girl-game/src/tool/cozeloop"
	"magic-girl-game/src/tool/logger"
)

func main() {
	// 加载项目根目录 .env（DEEPSEEK_API_KEY / COZELOOP_* / TLS_* 等）。
	// 缺失不算错误：各能力各自留有「未配置即跳过」的降级路径。
	_ = godotenv.Load(".env")

	// 日志最先初始化：slog 全局默认 + 可选火山引擎 TLS 上报。
	// 其 shutdown 最先 defer（最后执行），保证后续组件的收尾日志也被冲刷上报。
	_, logShutdown := logger.MustSetup(logger.Config{})
	defer logShutdown()

	// 接入 CozeLoop（扣子罗盘）：注册 Eino 全局回调，agent 层的模型调用自动
	// 上报 trace。未配置 COZELOOP_* 时静默跳过。退出前 flush，防止丢 span。
	shutdown := cozeloop.MustSetup(context.Background(), cozeloop.Config{})
	defer shutdown()

	svr := v1.NewServer(new(handler.GameServiceImpl))

	slog.Info("kitex 服务启动", "service", "game.v1.GameService")
	if err := svr.Run(); err != nil {
		slog.Error("kitex 服务退出", "err", err)
	}
}
