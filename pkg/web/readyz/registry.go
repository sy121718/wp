package readyz

// readyz 汇总各模块「待收敛回执」的观测结果，只读，不影响就绪判定本身。

import (
	"context"
	"sync"
	"time"

	"go_wp/pkg/logger"
)

// Backlog 是模块侧提供的待收敛回执观测口。
type Backlog interface {
	PendingReceiptBacklog(ctx context.Context) (pending int64, oldestAge time.Duration, lastConvergeAt time.Time, err error)
}

// Registry 收集各模块的观测口，按名字产出快照。
type Registry struct {
	mu      sync.Mutex
	sources map[string]Backlog
}

func NewRegistry() *Registry { return &Registry{sources: map[string]Backlog{}} }

// Register 登记一个模块的观测口；同名后注册者覆盖先注册者。
func (r *Registry) Register(name string, src Backlog) {
	if r == nil || src == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sources == nil {
		r.sources = map[string]Backlog{}
	}
	r.sources[name] = src
}

// Snapshot 汇总当前观测结果；单个来源失败只标记该来源不可观测。
func (r *Registry) Snapshot(ctx context.Context) map[string]any {
	if r == nil {
		return map[string]any{}
	}
	r.mu.Lock()
	sources := make(map[string]Backlog, len(r.sources))
	for name, src := range r.sources {
		sources[name] = src
	}
	r.mu.Unlock()

	out := make(map[string]any, len(sources))
	for name, src := range sources {
		entry := map[string]any{"observed": false}
		pending, oldestAge, lastConvergeAt, err := src.PendingReceiptBacklog(ctx)
		if err != nil {
			logger.Scene("readyz").With("source", name).With("err", err).
				Warn("待收敛回执观测失败（/readyz 只标记该来源不可观测，不影响就绪判定）")
			out[name] = entry
			continue
		}
		entry["observed"] = true
		entry["pending"] = pending
		entry["oldestAgeSeconds"] = int64(oldestAge / time.Second)
		if lastConvergeAt.IsZero() {
			entry["lastConvergeAt"] = nil
		} else {
			entry["lastConvergeAt"] = lastConvergeAt.Format(time.RFC3339)
		}
		out[name] = entry
	}
	return out
}
