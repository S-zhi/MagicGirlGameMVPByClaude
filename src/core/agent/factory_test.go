package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/joho/godotenv"

	"magic-girl-game/src/tool/chatmodel"
)

// loadDotEnv 从项目根目录加载 .env（测试的工作目录在 src/core/agent，向上找）。
func loadDotEnv(t *testing.T) {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(thisFile), "..", "..", "..") // src/core/agent -> 项目根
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
	loop.Receive(ctx, Brief{ID: "vera", Name: "薇拉诺", Info: "毒舌的魔法少女"}, "你今晚站哪边？")
	loop.AppendHistory("【全场通告】第 0 轮准备完成。")
	if n := len(loop.History()); n != 2 {
		t.Fatalf("Receive/AppendHistory 后历史条数 = %d, 期望 2", n)
	}
	if len(loop.Trace()) != 0 {
		t.Fatal("未发生模型调用不应有链路记录")
	}

	// 同一发送方连发两条 → 汇总进待处理缓存，不触发模型
	player := NewPerson("player", "玩家", "真人参与者")
	player.SendMessage(ctx, loop, "你好")
	player.SendMessage(ctx, loop, "今晚请多关照")
	if from, msgs := loop.Pending(); from.ID != "player" || len(msgs) != 2 {
		t.Fatalf("待处理缓存异常: from=%+v msgs=%v", from, msgs)
	}
	if len(loop.Trace()) != 0 {
		t.Fatal("SendMessage 不应触发模型调用")
	}

	// DealMessage 结算：两条消息合并为一轮；发送方为真人（无 MagicGirl）传 nil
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
	NewPerson("player", "玩家", "").SendMessage(context.Background(), loop, "你好")

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("不同发送方应触发 panic")
		} else {
			t.Logf("按预期 panic: %v", r)
		}
	}()
	NewPerson("vera", "薇拉诺", "").SendMessage(context.Background(), loop, "让开，我来说")
}

// TestTurnLoop_AgentToAgent 两个 Agent 往复对话（回送走 SendMessage+WithHistory）：
// A.SendMessage(B) → B.DealMessage(A)，回复写入 A 的历史、不占用 A 待处理缓存；
// 要 A 再说话需显式再 SendMessage(A)。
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

	// lily 主动向 vera 发话 → 进 vera 待处理缓存
	lily.SendMessage(ctx, vera, "今晚你打算出什么牌？")

	// vera 结算并回复；回复作为历史回送给 lily
	r1, err := vera.DealMessage(ctx, lily)
	if err != nil {
		t.Fatalf("vera.DealMessage: %v", err)
	}
	// vera 缓存清空；回复不进 lily 待处理缓存，而是写入 lily 历史
	if from, msgs := vera.Pending(); from.ID != "" || msgs != nil {
		t.Fatalf("vera 缓存应清空: from=%+v msgs=%v", from, msgs)
	}
	if from, _ := lily.Pending(); from.ID != "" {
		t.Fatalf("回复不应进入 lily 待处理缓存: from=%+v", from)
	}
	if h := lily.History(); len(h) == 0 || !strings.Contains(h[len(h)-1].Content, r1.Content) {
		t.Fatalf("回复未写入 lily 历史: %+v", h)
	}

	// lily 要回应需显式再被 SendMessage 触发 → 进 lily 待处理缓存
	vera.SendMessage(ctx, lily, "补一句")
	if from, msgs := lily.Pending(); from.ID != "vera" || len(msgs) != 1 {
		t.Fatalf("lily 待处理缓存异常: from=%+v msgs=%v", from, msgs)
	}

	// lily 结算，回复作为历史回送 vera
	r2, err := lily.DealMessage(ctx, vera)
	if err != nil {
		t.Fatalf("lily.DealMessage: %v", err)
	}
	if from, _ := vera.Pending(); from.ID != "" {
		t.Fatalf("回复不应进入 vera 待处理缓存: from=%+v", from)
	}
	if h := vera.History(); len(h) == 0 || !strings.Contains(h[len(h)-1].Content, r2.Content) {
		t.Fatalf("回复未写入 vera 历史: %+v", h)
	}

	// sender 与缓存来源不一致时报错（不 panic）
	vera.SendMessage(ctx, lily, "再补一句")
	if _, err := lily.DealMessage(ctx, NewPerson("player", "玩家", "")); err == nil {
		t.Fatal("sender 不一致应报错")
	}
}

// TestFactory_Validation 构造校验（不发请求）。
func TestFactory_Validation(t *testing.T) {
	loadDotEnv(t)
	if os.Getenv(chatmodel.EnvAPIKey) == "" {
		t.Setenv(chatmodel.EnvAPIKey, "test-key") // 只走构造，不发请求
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

// 真实模型测试见 deepseek_external_test.go（外部测试包 agent_test，
// 因其需 import tool/chatmodel、tool/cozeloop（后者 import 本包），
// 与本包内测试放一起会成 import 环）。
