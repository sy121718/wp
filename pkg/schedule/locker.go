package schedule

import (
	"context"
	"hash/fnv"
	"sync"
	"time"

	"go_wp/pkg/logger"

	"gorm.io/gorm"
)

const advisoryUnlockTimeout = 5 * time.Second

// Locker 是「多实例同一任务不重复执行」的互斥原语。
//
// 生产用 PostgreSQL advisory lock：锁随连接断开自动释放，进程崩溃不会留下需要人工清理的死锁；
// 单机测试可注入 MemoryLocker，不依赖数据库也能验证调度语义。
type Locker interface {
	// WithLock 尝试获取 key 的互斥锁；拿到时同步执行 fn 并返回 acquired=true。
	// 拿不到锁立即返回 acquired=false（不排队等待，避免实例间互相拖慢）。
	WithLock(ctx context.Context, key int64, fn func(context.Context) error) (acquired bool, err error)
}

// AdvisoryKey 把任务名映射成 advisory lock 的 bigint 键。
//
// 加 "schedule:" 前缀是为了和页面/发布模块的 advisory 键空间分开（同一个 pg 实例里可能共用）。
func AdvisoryKey(taskName string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte("schedule:" + taskName))
	return int64(h.Sum64())
}

type pgLocker struct {
	db *gorm.DB
}

// NewPostgresLocker 用 PostgreSQL 会话级 advisory lock 做跨实例互斥。
func NewPostgresLocker(db *gorm.DB) Locker {
	return &pgLocker{db: db}
}

func (l *pgLocker) WithLock(ctx context.Context, key int64, fn func(context.Context) error) (bool, error) {
	if l.db == nil {
		return false, errNoDatabase
	}
	acquired := false
	err := l.db.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		if err := conn.Raw(`SELECT pg_try_advisory_lock(?)`, key).Row().Scan(&acquired); err != nil {
			return err
		}
		if !acquired {
			return nil
		}
		// 同一连接的会话级锁：必须在本连接上释放，否则锁会跟着连接一直挂着。
		// 释放时脱离原 ctx 的取消信号并设独立短超时，避免任务超时/停机取消导致解锁失败而泄漏锁。
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), advisoryUnlockTimeout)
			defer cancel()
			var unlocked bool
			unlockErr := conn.WithContext(unlockCtx).Raw(`SELECT pg_advisory_unlock(?)`, key).Scan(&unlocked).Error
			if unlockErr != nil || !unlocked {
				logger.Scene("schedule").
					WithFields(map[string]any{"lock_key": key, "unlocked": unlocked}).
					Error(unlockErr, "释放 PostgreSQL advisory lock 失败")
			}
		}()
		return fn(ctx)
	})
	return acquired, err
}

// MemoryLocker 是单机/测试替身：进程内按 key 互斥，拿不到立即返回 false。
type MemoryLocker struct {
	mu   sync.Mutex
	held map[int64]bool
}

// NewMemoryLocker 创建内存互斥锁。
func NewMemoryLocker() *MemoryLocker {
	return &MemoryLocker{held: make(map[int64]bool)}
}

func (l *MemoryLocker) WithLock(ctx context.Context, key int64, fn func(context.Context) error) (bool, error) {
	l.mu.Lock()
	if l.held[key] {
		l.mu.Unlock()
		return false, nil
	}
	l.held[key] = true
	l.mu.Unlock()

	defer func() {
		l.mu.Lock()
		delete(l.held, key)
		l.mu.Unlock()
	}()
	return true, fn(ctx)
}
