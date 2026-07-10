package agent

import (
	"context"
	"sync"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// ---- 记录型 tracer：断言 root/child span 的开启、父子关系与收尾 ----

type recSpan struct {
	name     string
	traceID  string
	parent   *recSpan
	finished bool
	tr       *recTracer
}

func (s *recSpan) Finish(context.Context)                  { s.tr.mu.Lock(); s.finished = true; s.tr.mu.Unlock() }
func (s *recSpan) SetTags(context.Context, map[string]any) {}
func (s *recSpan) TraceID() string                         { return s.traceID }

type ctxSpanKey struct{}

type recTracer struct {
	mu     sync.Mutex
	roots  []*recSpan
	childs []*recSpan
}

func (tr *recTracer) StartRoot(ctx context.Context, name string, _ map[string]any) (context.Context, SpanRef) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	s := &recSpan{name: name, traceID: "trace-1", tr: tr}
	tr.roots = append(tr.roots, s)
	return context.WithValue(ctx, ctxSpanKey{}, s), s
}

func (tr *recTracer) StartChild(ctx context.Context, parent SpanRef, name string, _ map[string]any) (context.Context, SpanRef) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	p, _ := parent.(*recSpan)
	s := &recSpan{name: name, traceID: "trace-1", parent: p, tr: tr}
	tr.childs = append(tr.childs, s)
	// 把当前 span 注入 ctx —— 模型调用若能读到它，即证明 RunCtx 流到了模型层
	return context.WithValue(ctx, ctxSpanKey{}, s), s
}

// ctxProbeModel 读取 ctx 里的当前 span，证明模型调用运行在 child span 之下。
type ctxProbeModel struct{ seen *[]string }

func (m ctxProbeModel) Generate(ctx context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	if s, ok := ctx.Value(ctxSpanKey{}).(*recSpan); ok && s != nil {
		*m.seen = append(*m.seen, s.name)
	} else {
		*m.seen = append(*m.seen, "<no-span>")
	}
	return schema.AssistantMessage("ok", nil), nil
}

func (m ctxProbeModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, _ := m.Generate(ctx, in, opts...)
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

// TestTurnLoop_UnifiedTrace 验证「一个 MagicGirl 实例 = 一棵 trace」：
// root 只开一次；每轮一个挂在 root 下的 child；child 的 ctx 流到了模型调用；
// 每个 child 与 root 都正确 Finish。全程零 API 费用。
func TestTurnLoop_UnifiedTrace(t *testing.T) {
	tr := &recTracer{}
	var seen []string
	f := NewFactory(FactoryConfig{Tracer: tr})
	ctx := context.Background()

	loop, err := f.NewTurnLoop(ctx, AgentConfig{
		ID: "lily", Name: "莉莉艾尔", SystemPrompt: "你是莉莉艾尔。",
		ChatModel: ctxProbeModel{seen: &seen},
	})
	if err != nil {
		t.Fatalf("NewTurnLoop: %v", err)
	}
	loop.Start(ctx)

	player := NewPerson("player", "玩家", "")
	for i := 0; i < 3; i++ { // 跑 3 轮
		player.SendMessage(ctx, loop, "问题")
		if _, err := loop.DealMessage(ctx, nil); err != nil {
			t.Fatalf("DealMessage #%d: %v", i, err)
		}
	}
	loop.Stop()
	if err, _ := loop.Wait(); err != nil {
		t.Fatalf("Wait: %v", err)
	}

	// root 恰好一个（一实例一棵 trace）
	if len(tr.roots) != 1 {
		t.Fatalf("root span 数 = %d, 期望 1", len(tr.roots))
	}
	root := tr.roots[0]
	// child 恰好 3 个，且都以 root 为父
	if len(tr.childs) != 3 {
		t.Fatalf("child span 数 = %d, 期望 3", len(tr.childs))
	}
	for _, c := range tr.childs {
		if c.parent != root {
			t.Fatalf("child %q 的父不是 root", c.name)
		}
		if !c.finished {
			t.Fatalf("child %q 未 Finish", c.name)
		}
	}
	// 模型调用 3 次，每次都运行在对应的 child span 之下（RunCtx 正确传播）
	if len(seen) != 3 {
		t.Fatalf("模型调用次数 = %d, 期望 3", len(seen))
	}
	for i, name := range seen {
		want := tr.childs[i].name
		if name != want {
			t.Fatalf("第 %d 次模型调用运行在 %q 之下，期望 %q（RunCtx 未传播到模型层）", i, name, want)
		}
	}
	// Stop 后 root 收尾
	if !root.finished {
		t.Fatal("root span 未 Finish")
	}
	// RootTraceID 可用
	if loop.RootTraceID() != "trace-1" {
		t.Fatalf("RootTraceID = %q, 期望 trace-1", loop.RootTraceID())
	}
}
