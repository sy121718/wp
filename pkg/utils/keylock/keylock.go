// Package keylock 对同一进程中的可比较键提供互斥保护。
package keylock

import "sync"

// Group 的零值可用，首次使用后不可复制。
type Group[K comparable] struct {
	mu      sync.Mutex
	entries map[K]*entry
}

type entry struct {
	mu   sync.Mutex
	refs int
}

// Lock 返回仅可调用一次的释放函数。先登记等待者，再离开表锁，
// 确保持有者交接期间同一键不会同时出现两把锁。
func (g *Group[K]) Lock(key K) func() {
	g.mu.Lock()
	if g.entries == nil {
		g.entries = make(map[K]*entry)
	}
	e := g.entries[key]
	if e == nil {
		e = &entry{}
		g.entries[key] = e
	}
	e.refs++
	g.mu.Unlock()
	e.mu.Lock()
	return func() {
		e.mu.Unlock()
		g.mu.Lock()
		e.refs--
		if e.refs == 0 {
			delete(g.entries, key)
		}
		g.mu.Unlock()
	}
}
