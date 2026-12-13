package main

import (
	"sync"
	"time"
)

const (
	roleUser      = "user"
	roleAssistant = "assistant"
)

type turn struct {
	Role string
	Text string
	At   time.Time
}

// Memory keeps the last few turns of each user's conversation.
type Memory struct {
	mu    sync.Mutex
	max   int
	ttl   time.Duration
	now   func() time.Time
	byKey map[string][]turn
}

func NewMemory(max int, ttl time.Duration) *Memory {
	return &Memory{max: max, ttl: ttl, now: time.Now, byKey: map[string][]turn{}}
}

func (m *Memory) Add(key, role, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	turns := append(m.byKey[key], turn{Role: role, Text: text, At: m.now()})
	if len(turns) > m.max {
		turns = turns[len(turns)-m.max:]
	}
	m.byKey[key] = turns
}

// History returns the unexpired turns, starting with a user turn as the API needs.
func (m *Memory) History(key string) []turn {
	m.mu.Lock()
	defer m.mu.Unlock()
	turns := m.byKey[key]
	cutoff := m.now().Add(-m.ttl)
	for len(turns) > 0 && (turns[0].At.Before(cutoff) || turns[0].Role != roleUser) {
		turns = turns[1:]
	}
	m.byKey[key] = turns
	return append([]turn(nil), turns...)
}

func (m *Memory) Count(key string) int {
	return len(m.History(key))
}

func (m *Memory) Forget(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.byKey, key)
}
