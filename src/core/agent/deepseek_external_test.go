package agent_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/joho/godotenv"

	"magic-girl-game/src/core/agent"
	"magic-girl-game/src/tool/chatmodel"
	"magic-girl-game/src/tool/cozeloop"
)

// 外部测试包（agent_test）：需要 import tool/cozeloop（它 import core/agent），
// 放在包内测试会形成 import 环，故独立于此。

func loadDotEnvExt(t *testing.T) {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(thisFile), "..", "..", "..") // src/core/agent -> 项目根
	_ = godotenv.Load(filepath.Join(root, ".env"))
}

// TestTurnLoop_DeepSeek 真实模型测试（会产生 API 费用！）。
// 双重门禁：.env 配置 DEEPSEEK_API_KEY 且显式 RUN_LLM_TESTS=1 才执行：
//
//	RUN_LLM_TESTS=1 go test ./src/core/agent/ -run TestTurnLoop_DeepSeek -v
//
// 共 3 次模型调用：玩家→莉莉艾尔 1 次；莉莉艾尔↔薇拉诺往复各 1 次。
// 每个 MagicGirl 实例的所有轮次会在 CozeLoop 上串成一棵 trace（root→turn→model）。
func TestTurnLoop_DeepSeek(t *testing.T) {
	loadDotEnvExt(t)
	if os.Getenv(chatmodel.EnvAPIKey) == "" {
		t.Skipf("未配置 %s（.env），跳过", chatmodel.EnvAPIKey)
	}
	if os.Getenv("RUN_LLM_TESTS") != "1" {
		t.Skip("真实 API 调用会产生费用，需显式 RUN_LLM_TESTS=1 才执行")
	}

	// 接入 CozeLoop：注册 Eino 全局回调 + 设默认 client（Tracer 依赖它）。
	shutdown, enabled, err := cozeloop.Setup(context.Background(), cozeloop.Config{})
	if err != nil {
		t.Fatalf("cozeloop.Setup: %v", err)
	}
	defer shutdown() // 退出前 flush，确保 span 上报完成
	t.Logf("CozeLoop 上报: enabled=%v", enabled)

	// 注入 CozeLoop Tracer：让每个 MagicGirl 实例的多轮串成一棵 trace
	f := agent.NewFactory(agent.FactoryConfig{Tracer: cozeloop.NewTracer()})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	temp := float32(1.3) // 角色扮演类推荐较高温度
	maxTokens := 200     // 控制单次调用成本
	loops, err := f.NewTurnLoops(ctx, []agent.AgentConfig{
		{
			ID: "lily", Name: "莉莉艾尔", Brief: "温柔的魔法少女",
			SystemPrompt: "你是莉莉艾尔，温柔真诚的魔法少女，正参加「魔女审判」博弈。说话轻柔，回复保持在两句以内。",
			Temperature:  &temp, MaxTokens: &maxTokens,
		},
		{
			ID: "vera", Name: "薇拉诺", Brief: "毒舌的魔法少女",
			SystemPrompt: "你是薇拉诺，讥诮自信的魔法少女，正参加「魔女审判」博弈。说话带刺，回复保持在两句以内。",
			Temperature:  &temp, MaxTokens: &maxTokens,
		},
	})
	if err != nil {
		t.Fatalf("NewTurnLoops: %v", err)
	}
	lily, vera := loops[0], loops[1]
	lily.Start(ctx)
	vera.Start(ctx)
	defer lily.Stop()
	defer vera.Stop()
	t.Logf("CozeLoop trace: lily=%s vera=%s", lily.RootTraceID(), vera.RootTraceID())

	// 第 1 轮：玩家（真人角色 Person，sender 传 nil）→ 莉莉艾尔
	player := agent.NewPerson("player", "玩家", "真人参与者")
	player.SendMessage(ctx, lily, "你好呀，今晚的审判你怎么看？")
	player.SendMessage(ctx, lily, "偷偷告诉我你会不会出红牌？")
	m1, err := lily.DealMessage(ctx, nil, agent.WithInstruction("以角色口吻回应，不要直接剧透你最终会出什么牌。"))
	if err != nil {
		t.Fatalf("lily.DealMessage: %v", err)
	}
	t.Logf("【玩家→莉莉艾尔（两条汇总）】回复: %s", m1.Content)

	// 第 2 轮：莉莉艾尔 → 薇拉诺，薇拉诺回复自动回送
	lily.SendMessage(ctx, vera, "薇拉诺，我们……能不能都出红牌？我不想看到任何人被处刑。")
	m2, err := vera.DealMessage(ctx, lily, agent.WithInstruction("以角色口吻回应对方的求和。"))
	if err != nil {
		t.Fatalf("vera.DealMessage: %v", err)
	}
	t.Logf("【莉莉艾尔→薇拉诺】回复: %s", m2.Content)

	// 第 3 轮：薇拉诺的回复已作为历史回送进莉莉艾尔（不占用其待处理缓存）；
	// 玩家再追问驱动莉莉艾尔结合该上下文回应。
	if from, _ := lily.Pending(); from.ID != "" {
		t.Fatalf("薇拉诺的回复不应进入莉莉艾尔待处理缓存: from=%+v", from)
	}
	player.SendMessage(ctx, lily, "她这么说，你还坚持善意吗？")
	m3, err := lily.DealMessage(ctx, nil, agent.WithInstruction("结合薇拉诺刚才的话，以角色口吻简短回应。"))
	if err != nil {
		t.Fatalf("lily.DealMessage #2: %v", err)
	}
	t.Logf("【玩家追问→莉莉艾尔（含薇拉诺上下文）】回复: %s", m3.Content)

	// 输出两条链路的完整检测数据
	for _, l := range []*agent.MagicGirl{lily, vera} {
		for _, tr := range l.Trace() {
			t.Logf("链路[%s] 第%d轮 耗时=%v tokens=%d/%d/%d 事件=%d 输入=%v 回复=%q err=%q",
				tr.AgentID, tr.Seq, tr.Latency.Round(time.Millisecond),
				tr.PromptTokens, tr.CompletionTokens, tr.TotalTokens,
				tr.Events, tr.Inputs, tr.Reply, tr.Err)
		}
		p, c, tot := l.TotalTokens()
		t.Logf("链路[%s] 累计 tokens: prompt=%d completion=%d total=%d", l.ID(), p, c, tot)
	}
}
