// Package reqscope 提供请求/工作单元级记忆化原语（对标 laravel/go Once / OnceFor）。
//
// 在挂载了 Middleware() 或 With(ctx) 的请求上下文中：
//   - 同一工作单元内对同一键只计算一次，并发子协程等待首次结果；
//   - 单个等待方 ctx 取消只让该等待方退出，不打断正在为其他协程计算的首个调用；
//   - 计算发生 panic 时自动遗忘脏条目并重抛，不让后续调用永久卡死；
//   - 内置调用链与跨协程等待环检测，重入死锁立即 panic 指出原因；
//   - 若 ctx 未挂载工作单元（如纯函数单测传 context.Background()），安全退化为直接调用 fn。
package reqscope

import (
	"context"
	"sync"

	"github.com/gin-gonic/gin"
)

type (
	unitKey      struct{}
	computingKey struct{}
)

type onceID struct{ _ byte }

type onceKey[K comparable] struct {
	id  *onceID
	key K
}

type computing struct {
	memo   *memo
	parent *computing
}

type memo struct {
	done      chan struct{}
	value     any
	err       error
	forgotten bool
}

type unit struct {
	mu     sync.Mutex
	values map[any]*memo
	waits  map[*memo]map[*memo]int
}

// With 为 ctx 挂载一个新的请求级记忆化工作单元（若已挂载则原样返回）。
func With(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Value(unitKey{}).(*unit); ok {
		return ctx
	}
	return context.WithValue(ctx, unitKey{}, &unit{})
}

// Middleware 为每个 Gin HTTP 请求注入独立的记忆化工作单元。
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(With(c.Request.Context()))
		c.Next()
	}
}

// Once 包装无参函数，使其在单个请求工作单元内最多成功计算一次。
func Once[T any](fn func(ctx context.Context) (T, error)) func(ctx context.Context) (T, error) {
	id := new(onceID)
	return func(ctx context.Context) (T, error) {
		if ctx == nil {
			ctx = context.Background()
		}
		if _, ok := ctx.Value(unitKey{}).(*unit); !ok {
			return fn(ctx)
		}
		val, err := runOnce(ctx, id, func(c context.Context) (any, error) {
			return fn(c)
		})
		out, _ := val.(T)
		return out, err
	}
}

// OnceFor 包装按键查询函数，使其在单个请求工作单元内对每个 key 最多成功计算一次。
func OnceFor[K comparable, T any](fn func(ctx context.Context, key K) (T, error)) func(ctx context.Context, key K) (T, error) {
	id := new(onceID)
	return func(ctx context.Context, key K) (T, error) {
		if ctx == nil {
			ctx = context.Background()
		}
		if _, ok := ctx.Value(unitKey{}).(*unit); !ok {
			return fn(ctx, key)
		}
		val, err := runOnce(ctx, onceKey[K]{id: id, key: key}, func(c context.Context) (any, error) {
			return fn(c, key)
		})
		out, _ := val.(T)
		return out, err
	}
}

func runOnce(ctx context.Context, key any, compute func(context.Context) (any, error)) (any, error) {
	u := ctx.Value(unitKey{}).(*unit)
	chain, _ := ctx.Value(computingKey{}).(*computing)

	for {
		u.mu.Lock()
		m, found := u.values[key]
		switch {
		case !found:
			m = &memo{done: make(chan struct{})}
			if u.values == nil {
				u.values = make(map[any]*memo)
			}
			u.values[key] = m
		case !isDone(m) && u.hasCycle(m, chain):
			u.mu.Unlock()
			panic("reqscope: Once/OnceFor 在计算同一键期间重入自身（直接或间接环依赖），已拦截永久死锁")
		default:
			u.addWait(chain, m, 1)
		}
		u.mu.Unlock()

		if !found {
			u.execute(ctx, chain, key, m, compute)
			if err := ctx.Err(); err != nil && m.forgotten {
				return nil, err
			}
			return m.value, m.err
		}

		select {
		case <-m.done:
			u.mu.Lock()
			u.addWait(chain, m, -1)
			forgotten := m.forgotten
			u.mu.Unlock()
			if forgotten {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				continue
			}
			return m.value, m.err
		case <-ctx.Done():
			u.mu.Lock()
			u.addWait(chain, m, -1)
			u.mu.Unlock()
			return nil, ctx.Err()
		}
	}
}

func (u *unit) execute(
	callerCtx context.Context,
	chain *computing,
	key any,
	m *memo,
	compute func(context.Context) (any, error),
) {
	finished := false
	defer func() {
		if !finished {
			u.mu.Lock()
			m.forgotten = true
			if u.values[key] == m {
				delete(u.values, key)
			}
			close(m.done)
			u.mu.Unlock()
		}
	}()

	execCtx := context.WithValue(context.WithoutCancel(callerCtx), computingKey{}, &computing{
		memo:   m,
		parent: chain,
	})
	val, err := compute(execCtx)

	u.mu.Lock()
	m.value = val
	m.err = err
	finished = true
	close(m.done)
	u.mu.Unlock()
}

func isDone(m *memo) bool {
	select {
	case <-m.done:
		return true
	default:
		return false
	}
}

func (u *unit) addWait(chain *computing, target *memo, delta int) {
	if chain == nil {
		return
	}
	if u.waits == nil {
		u.waits = make(map[*memo]map[*memo]int)
	}
	edges := u.waits[chain.memo]
	if edges == nil {
		edges = make(map[*memo]int)
		u.waits[chain.memo] = edges
	}
	edges[target] += delta
	if edges[target] <= 0 {
		delete(edges, target)
	}
}

func (u *unit) hasCycle(target *memo, chain *computing) bool {
	if chain == nil {
		return false
	}
	sources := make(map[*memo]bool)
	for cur := chain; cur != nil; cur = cur.parent {
		if cur.memo == target {
			return true
		}
		sources[cur.memo] = true
	}
	visited := make(map[*memo]bool)
	var dfs func(*memo) bool
	dfs = func(cur *memo) bool {
		if sources[cur] {
			return true
		}
		if visited[cur] {
			return false
		}
		visited[cur] = true
		for next, cnt := range u.waits[cur] {
			if cnt > 0 && dfs(next) {
				return true
			}
		}
		return false
	}
	return dfs(target)
}
