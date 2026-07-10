// Package history Agent 对话历史管理。
//
// MVP 为内存实现；Store 接口预留给后续替换为持久化存储（Redis / DB）。
package history

import (
	"sync"

	"github.com/cloudwego/eino/schema"
)

// Store 历史存储接口。
type Store interface {
	Append(msgs ...*schema.Message)
	Snapshot() []*schema.Message
	Len() int
}

// Memory 内存历史存储（并发安全）。
type Memory struct {
	mu   sync.RWMutex
	msgs []*schema.Message
}

// NewMemory 创建内存历史存储。
func NewMemory() *Memory { return &Memory{} }

// Append 追加消息。
func (m *Memory) Append(msgs ...*schema.Message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = append(m.msgs, msgs...)
}

// Snapshot 返回当前历史的副本。
func (m *Memory) Snapshot() []*schema.Message {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*schema.Message, len(m.msgs))
	copy(out, m.msgs)
	return out
}

// Len 当前历史条数。
func (m *Memory) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.msgs)
}
