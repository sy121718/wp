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

// Observe 采样各来源的待收敛回执观测；模块名、积压计数与错误原文只写日志，
// 不进入匿名响应。单个来源失败不影响就绪判定。
func (r *Registry) Observe(ctx context.Context) {
	if r == nil {
		return
	}
	r.mu.Lock()
	sources := make(map[string]Backlog, len(r.sources))
	for name, src := range r.sources {
		sources[name] = src
	}
	r.mu.Unlock()

	for name, src := range sources {
		pending, oldestAge, lastConvergeAt, err := src.PendingReceiptBacklog(ctx)
		if err != nil {
			logger.Scene("readyz").With("source", name).With("err", err).
				Warn("待收敛回执观测失败（只写日志，不影响就绪判定）")
			continue
		}
		entry := logger.Scene("readyz").With("source", name).With("pending", pending).
			With("oldestAgeSeconds", int64(oldestAge/time.Second))
		if !lastConvergeAt.IsZero() {
			entry = entry.With("lastConvergeAt", lastConvergeAt.Format(time.RFC3339))
		}
		entry.Debug("待收敛回执观测")
	}
}
