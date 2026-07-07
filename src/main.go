package main

import (
	"context"
	"log"

	"github.com/joho/godotenv"

	"magic-girl-game/src/agent/component/cozeloop"
	v1 "magic-girl-game/src/kitex_gen/game/v1/gameservice"
)

func main() {
	// 加载项目根目录 .env（DEEPSEEK_API_KEY / COZELOOP_* 等）。
	// 缺失不算错误：各能力各自留有「未配置即跳过」的降级路径。
	_ = godotenv.Load(".env")

	// 接入 CozeLoop（扣子罗盘）：注册 Eino 全局回调，agent 层的模型调用自动
	// 上报 trace。未配置 COZELOOP_* 时静默跳过。退出前 flush，防止丢 span。
	shutdown := cozeloop.MustSetup(context.Background(), cozeloop.Config{})
	defer shutdown()

	svr := v1.NewServer(new(GameServiceImpl))

	if err := svr.Run(); err != nil {
		log.Println(err.Error())
	}
}
