package agent

import (
	"context"
	"fmt"
	"sync"
)

// Person 真人玩家角色。它没有模型、不产生自动回复；「回答」由真人驱动：
// 通过 SendMessage 主动向 AI 发话，AI 的回复经收信侧落入收件箱供其读取。
// Person 无「待处理缓存 / 历史」之分，两个收信侧都只是记入收件箱。
type Person struct {
	id    string
	name  string
	brief string

	mu        sync.Mutex
	received  []Message
	onReceive func(Message) // 可选：收到消息时的回调（如推给前端）
}

// NewPerson 创建真人角色。
func NewPerson(id, name, brief string) *Person {
	return &Person{id: id, name: name, brief: brief}
}
func (l *Person) Name() string { return l.name }

// ID 唯一标识。
func (p *Person) ID() string { return p.id }

// Brief 自我简介，发消息时随之附带给对方。
func (p *Person) Brief() Brief {
	return Brief{ID: p.id, Name: p.name, Info: p.brief}
}

// SendMessage 主动把 content 发送给目标 Player。默认投递进对方待处理缓存，
// 由上层对该目标调用 DealMessage 才会真正处理并回复；带 WithHistory 选项时
// 直接写入对方历史（不触发回复）。ctx 透传给收信侧。
func (p *Person) SendMessage(ctx context.Context, to Player, content string, opts ...SendOption) {
	dispatchSend(ctx, p.Brief(), to, content, opts)
}

// DealMessage 实现 Player 接口。Person 是真人角色，没有模型、不产生自动回复：
// 收到的消息已实时落入收件箱（Received/OnReceive），「处理并回复」由真人在
// 上层显式 SendMessage 完成。因此这里返回明确错误，防止编排层误把真人当
// AI 驱动。
func (p *Person) DealMessage(_ context.Context, _ Player, _ ...DealOption) (Message, error) {
	return Message{}, fmt.Errorf("person %s: 真人角色不支持 DealMessage，请由真人通过 SendMessage 回复", p.id)
}

// Person 无模型 / 观测，收信侧不使用 ctx（签名对齐 Player 接口即可）。
func (p *Person) receiveMessage(_ context.Context, from Brief, content string) {
	p.record(from, content)
}
func (p *Person) receiveHistory(_ context.Context, from Brief, content string) {
	p.record(from, content)
}

func (p *Person) record(from Brief, content string) {
	msg := Message{SpeakerID: from.ID, SpeakerName: from.Name, Content: content}
	p.mu.Lock()
	p.received = append(p.received, msg)
	cb := p.onReceive
	p.mu.Unlock()
	if cb != nil {
		cb(msg)
	}
}

// Received 返回已收到消息的快照（真人读取 AI 回复用）。
func (p *Person) Received() []Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Message, len(p.received))
	copy(out, p.received)
	return out
}

// LastReceived 返回最近一条收到的消息；无则返回零值 + false。
func (p *Person) LastReceived() (Message, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.received) == 0 {
		return Message{}, false
	}
	return p.received[len(p.received)-1], true
}

// OnReceive 设置收到消息时的回调（可选，用于反应式处理）。
func (p *Person) OnReceive(fn func(Message)) {
	p.mu.Lock()
	p.onReceive = fn
	p.mu.Unlock()
}

// 编译期断言：Person 满足 Player。
var _ Player = (*Person)(nil)
