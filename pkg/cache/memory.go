package cache

import (
	"context"
	"slices"
	"sync"
	"time"

	"go_wp/pkg/clock"

	"github.com/redis/go-redis/v9"
)

type cleanupHook interface {
	Cleanup(func())
}

type memEntry struct {
	data      []byte
	expiresAt time.Time
}

type memoryStore struct {
	mu    sync.RWMutex
	items map[string]memEntry

	// clockCtx 承载可注入时钟，让过期判定可被测试确定性推进。
	clockCtx context.Context
}

func newMemoryStore() *memoryStore {
	return newMemoryStoreAt(context.Background())
}

func newMemoryStoreAt(ctx context.Context) *memoryStore {
	if ctx == nil {
		ctx = context.Background()
	}
	return &memoryStore{items: make(map[string]memEntry), clockCtx: ctx}
}

func (m *memoryStore) now() time.Time {
	return clock.Now(m.clockCtx)
}

// UseMemory 在测试中启用纯内存缓存替身，并在测试结束时自动还原。
//
// 接收任何带 Cleanup(func()) 的测试句柄（如 *testing.T），生产包不引入 testing 依赖。
func UseMemory(tb cleanupHook) {
	UseMemoryAt(tb, context.Background())
}

// UseMemoryAt 与 UseMemory 相同，但注入可测时钟（clock.WithFixed / clock.NewFake）。
func UseMemoryAt(tb cleanupHook, ctx context.Context) {
	store := newMemoryStoreAt(ctx)
	providerMu.Lock()
	prev := memOverride
	memOverride = store
	providerMu.Unlock()
	if tb != nil {
		tb.Cleanup(func() {
			providerMu.Lock()
			memOverride = prev
			providerMu.Unlock()
		})
	}
}

func (m *memoryStore) set(key string, payload []byte, ttl time.Duration) {
	var exp time.Time
	if ttl > 0 {
		exp = m.now().Add(ttl)
	}
	m.mu.Lock()
	m.items[key] = memEntry{data: slices.Clone(payload), expiresAt: exp}
	m.mu.Unlock()
}

func (m *memoryStore) setKeepTTLIfExists(key string, payload []byte) bool {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.items[key]
	if !ok {
		return false
	}
	if !cur.expiresAt.IsZero() && !now.Before(cur.expiresAt) {
		delete(m.items, key)
		return false
	}
	cur.data = slices.Clone(payload)
	m.items[key] = cur
	return true
}

func (m *memoryStore) get(key string) ([]byte, error) {
	now := m.now()
	m.mu.RLock()
	cur, ok := m.items[key]
	m.mu.RUnlock()
	if !ok {
		return nil, redis.Nil
	}
	if !cur.expiresAt.IsZero() && !now.Before(cur.expiresAt) {
		m.mu.Lock()
		if latest, still := m.items[key]; still && !latest.expiresAt.IsZero() && !now.Before(latest.expiresAt) {
			delete(m.items, key)
		}
		m.mu.Unlock()
		return nil, redis.Nil
	}
	return slices.Clone(cur.data), nil
}

func (m *memoryStore) ttl(key string) time.Duration {
	now := m.now()
	m.mu.RLock()
	cur, ok := m.items[key]
	m.mu.RUnlock()
	if !ok {
		return -2 * time.Second
	}
	if cur.expiresAt.IsZero() {
		return -1 * time.Second
	}
	rem := cur.expiresAt.Sub(now)
	if rem <= 0 {
		return -2 * time.Second
	}
	return rem
}

func (m *memoryStore) del(keys ...string) {
	m.mu.Lock()
	for _, k := range keys {
		delete(m.items, k)
	}
	m.mu.Unlock()
}

func (m *memoryStore) mget(keys ...string) [][]byte {
	out := make([][]byte, len(keys))
	for i, k := range keys {
		if b, err := m.get(k); err == nil {
			out[i] = b
		}
	}
	return out
}
