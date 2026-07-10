package agent

import "context"

// SpanRef 一个已开启挂子 span、打标签、收尾。
// 具体实现由观测组件（如 CozeLoop）提供；默的观测 span 的引用，用于认 noop。
type SpanRef interface {
	// Finish 结束 span 并上报。
	Finish(ctx context.Context)
	// SetTags 追加业务标签。
	SetTags(ctx context.Context, tags map[string]any)
	// TraceID 所属 trace 的 ID（用于在看板检索；noop 返回空串）。
	TraceID() string
}

// Tracer 观测埋点抽象：把「一个 MagicGirl 实例的所有轮次」串联成一棵 trace。
//   - StartRoot：MagicGirl 启动时开一个根 span（整实例一棵 trace）。
//   - StartChild：每轮在根之下开一个子 span，返回的 ctx 携带该子 span，
//     使随后的模型调用自动挂在其下（root → turn → model）。
//
// 未接入观测时用 noopTracer，全部为空操作、返回原 ctx，不影响对话。
type Tracer interface {
	StartRoot(ctx context.Context, name string, tags map[string]any) (context.Context, SpanRef)
	StartChild(ctx context.Context, parent SpanRef, name string, tags map[string]any) (context.Context, SpanRef)
}

// noopTracer 默认实现：不做任何观测。
type noopTracer struct{}

type noopSpan struct{}

func (noopSpan) Finish(context.Context)                  {}
func (noopSpan) SetTags(context.Context, map[string]any) {}
func (noopSpan) TraceID() string                         { return "" }

func (noopTracer) StartRoot(ctx context.Context, _ string, _ map[string]any) (context.Context, SpanRef) {
	return ctx, noopSpan{}
}

func (noopTracer) StartChild(ctx context.Context, _ SpanRef, _ string, _ map[string]any) (context.Context, SpanRef) {
	return ctx, noopSpan{}
}
