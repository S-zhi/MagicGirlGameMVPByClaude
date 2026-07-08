package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"

	"magic-girl-game/src/agent/component/history"
	"magic-girl-game/src/agent/component/trace"
)

// TurnLoop 单 Agent 的多轮对话实例（Factory 的产物），封装 eino adk.TurnLoop：
// SendMessage 入待处理缓存 → DealMessage 结算缓存 → GenInput 组装上下文 →
// Agent 执行 → OnAgentEvents 消费事件 → 历史落地 + 链路记录 → idle 等待下一轮。
//
// 生命周期：NewTurnLoop 构造 → Start 启动 → SendMessage/DealMessage 驱动若干轮
// → Stop → Wait。暂不支持抢占；历史与链路均为内存存储。
type TurnLoop struct {
	cfg  AgentConfig
	loop *adk.TurnLoop[*Input, *schema.Message]

	hist  history.Store
	trail *trace.Log

	tracer   Tracer
	rootSpan SpanRef         // 整实例一棵 trace 的根 span（Start 开、Stop 收）
	rootCtx  context.Context // 携带根 span 的 ctx，供每轮派生子 span
	stopOnce sync.Once

	mu          sync.Mutex
	pending     *trace.Turn // 当前轮的链路记录（GenInput 开轮，OnAgentEvents 收轮）
	pendingSpan SpanRef     // 当前轮的观测子 span（与 pending 配对）
	inbox       *inbox      // 待处理消息缓存（SendMessage 写入，DealMessage 消费）
	started     bool
}

// inbox 待处理消息缓存：同一时刻只属于一个发送方。
type inbox struct {
	from     Brief
	contents []string
}

// 编译期断言：*TurnLoop 满足 Character。
var _ Character = (*TurnLoop)(nil)

// ID Agent 唯一标识。
func (l *TurnLoop) ID() string { return l.cfg.ID }

// Name Agent 展示名。
func (l *TurnLoop) Name() string { return l.cfg.Name }

// Brief 供上层编排转发消息时附带的自我简介。
func (l *TurnLoop) Brief() Brief {
	return Brief{ID: l.cfg.ID, Name: l.cfg.Name, Info: l.cfg.Brief}
}

// Config 返回创建时的配置（上层编排读取 Extra 透传字段用）。
func (l *TurnLoop) Config() AgentConfig { return l.cfg }

// Start 启动对话循环（异步）。重复调用无效果。
// 同时为本实例开启一棵观测 trace 的根 span，之后每一轮都挂在其下。
func (l *TurnLoop) Start(ctx context.Context) {
	l.mu.Lock()
	if l.started {
		l.mu.Unlock()
		return
	}
	l.started = true
	l.mu.Unlock()

	l.rootCtx, l.rootSpan = l.tracer.StartRoot(ctx, "turnloop:"+l.cfg.ID, map[string]any{
		"agent_id":   l.cfg.ID,
		"agent_name": l.cfg.Name,
		"model":      l.cfg.Model,
	})
	go l.loop.Run(ctx)
}

// RootTraceID 本实例观测 trace 的 ID（未接入观测时为空串）。用于在看板检索
// 「这一个 TurnLoop 的全部轮次」。
func (l *TurnLoop) RootTraceID() string {
	if l.rootSpan == nil {
		return ""
	}
	return l.rootSpan.TraceID()
}

// SendMessage 发：本 Agent 主动把 content 投递进目标 Character 的待处理缓存。
// 只是「送到」，本 Agent（及目标）都不会因此产生回复；目标需在 DealMessage
// 时才真正处理。实现 Character 接口。DealMessage 产出回复后也用它把回复回送。
// ctx 透传给收信侧，保证投递在调用方 trace 上下文内、链路不断裂。
func (l *TurnLoop) SendMessage(ctx context.Context, to Character, content string) {
	to.receiveMessage(ctx, l.Brief(), content)
}

// SendMessageHistory 发：本 Agent 主动把 content 直接写入目标 Character 的历史，
// 默认不触发目标回复（用于告知 / 铺垫上下文）。实现 Character 接口。
func (l *TurnLoop) SendMessageHistory(ctx context.Context, to Character, content string) {
	to.receiveHistory(ctx, l.Brief(), content)
}

// receiveMessage 收：把来自 from 的一条消息投递进本 Agent 的待处理缓存（记录
// 发送方与内容），不触发模型调用；由后续的 DealMessage 统一结算。
// 同一发送方连续投递多条会被汇总在一起，一轮处理。
// ctx 由发送侧透传而来，预留供收信侧记录 trace（当前仅入缓存，暂未使用）。
//
// ⚠️ 风险：待处理缓存同一时刻只接受一个发送方。若缓存中已有其他角色
// （from.ID 不一致）的未处理消息，本函数会直接 panic——上层编排必须保证
// 先调用 DealMessage 清空缓存，再切换对话对象。
func (l *TurnLoop) receiveMessage(_ context.Context, from Brief, content string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inbox != nil && l.inbox.from.ID != from.ID {
		panic(fmt.Sprintf(
			"turnloop %s: 待处理缓存已有 %q(%s) 的消息，拒绝接收 %q(%s)——请先 DealMessage 再切换发送方",
			l.cfg.ID, l.inbox.from.Name, l.inbox.from.ID, from.Name, from.ID,
		))
	}
	if l.inbox == nil {
		l.inbox = &inbox{from: from}
	}
	l.inbox.contents = append(l.inbox.contents, content)
}

// receiveHistory 收：把来自 from 的一条消息直接写入历史（下轮发言可见），
// 不触发模型调用、不进入待处理缓存。ctx 预留供收信侧记录 trace。
func (l *TurnLoop) receiveHistory(_ context.Context, from Brief, content string) {
	l.hist.Append(schema.UserMessage(formatIncoming(from, content)))
}

// Pending 待处理缓存快照：发送方与已积压的消息（无缓存时返回零值）。
func (l *TurnLoop) Pending() (Brief, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inbox == nil {
		return Brief{}, nil
	}
	out := make([]string, len(l.inbox.contents))
	copy(out, l.inbox.contents)
	return l.inbox.from, out
}

// DealMessage 结算待处理缓存：把同一发送方的全部消息汇总成一轮输入驱动
// 模型调用，并把回复以「历史」形式回送到发送方角色上——sender 非 nil 时通过
// sender.SendMessageHistory 写入对方（Person → 收件箱；TurnLoop → 历史）。
// 回复只作为对方上下文、不占用其待处理缓存：若发送方是 AI，需显式再
// SendMessage 才会触发其下一轮处理。sender 传 nil 表示无需回送，回复只通过
// 返回值给出。
func (l *TurnLoop) DealMessage(ctx context.Context, sender Character, opts ...DealOption) (Message, error) {
	var o dealOptions
	for _, opt := range opts {
		opt(&o)
	}

	l.mu.Lock()
	if l.inbox == nil {
		l.mu.Unlock()
		return Message{}, fmt.Errorf("turnloop %s: 没有待处理消息", l.cfg.ID)
	}
	from := l.inbox.from
	content := strings.Join(l.inbox.contents, "\n")
	l.inbox = nil
	l.mu.Unlock()

	if sender != nil && sender.ID() != from.ID {
		return Message{}, fmt.Errorf(
			"turnloop %s: 缓存消息来自 %q，与传入的 sender %q 不一致", l.cfg.ID, from.ID, sender.ID(),
		)
	}

	in := Input{From: from, Content: content, Instruction: o.instruction, reply: make(chan turnResult, 1)}
	accepted, _ := l.loop.Push(&in)
	if !accepted {
		return Message{}, fmt.Errorf("turnloop %s: 已停止，拒绝新输入", l.cfg.ID)
	}
	var out Message
	select {
	case r := <-in.reply:
		if r.err != nil {
			return Message{}, r.err
		}
		out = r.msg
	case <-ctx.Done():
		return Message{}, ctx.Err()
	}

	if sender != nil {
		// 回复作为历史回送给发送方角色（写入对方历史 / 收件箱，不占用其待处理
		// 缓存）——发送方若为 AI，需显式再 SendMessage 才会触发其下一轮处理。
		l.SendMessageHistory(ctx, sender, out.Content)
	}
	return out, nil
}

// Receive 接收来自其他参与者的消息：只写入历史（Agent 下轮发言时可见），
// 不触发模型调用，也不进入待处理缓存。上层编排用它实现「谁该知道什么」；
// 反馈对话的记忆隔离（R-21）即「不调用 Receive」。等价于收信侧的
// receiveHistory，供上层无需持有发送方 Character 时直接注入。
func (l *TurnLoop) Receive(ctx context.Context, from Brief, content string) {
	l.receiveHistory(ctx, from, content)
}

// AppendHistory 直接向历史写入一条信息（不触发模型调用）。广播等群发
// 语义由上层编排对多个实例分别调用本函数实现。
//
// Deprecated: 广播函数。下一版本更新后将移除——群发/广播语义将统一收敛到
// 上层编排层实现，本层不再暴露该入口。请勿在新代码中依赖它。
func (l *TurnLoop) AppendHistory(content string) {
	l.hist.Append(schema.UserMessage(content))
}

// History 对话历史快照（内存管理，调试 / 上层观测用）。
func (l *TurnLoop) History() []*schema.Message { return l.hist.Snapshot() }

// Trace 链路记录快照：每轮的耗时、token 用量、事件数、错误。
func (l *TurnLoop) Trace() []trace.Turn { return l.trail.Snapshot() }

// TotalTokens 累计 token 消耗（成本观测）。
func (l *TurnLoop) TotalTokens() (prompt, completion, total int) {
	return l.trail.TotalTokens()
}

// Stop 停止循环（在轮次边界退出，不打断进行中的模型调用），并收尾观测根 span。
func (l *TurnLoop) Stop() {
	l.loop.Stop()
	l.stopOnce.Do(func() {
		if l.rootSpan != nil {
			l.rootSpan.Finish(l.rootFinishCtx())
		}
	})
}

func (l *TurnLoop) rootFinishCtx() context.Context {
	if l.rootCtx != nil {
		return l.rootCtx
	}
	return context.Background()
}

// Wait 阻塞至循环完全退出，返回退出原因（nil = 干净退出）与未处理的输入。
// 只能在 Start 之后调用。
func (l *TurnLoop) Wait() (error, []*Input) {
	st := l.loop.Wait()
	return st.ExitReason, st.UnhandledItems
}

// ---------------------------------------------------------------- 内部装配

func formatIncoming(from Brief, content string) string {
	if from.Info != "" {
		return fmt.Sprintf("【%s（%s）对你说】%s", from.Name, from.Info, content)
	}
	return fmt.Sprintf("【%s对你说】%s", from.Name, content)
}

func preview(s string) string {
	const max1 = 60
	rs := []rune(s)
	if len(rs) <= max1 {
		return s
	}
	return string(rs[:max1]) + "…"
}

// buildLoop 用已构造好的 ChatModelAgent 装配 adk.TurnLoop 的四件套回调。
func (l *TurnLoop) buildLoop(chatAgent adk.Agent) {
	l.loop = adk.NewTurnLoop(adk.TurnLoopConfig[*Input, *schema.Message]{
		// 开轮：消费全部积压输入，历史 + 新输入 + 临时指令 组装成模型输入
		GenInput: func(ctx context.Context, _ *adk.TurnLoop[*Input, *schema.Message], items []*Input) (*adk.GenInputResult[*Input, *schema.Message], error) {
			t := &trace.Turn{Seq: l.trail.NextSeq(), AgentID: l.cfg.ID, StartAt: time.Now()}

			msgs := l.hist.Snapshot()
			var instructions []string
			for _, it := range items {
				if it.Content != "" {
					um := schema.UserMessage(formatIncoming(it.From, it.Content))
					l.hist.Append(um) // 别人说的话进入长期历史
					msgs = append(msgs, um)
					t.Inputs = append(t.Inputs, preview(it.Content))
				}
				if it.Instruction != "" {
					instructions = append(instructions, it.Instruction)
					t.Inputs = append(t.Inputs, "指令:"+preview(it.Instruction))
				}
			}
			if len(instructions) > 0 { // 临时指令只作用本轮，不入历史
				msgs = append(msgs, schema.UserMessage("【本轮指令】"+strings.Join(instructions, "；")))
			}

			// 本轮开一个挂在根 span 下的子 span；返回的 runCtx 携带该子 span，
			// 使随后由 Eino 全局 handler 生成的模型 span 自动嵌套其下
			// （root → turn → model），从而整实例收敛成一棵 trace。
			runCtx, span := l.tracer.StartChild(ctx, l.rootSpan,
				fmt.Sprintf("turn_%d:%s", t.Seq, l.cfg.ID),
				map[string]any{"agent_id": l.cfg.ID, "seq": t.Seq},
			)

			l.mu.Lock()
			l.pending = t
			l.pendingSpan = span
			l.mu.Unlock()

			return &adk.GenInputResult[*Input, *schema.Message]{
				RunCtx:   runCtx, // 派生自 GenInput 的 ctx，保留取消语义
				Input:    &adk.TypedAgentInput[*schema.Message]{Messages: msgs},
				Consumed: items,
			}, nil
		},

		// Agent 固定：单实例单人格，构造期已就绪
		PrepareAgent: func(context.Context, *adk.TurnLoop[*Input, *schema.Message], []*Input) (adk.Agent, error) {
			return chatAgent, nil
		},

		// 收轮：消费事件流 → 提取回复 → 历史落地 + 链路记录 + 回执分发
		OnAgentEvents: func(ctx context.Context, tc *adk.TurnContext[*Input, *schema.Message], events *adk.AsyncIterator[*adk.AgentEvent]) error {
			var (
				reply   *schema.Message
				turnErr error
				nEvents int
			)
			for {
				ev, ok := events.Next()
				if !ok {
					break
				}
				nEvents++
				if ev.Err != nil {
					turnErr = ev.Err
					continue
				}
				if mo := ev.Output; mo != nil && mo.MessageOutput != nil && mo.MessageOutput.Role == schema.Assistant {
					m := mo.MessageOutput.Message
					if mo.MessageOutput.IsStreaming { // EnableStreaming=false，防御性兜底
						if full, cErr := concatStream(mo.MessageOutput.MessageStream); cErr == nil {
							m = full
						}
					}
					if m != nil {
						reply = m
					}
				}
			}

			// 链路记录收轮
			l.mu.Lock()
			t := l.pending
			span := l.pendingSpan
			l.pending = nil
			l.pendingSpan = nil
			l.mu.Unlock()
			if t == nil {
				t = &trace.Turn{Seq: l.trail.NextSeq(), AgentID: l.cfg.ID}
			}
			t.EndAt = time.Now()
			t.Latency = t.EndAt.Sub(t.StartAt)
			t.Events = nEvents
			if turnErr != nil {
				t.Err = turnErr.Error()
			}

			var out Message
			if reply != nil {
				out = Message{SpeakerID: l.cfg.ID, SpeakerName: l.cfg.Name, Content: reply.Content}
				t.Reply = preview(reply.Content)
				if u := tokenUsage(reply); u != nil {
					t.PromptTokens = u.PromptTokens
					t.CompletionTokens = u.CompletionTokens
					t.TotalTokens = u.TotalTokens
				}
				l.hist.Append(schema.AssistantMessage(reply.Content, nil)) // 自己的发言进入长期历史
			} else if turnErr == nil {
				turnErr = fmt.Errorf("turnloop %s: 本轮未产出回复", l.cfg.ID)
				t.Err = turnErr.Error()
			}
			l.trail.Add(*t)

			// 收尾本轮观测子 span：补齐语义标签后结束（模型 span 已在其下）
			if span != nil {
				span.SetTags(ctx, map[string]any{
					"latency_ms":        t.Latency.Milliseconds(),
					"prompt_tokens":     t.PromptTokens,
					"completion_tokens": t.CompletionTokens,
					"total_tokens":      t.TotalTokens,
					"reply":             t.Reply,
					"error":             t.Err,
				})
				span.Finish(ctx)
			}

			// 回执：同步 Ask 的等待方 + 异步 OnReply 回调
			for _, it := range tc.Consumed {
				if it.reply != nil {
					it.reply <- turnResult{msg: out, err: turnErr}
				}
			}
			if turnErr == nil && l.cfg.OnReply != nil {
				l.cfg.OnReply(out)
			}
			return nil // 模型层错误不终止循环，通过回执与链路上报
		},
	})
}

func concatStream(sr *schema.StreamReader[*schema.Message]) (*schema.Message, error) {
	if sr == nil {
		return nil, fmt.Errorf("空消息流")
	}
	defer sr.Close()
	var chunks []*schema.Message
	for {
		m, err := sr.Recv()
		if err != nil {
			break
		}
		chunks = append(chunks, m)
	}
	if len(chunks) == 0 {
		return nil, fmt.Errorf("消息流为空")
	}
	return schema.ConcatMessages(chunks)
}

func tokenUsage(m *schema.Message) *schema.TokenUsage {
	if m.ResponseMeta == nil {
		return nil
	}
	return m.ResponseMeta.Usage
}
