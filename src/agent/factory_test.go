package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/joho/godotenv"

	"magic-girl-game/src/agent/component"
)

// loadDotEnv 从项目根目录加载 .env（测试的工作目录在 src/agent，向上找）。
func loadDotEnv(t *testing.T) {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(thisFile), "..", "..") // src/agent -> 项目根
	_ = godotenv.Load(filepath.Join(root, ".env"))
}

// ---------------------------------------------------------------- 离线测试（fake 模型，零 API 费用）

// fakeModel 实现 model.BaseChatModel：回显最后一条输入并附带 token 用量。
type fakeModel struct{}

func (fakeModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	// 回显最后一条非临时指令的消息，模拟「基于对方发言作答」
	last := in[len(in)-1].Content
	for i := len(in) - 1; i >= 0; i-- {
		if !strings.HasPrefix(in[i].Content, "【本轮指令】") {
			last = in[i].Content
			break
		}
	}
	out := schema.AssistantMessage(fmt.Sprintf("收到：%s", last), nil)
	out.ResponseMeta = &schema.ResponseMeta{
		Usage: &schema.TokenUsage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15},
	}
	return out, nil
}

func (m fakeModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, in, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

// TestTurnLoop_Lifecycle 用 fake 模型验证完整生命周期：
// Start → Receive/AppendHistory（只进历史）→ SendMessage 汇总 → DealMessage
// 结算 → 历史落地 → 链路记录 → Stop/Wait。
func TestTurnLoop_Lifecycle(t *testing.T) {
	f := NewFactory(FactoryConfig{})
	ctx := context.Background()

	loop, err := f.NewTurnLoop(ctx, AgentConfig{
		ID: "lily", Name: "莉莉艾尔", Brief: "温柔的魔法少女",
		SystemPrompt: "你是莉莉艾尔。",
		ChatModel:    fakeModel{},
	})
	if err != nil {
		t.Fatalf("NewTurnLoop: %v", err)
	}
	loop.Start(ctx)

	// 只进历史、不触发模型调用
	loop.Receive(Brief{ID: "vera", Name: "薇拉诺", Info: "毒舌的魔法少女"}, "你今晚站哪边？")
	loop.AppendHistory("【全场通告】第 0 轮准备完成。")
	if n := len(loop.History()); n != 2 {
		t.Fatalf("Receive/AppendHistory 后历史条数 = %d, 期望 2", n)
	}
	if len(loop.Trace()) != 0 {
		t.Fatal("未发生模型调用不应有链路记录")
	}

	// 同一发送方连发两条 → 汇总进待处理缓存，不触发模型
	player := Brief{ID: "player", Name: "玩家", Info: "真人参与者"}
	loop.SendMessage(player, "你好")
	loop.SendMessage(player, "今晚请多关照")
	if from, msgs := loop.Pending(); from.ID != "player" || len(msgs) != 2 {
		t.Fatalf("待处理缓存异常: from=%+v msgs=%v", from, msgs)
	}
	if len(loop.Trace()) != 0 {
		t.Fatal("SendMessage 不应触发模型调用")
	}

	// DealMessage 结算：两条消息合并为一轮；发送方为真人（无 TurnLoop）传 nil
	m1, err := loop.DealMessage(ctx, nil, WithInstruction("简短回应"))
	if err != nil {
		t.Fatalf("DealMessage #1: %v", err)
	}
	if m1.SpeakerID != "lily" || !strings.Contains(m1.Content, "你好") || !strings.Contains(m1.Content, "今晚请多关照") {
		t.Fatalf("汇总消息未生效: %+v", m1)
	}
	if from, msgs := loop.Pending(); from.ID != "" || msgs != nil {
		t.Fatal("DealMessage 后缓存应清空")
	}

	// 空缓存再结算应报错
	if _, err := loop.DealMessage(ctx, nil); err == nil {
		t.Fatal("空缓存 DealMessage 应报错")
	}

	// 历史：2（Receive/AppendHistory）+ 1（汇总后的 user）+ 1（assistant）
	if n := len(loop.History()); n != 4 {
		t.Fatalf("历史条数 = %d, 期望 4", n)
	}

	// 链路检测
	turns := loop.Trace()
	if len(turns) != 1 {
		t.Fatalf("链路记录条数 = %d, 期望 1", len(turns))
	}
	tr := turns[0]
	if tr.AgentID != "lily" || tr.Err != "" || tr.Latency <= 0 || tr.Events == 0 || tr.Reply == "" {
		t.Fatalf("链路记录异常: %+v", tr)
	}
	if _, _, total := loop.TotalTokens(); total != 15 {
		t.Fatalf("累计 token = %d, 期望 15", total)
	}

	// 干净退出
	loop.Stop()
	exitErr, unhandled := loop.Wait()
	if exitErr != nil {
		t.Fatalf("退出原因: %v", exitErr)
	}
	if len(unhandled) != 0 {
		t.Fatalf("存在未处理输入: %d", len(unhandled))
	}
}

// TestTurnLoop_SendMessagePanic 不同角色在缓存未结算时发消息必须 panic。
func TestTurnLoop_SendMessagePanic(t *testing.T) {
	f := NewFactory(FactoryConfig{})
	loop, err := f.NewTurnLoop(context.Background(), AgentConfig{
		ID: "lily", SystemPrompt: "你是莉莉艾尔。", ChatModel: fakeModel{},
	})
	if err != nil {
		t.Fatalf("NewTurnLoop: %v", err)
	}
	loop.SendMessage(Brief{ID: "player", Name: "玩家"}, "你好")

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("不同发送方应触发 panic")
		} else {
			t.Logf("按预期 panic: %v", r)
		}
	}()
	loop.SendMessage(Brief{ID: "vera", Name: "薇拉诺"}, "让开，我来说")
}

// TestTurnLoop_AgentToAgent 两个 Agent 通过 SendMessage/DealMessage 往复对话：
// A 发给 B → B.DealMessage(A) 回复自动写回 A 的待处理缓存 → A.DealMessage(B)。
func TestTurnLoop_AgentToAgent(t *testing.T) {
	f := NewFactory(FactoryConfig{})
	ctx := context.Background()

	loops, err := f.NewTurnLoops(ctx, []AgentConfig{
		{ID: "lily", Name: "莉莉艾尔", Brief: "温柔的魔法少女", SystemPrompt: "你是莉莉艾尔。", ChatModel: fakeModel{}},
		{ID: "vera", Name: "薇拉诺", Brief: "毒舌的魔法少女", SystemPrompt: "你是薇拉诺。", ChatModel: fakeModel{}},
	})
	if err != nil {
		t.Fatalf("NewTurnLoops: %v", err)
	}
	lily, vera := loops[0], loops[1]
	lily.Start(ctx)
	vera.Start(ctx)
	defer lily.Stop()
	defer vera.Stop()

	// lily 主动向 vera 发话（上层编排代为投递）
	vera.SendMessage(lily.Brief(), "今晚你打算出什么牌？")

	// vera 结算并回复，回复自动回送到 lily 的待处理缓存
	r1, err := vera.DealMessage(ctx, lily)
	if err != nil {
		t.Fatalf("vera.DealMessage: %v", err)
	}
	if from, msgs := lily.Pending(); from.ID != "vera" || len(msgs) != 1 || msgs[0] != r1.Content {
		t.Fatalf("回复未回送到 lily 缓存: from=%+v msgs=%v", from, msgs)
	}

	// sender 与缓存来源不一致时报错（不 panic）
	if _, err := lily.DealMessage(ctx, lily); err == nil {
		t.Fatal("sender 不一致应报错")
	}
	lily.SendMessage(Brief{ID: "vera", Name: "薇拉诺"}, "补一句")

	// lily 结算，回复回送 vera
	r2, err := lily.DealMessage(ctx, vera)
	if err != nil {
		t.Fatalf("lily.DealMessage: %v", err)
	}
	if from, msgs := vera.Pending(); from.ID != "lily" || len(msgs) != 1 || msgs[0] != r2.Content {
		t.Fatalf("回复未回送到 vera 缓存: from=%+v msgs=%v", from, msgs)
	}
}

// TestFactory_Validation 构造校验（不发请求）。
func TestFactory_Validation(t *testing.T) {
	loadDotEnv(t)
	if os.Getenv(component.EnvAPIKey) == "" {
		t.Setenv(component.EnvAPIKey, "test-key") // 只走构造，不发请求
	}
	f := NewFactory(FactoryConfig{})
	ctx := context.Background()

	if _, err := f.NewTurnLoop(ctx, AgentConfig{}); err == nil {
		t.Fatal("空 ID 应该报错")
	}
	if _, err := f.NewTurnLoops(ctx, nil); err == nil {
		t.Fatal("空配置列表应该报错")
	}
	if _, err := f.NewTurnLoops(ctx, []AgentConfig{
		{ID: "a", SystemPrompt: "x"}, {ID: "a", SystemPrompt: "y"},
	}); err == nil {
		t.Fatal("重复 ID 应该报错")
	}
	if _, err := f.NewTurnLoop(ctx, AgentConfig{ID: "c", Provider: ProviderAnthropic}); err == nil {
		t.Fatal("anthropic 预留位应返回未实现错误")
	}
	if loops, err := f.NewTurnLoops(ctx, []AgentConfig{
		{ID: "a", SystemPrompt: "x"}, {ID: "b", SystemPrompt: "y"},
	}); err != nil || len(loops) != 2 {
		t.Fatalf("批量生产失败: %v", err)
	}
}

// ---------------------------------------------------------------- 真实模型测试（会产生 API 费用！）
//
// 双重门禁：需要 .env 配置 DEEPSEEK_API_KEY，且显式设置 RUN_LLM_TESTS=1 才会执行：
//
//	RUN_LLM_TESTS=1 go test ./src/agent/ -run TestTurnLoop_DeepSeek -v
//
// 共 3 次模型调用：玩家→莉莉艾尔 1 次；莉莉艾尔↔薇拉诺往复各 1 次。
func TestTurnLoop_DeepSeek(t *testing.T) {
	loadDotEnv(t)
	if os.Getenv(component.EnvAPIKey) == "" {
		t.Skipf("未配置 %s（.env），跳过", component.EnvAPIKey)
	}
	if os.Getenv("RUN_LLM_TESTS") != "1" {
		t.Skip("真实 API 调用会产生费用，需显式 RUN_LLM_TESTS=1 才执行")
	}

	f := NewFactory(FactoryConfig{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	temp := float32(1.3) // 角色扮演类推荐较高温度
	maxTokens := 200     // 控制单次调用成本
	loops, err := f.NewTurnLoops(ctx, []AgentConfig{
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

	// 第 1 轮：玩家（无 TurnLoop，sender 传 nil）→ 莉莉艾尔
	player := Brief{ID: "player", Name: "玩家", Info: "真人参与者"}
	lily.SendMessage(player, "你好呀，今晚的审判你怎么看？")
	lily.SendMessage(player, "偷偷告诉我你会不会出红牌？")
	m1, err := lily.DealMessage(ctx, nil, WithInstruction("以角色口吻回应，不要直接剧透你最终会出什么牌。"))
	if err != nil {
		t.Fatalf("lily.DealMessage: %v", err)
	}
	t.Logf("【玩家→莉莉艾尔（两条汇总）】回复: %s", m1.Content)

	// 第 2 轮：莉莉艾尔 → 薇拉诺（上层编排投递），薇拉诺回复自动回送
	vera.SendMessage(lily.Brief(), "薇拉诺，我们……能不能都出红牌？我不想看到任何人被处刑。")
	m2, err := vera.DealMessage(ctx, lily, WithInstruction("以角色口吻回应对方的求和。"))
	if err != nil {
		t.Fatalf("vera.DealMessage: %v", err)
	}
	t.Logf("【莉莉艾尔→薇拉诺】回复: %s", m2.Content)

	// 第 3 轮：莉莉艾尔结算缓存里薇拉诺的回复（回送则写回 vera 缓存）
	if from, msgs := lily.Pending(); from.ID != "vera" || len(msgs) != 1 {
		t.Fatalf("薇拉诺的回复未回送到莉莉艾尔缓存: from=%+v msgs=%v", from, msgs)
	}
	m3, err := lily.DealMessage(ctx, vera)
	if err != nil {
		t.Fatalf("lily.DealMessage #2: %v", err)
	}
	t.Logf("【薇拉诺→莉莉艾尔】回复: %s", m3.Content)

	// 输出两条链路的完整检测数据
	for _, l := range []*TurnLoop{lily, vera} {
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
