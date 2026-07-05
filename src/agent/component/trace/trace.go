// Package trace TurnLoop 链路检测：记录每一轮模型调用的完整生命周期
// （耗时、消耗输入、回复、token 用量、事件数、错误）。
//
// MVP 为内存实现，供调试与上层观测（R-18 Director 汇总每回合时可直接读取）。
package trace

import (
	"sync"
	"time"
)

// Turn 一轮 Agent 执行的链路记录。
type Turn struct {
	Seq     int // 轮次序号（从 1 开始）
	AgentID string

	StartAt time.Time
	EndAt   time.Time
	Latency time.Duration

	Inputs []string // 本轮消耗的输入摘要
	Reply  string   // 最终回复内容

	PromptTokens     int
	CompletionTokens int
	TotalTokens      int

	Events int    // 本轮收到的 Agent 事件数
	Err    string // 出错时的错误信息
}

// Log 内存链路日志（并发安全）。
type Log struct {
	mu    sync.RWMutex
	turns []Turn
	seq   int
}

// NewLog 创建链路日志。
func NewLog() *Log { return &Log{} }

// NextSeq 分配下一轮序号。
func (l *Log) NextSeq() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	return l.seq
}

// Add 追加一轮记录。
func (l *Log) Add(t Turn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.turns = append(l.turns, t)
}

// Snapshot 返回全部记录的副本。
func (l *Log) Snapshot() []Turn {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Turn, len(l.turns))
	copy(out, l.turns)
	return out
}

// TotalTokens 累计 token 消耗（成本观测用）。
func (l *Log) TotalTokens() (prompt, completion, total int) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, t := range l.turns {
		prompt += t.PromptTokens
		completion += t.CompletionTokens
		total += t.TotalTokens
	}
	return
}
