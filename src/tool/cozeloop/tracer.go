package cozeloop

import (
	"context"

	"github.com/coze-dev/cozeloop-go"

	"magic-girl-game/src/core/agent"
)

// Tracer 用 CozeLoop 实现 agent.Tracer：把一个 MagicGirl 实例的所有轮次
// 串联成一棵 trace（root span → 每轮 turn span → 模型 span 自动嵌套）。
//
// 依赖 CozeLoop 默认 client：Setup（或任意 NewClient）会设置它；未配置时
// 包级 StartSpan 返回 noop span，安全降级、不 panic。
type Tracer struct{}

// NewTracer 返回一个 CozeLoop 观测器，注入 agent.Factory 即可。
func NewTracer() agent.Tracer { return Tracer{} }

type spanRef struct{ span cozeloop.Span }

func (s spanRef) Finish(ctx context.Context) {
	if s.span != nil {
		s.span.Finish(ctx)
	}
}

func (s spanRef) SetTags(ctx context.Context, tags map[string]any) {
	if s.span != nil && len(tags) > 0 {
		s.span.SetTags(ctx, tags)
	}
}

func (s spanRef) TraceID() string {
	if s.span == nil {
		return ""
	}
	return s.span.GetTraceID()
}

// StartRoot 为 MagicGirl 实例开根 span（一实例一棵 trace）。
func (Tracer) StartRoot(ctx context.Context, name string, tags map[string]any) (context.Context, agent.SpanRef) {
	ctx, span := cozeloop.StartSpan(ctx, name, "custom")
	if len(tags) > 0 {
		span.SetTags(ctx, tags)
	}
	return ctx, spanRef{span: span}
}

// StartChild 在 parent 之下开子 span，返回的 ctx 携带该子 span，
// 使随后由 Eino 全局 handler 自动生成的模型 span 嵌套其下。
func (Tracer) StartChild(ctx context.Context, parent agent.SpanRef, name string, tags map[string]any) (context.Context, agent.SpanRef) {
	var opts []cozeloop.StartSpanOption
	if p, ok := parent.(spanRef); ok && p.span != nil {
		opts = append(opts, cozeloop.WithChildOf(p.span)) // 显式挂到根 span 下
	}
	ctx, span := cozeloop.StartSpan(ctx, name, "custom", opts...)
	if len(tags) > 0 {
		span.SetTags(ctx, tags)
	}
	return ctx, spanRef{span: span}
}
