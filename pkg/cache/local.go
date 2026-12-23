package cache

import (
	"context"
	"errors"
	"hash/maphash"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go_wp/pkg/clock"
)

// RevalidateErrorPolicy 决定后台刷新失败时如何处理已过新鲜期的旧值。
type RevalidateErrorPolicy int

const (
	// DropOnError 后台刷新失败时丢弃已过 stale 窗口的旧值（默认）。
	DropOnError RevalidateErrorPolicy = iota
	// KeepOnError 后台刷新失败时给旧值续一小段新鲜期，避免上游抖动打空缓存。
	KeepOnError
)

// LocalOptions 是 LocalCache 的构造参数。
type LocalOptions[K comparable, V any] struct {
	Capacity              int                   // 主缓存总容量（必填，>0；按分片数均分，每片至少 1）
	Shards                int                   // 分片数（<=1 为单分片；>1 向上取 2 的幂）
	TTL                   time.Duration         // 新鲜期（<=0 表示永不过期）
	Stale                 time.Duration         // SWR 宽限期（>0 时过期后立返旧值并后台刷新）
	Jitter                time.Duration         // TTL 随机抖动上限 [0, Jitter)
	MissingCapacity       int                   // 独立负缓存池总容量（>0 启用）
	MissingTTL            time.Duration         // 负缓存 TTL（<=0 回退为 min(TTL, 30s)，TTL<=0 则 30s）
	RevalidateErrorPolicy RevalidateErrorPolicy // 后台刷新失败策略
	RevalidateTimeout     time.Duration         // 回源超时上限（<=0 默认 30s）
	CleanupInterval       time.Duration         // 后台 Janitor 周期（<=0 不启后台协程）
	CopyOnRead            func(V) V             // 读出时深拷贝钩子
	CopyOnWrite           func(V) V             // 写入时深拷贝钩子
	OnEviction            func(key K, val V)    // 淘汰回调（在释放分片锁之后调用）
}

// LocalStats 是 LocalCache 的运行计数快照。
type LocalStats struct {
	Hits               int64
	Misses             int64
	StaleHits          int64
	NegativeHits       int64
	Evictions          int64
	Revalidations      int64
	RevalidationErrors int64
	Len                int
	MissingLen         int
}

const (
	defaultMissingTTL = 30 * time.Second
	minKeepAliveFresh = time.Second
)

type localEntry[V any] struct {
	val        V     // 泛型值字段置首，确保指针型 V 在头部并保留双 int64 对齐。
	freshUntil int64 // 纳秒；0 表示永不过期
	staleUntil int64 // 纳秒；0 表示没有 stale 宽限期
}

// expired 判定条目是否已彻底过期（超出 stale 窗口）。
func (e localEntry[V]) expired(nowNano int64) bool {
	if e.staleUntil > 0 {
		return nowNano >= e.staleUntil
	}
	if e.freshUntil > 0 {
		return nowNano >= e.freshUntil
	}
	return false
}

type missingEntry struct {
	expiresAt int64 // 纳秒
}

type localShard[K comparable, V any] struct {
	mu      sync.Mutex
	items   *sieveStore[K, localEntry[V]]
	missing *sieveStore[K, missingEntry] // 未启用负缓存时为 nil
}

// lookupKind 是单次持锁查找的结果分类。
type lookupKind int

const (
	lookupFresh lookupKind = iota
	lookupStale
	lookupNegative
	lookupMiss
)

type keyCall[V any] struct {
	done chan struct{}
	val  V
	err  error
}

// LocalCache 是进程内分片热缓存：SIEVE 淘汰 + 独立负缓存 + SWR + 深拷贝钩子。
//
// 边界（AGENTS.md 不变量 3 的同款判据）：只用于可重建的进程内热点读加速。
// 登录 Session、限流计数、分布式锁等跨实例共享状态仍归 Redis 共享缓存。
type LocalCache[K comparable, V any] struct {
	opts            LocalOptions[K, V]
	seed            maphash.Seed
	shards          []*localShard[K, V]
	shardMask       uint64
	revalidateTO    time.Duration
	missingDisabled bool

	// clockCtx 承载可注入时钟。用原子指针存放，让 Janitor 协程与读路径都能无锁取用。
	clockCtx atomic.Pointer[context.Context]

	groupMu       sync.Mutex
	inflight      map[K]*keyCall[V]
	batchInflight map[uint64]struct{}
	loadWG        sync.WaitGroup

	stopCh    chan struct{}
	janitorWG sync.WaitGroup
	closeOnce sync.Once

	hits               atomic.Int64
	misses             atomic.Int64
	staleHits          atomic.Int64
	negativeHits       atomic.Int64
	evictions          atomic.Int64
	revalidations      atomic.Int64
	revalidationErrors atomic.Int64
}

// NewLocalCache 构造进程内热缓存。
//
// 容量按分片均分（perShard = max(1, ceil(Capacity/shards))），不把总容量原样赋给每片。
func NewLocalCache[K comparable, V any](opts LocalOptions[K, V]) *LocalCache[K, V] {
	if opts.Capacity < 1 {
		opts.Capacity = 1
	}
	shards := normalizeShards(opts.Shards)
	perShard := (opts.Capacity + shards - 1) / shards
	if perShard < 1 {
		perShard = 1
	}

	c := &LocalCache[K, V]{
		opts:          opts,
		seed:          maphash.MakeSeed(),
		shards:        make([]*localShard[K, V], shards),
		shardMask:     uint64(shards - 1),
		revalidateTO:  opts.RevalidateTimeout,
		inflight:      make(map[K]*keyCall[V]),
		batchInflight: make(map[uint64]struct{}),
		stopCh:        make(chan struct{}),
	}
	if c.revalidateTO <= 0 {
		c.revalidateTO = 30 * time.Second
	}
	bg := context.Background()
	c.clockCtx.Store(&bg)

	missingPerShard := 0
	if opts.MissingCapacity > 0 {
		missingPerShard = (opts.MissingCapacity + shards - 1) / shards
		if missingPerShard < 1 {
			missingPerShard = 1
		}
	} else {
		c.missingDisabled = true
	}

	for i := range c.shards {
		shard := &localShard[K, V]{items: newSieveStore[K, localEntry[V]](perShard)}
		if !c.missingDisabled {
			shard.missing = newSieveStore[K, missingEntry](missingPerShard)
		}
		c.shards[i] = shard
	}

	if opts.CleanupInterval > 0 {
		c.startJanitor(opts.CleanupInterval)
	}
	return c
}

// UseClock 注入可测时钟并返回自身以便链式调用。
//
// 指针替换本身是原子操作，但在并发使用后再切换时钟会让同一批条目混用两套时间基准，
// 因此约定仅在缓存共享给其他 goroutine 之前调用。
func (c *LocalCache[K, V]) UseClock(ctx context.Context) *LocalCache[K, V] {
	if ctx == nil {
		ctx = context.Background()
	}
	c.clockCtx.Store(&ctx)
	return c
}

// clockContext 取当前时钟上下文（未注入时为空上下文，clock.Now 回退系统时间）。
func (c *LocalCache[K, V]) clockContext() context.Context {
	if p := c.clockCtx.Load(); p != nil {
		return *p
	}
	return context.Background()
}

func normalizeShards(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func (c *LocalCache[K, V]) shardOf(key K) *localShard[K, V] {
	h := maphash.Comparable(c.seed, key)
	return c.shards[h&c.shardMask]
}

func (c *LocalCache[K, V]) now() int64 {
	return clock.Now(c.clockContext()).UnixNano()
}

// Get 读取主缓存，命中新鲜值或 stale 值都返回 (v, true)。
func (c *LocalCache[K, V]) Get(key K) (V, bool) {
	var zero V
	kind, val, _ := c.lookup(key, c.now())
	switch kind {
	case lookupFresh:
		c.hits.Add(1)
		return c.copyOnRead(val), true
	case lookupStale:
		c.staleHits.Add(1)
		return c.copyOnRead(val), true
	case lookupNegative:
		c.negativeHits.Add(1)
		return zero, false
	default:
		c.misses.Add(1)
		return zero, false
	}
}

// lookup 在一次持锁内同时查主缓存与负缓存，负缓存与主缓存共用同一把分片锁。
//
// 命中路径必须走 get 而不是 peek：get 会置 visited，SIEVE 才拿得到真实热度。
// 若命中只 peek，visited 永远是插入时的 false，淘汰退化成 FIFO，被反复访问的
// 热点会在下一次写入时被最先踢掉。过期节点被标 visited 后再 delete，无副作用。
// 只看不动的路径（Len / MissingLen / sweep / keepAlive）继续用 peek，不制造假热度。
func (c *LocalCache[K, V]) lookup(key K, nowNano int64) (lookupKind, V, bool) {
	var zero V
	shard := c.shardOf(key)

	shard.mu.Lock()
	defer shard.mu.Unlock()

	if e, ok := shard.items.get(key); ok {
		if e.freshUntil == 0 || nowNano < e.freshUntil {
			return lookupFresh, e.val, true
		}
		if e.staleUntil > 0 && nowNano < e.staleUntil {
			return lookupStale, e.val, true
		}
		shard.items.delete(key)
		return lookupMiss, zero, false
	}

	if shard.missing != nil {
		if m, ok := shard.missing.get(key); ok {
			if nowNano < m.expiresAt {
				return lookupNegative, zero, true
			}
			shard.missing.delete(key)
		}
	}
	return lookupMiss, zero, false
}

// Set 以默认 TTL 写入。
func (c *LocalCache[K, V]) Set(key K, val V) {
	c.SetWithTTL(key, val, c.opts.TTL)
}

// SetWithTTL 写入主缓存并顺手清掉同键负缓存；ttl<=0 表示永不过期。
func (c *LocalCache[K, V]) SetWithTTL(key K, val V, ttl time.Duration) {
	stored := c.copyOnWrite(val)
	freshUntil, staleUntil := c.window(ttl)

	shard := c.shardOf(key)
	shard.mu.Lock()
	evicted, evictedKey, evictedVal := shard.items.set(key, localEntry[V]{
		val:        stored,
		freshUntil: freshUntil,
		staleUntil: staleUntil,
	})
	if shard.missing != nil {
		shard.missing.delete(key)
	}
	shard.mu.Unlock()

	if evicted {
		c.evictions.Add(1)
		c.notifyEviction(evictedKey, evictedVal.val)
	}
}

// window 计算 freshUntil / staleUntil（纳秒），并施加 TTL 抖动。
func (c *LocalCache[K, V]) window(ttl time.Duration) (int64, int64) {
	if ttl <= 0 {
		return 0, 0
	}
	base := c.now()
	freshUntil := base + int64(addTTLJitter(ttl, c.opts.Jitter))
	var staleUntil int64
	if c.opts.Stale > 0 {
		staleUntil = freshUntil + int64(c.opts.Stale)
	}
	return freshUntil, staleUntil
}

// SetMissing 以默认负缓存 TTL 记录「不存在」。
func (c *LocalCache[K, V]) SetMissing(key K) {
	c.SetMissingWithTTL(key, 0)
}

// SetMissingWithTTL 记录负缓存；未启用负缓存时静默 no-op。
func (c *LocalCache[K, V]) SetMissingWithTTL(key K, ttl time.Duration) {
	if c.missingDisabled {
		return
	}
	if ttl <= 0 {
		ttl = c.defaultMissingTTL()
	}
	shard := c.shardOf(key)
	shard.mu.Lock()
	if shard.missing != nil {
		shard.missing.set(key, missingEntry{expiresAt: c.now() + int64(ttl)})
	}
	shard.items.delete(key)
	shard.mu.Unlock()
}

func (c *LocalCache[K, V]) defaultMissingTTL() time.Duration {
	if c.opts.MissingTTL > 0 {
		return c.opts.MissingTTL
	}
	if c.opts.TTL > 0 && c.opts.TTL < defaultMissingTTL {
		return c.opts.TTL
	}
	return defaultMissingTTL
}

// Delete 删除主缓存与负缓存中的指定键。
func (c *LocalCache[K, V]) Delete(keys ...K) {
	for _, key := range keys {
		shard := c.shardOf(key)
		shard.mu.Lock()
		shard.items.delete(key)
		if shard.missing != nil {
			shard.missing.delete(key)
		}
		shard.mu.Unlock()
	}
}

// Clear 清空全部主缓存与负缓存条目。
func (c *LocalCache[K, V]) Clear() {
	for _, shard := range c.shards {
		shard.mu.Lock()
		shard.items.clear()
		if shard.missing != nil {
			shard.missing.clear()
		}
		shard.mu.Unlock()
	}
}

// Len 返回主缓存条目数。
func (c *LocalCache[K, V]) Len() int {
	total := 0
	for _, shard := range c.shards {
		shard.mu.Lock()
		total += shard.items.len()
		shard.mu.Unlock()
	}
	return total
}

// MissingLen 返回负缓存条目数。
func (c *LocalCache[K, V]) MissingLen() int {
	total := 0
	for _, shard := range c.shards {
		shard.mu.Lock()
		if shard.missing != nil {
			total += shard.missing.len()
		}
		shard.mu.Unlock()
	}
	return total
}

// Stats 返回计数快照（Len/MissingLen 逐分片统计）。
func (c *LocalCache[K, V]) Stats() LocalStats {
	return LocalStats{
		Hits:               c.hits.Load(),
		Misses:             c.misses.Load(),
		StaleHits:          c.staleHits.Load(),
		NegativeHits:       c.negativeHits.Load(),
		Evictions:          c.evictions.Load(),
		Revalidations:      c.revalidations.Load(),
		RevalidationErrors: c.revalidationErrors.Load(),
		Len:                c.Len(),
		MissingLen:         c.MissingLen(),
	}
}

// Remember 先查缓存；未命中时按 key 合并并发回源，stale 期立返旧值并后台刷新。
func (c *LocalCache[K, V]) Remember(ctx context.Context, key K, loader func(context.Context) (V, error)) (V, error) {
	var zero V

	kind, val, _ := c.lookup(key, c.now())
	switch kind {
	case lookupFresh:
		c.hits.Add(1)
		return c.copyOnRead(val), nil
	case lookupNegative:
		c.negativeHits.Add(1)
		return zero, ErrNotFound
	case lookupStale:
		c.staleHits.Add(1)
		c.revalidateAsync(ctx, key, loader)
		return c.copyOnRead(val), nil
	}

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	call, owner := c.claimCall(key)
	if !owner {
		// 同键已有回源在跑：等待它的结果，但不受首个调用方取消的连坐。
		return c.await(ctx, call)
	}

	// 拿到回源权后再复查一次缓存：上面那次 lookup 与本行之间，前一个回源可能已经
	// 完成并写入。不复查的话，冷启动并发下晚到的调用方会拿着「过期未命中」再打一次
	// 后端，防击穿在最需要它的场景恰好失效（Promise 语义要求「查缓存」与「登记回源权」
	// 之间不留窗口）。
	switch kind, val, _ := c.lookup(key, c.now()); kind {
	case lookupFresh:
		c.hits.Add(1)
		call.val = val
		c.release(key, call)
		return c.copyOnRead(val), nil
	case lookupNegative:
		c.negativeHits.Add(1)
		call.err = ErrNotFound
		c.release(key, call)
		return zero, ErrNotFound
	}

	c.loadWG.Add(1)
	go func() {
		defer c.loadWG.Done()
		defer c.release(key, call)
		defer func() {
			if r := recover(); r != nil {
				call.err = errors.New("cache loader panic")
			}
		}()

		loadCtx, cancel := c.loadContext(ctx)
		defer cancel()

		loaded, err := loader(loadCtx)
		switch {
		case err == nil:
			c.Set(key, loaded)
			call.val = loaded
		case errors.Is(err, ErrNotFound):
			c.SetMissing(key)
			call.err = ErrNotFound
		default:
			call.err = err
		}
	}()

	return c.await(ctx, call)
}

// claimCall 领取同键回源权；owner=false 表示已有在跑的回源，返回它供等待。
func (c *LocalCache[K, V]) claimCall(key K) (*keyCall[V], bool) {
	c.groupMu.Lock()
	defer c.groupMu.Unlock()
	if call, ok := c.inflight[key]; ok {
		return call, false
	}
	call := &keyCall[V]{done: make(chan struct{})}
	c.inflight[key] = call
	return call, true
}

// release 摘除回源登记并唤醒全部等待方。
func (c *LocalCache[K, V]) release(key K, call *keyCall[V]) {
	c.groupMu.Lock()
	delete(c.inflight, key)
	c.groupMu.Unlock()
	close(call.done)
}

// await 等待回源结果；每个等待方各自应用 CopyOnRead 拿独立副本。
func (c *LocalCache[K, V]) await(ctx context.Context, call *keyCall[V]) (V, error) {
	var zero V
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-call.done:
		if call.err != nil {
			return zero, call.err
		}
		return c.copyOnRead(call.val), nil
	}
}

// loadContext 构造回源上下文：脱离调用方取消信号 + 超时上限（调用方负责 cancel）。
func (c *LocalCache[K, V]) loadContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), c.revalidateTO)
}

// revalidateAsync 触发同键去重的后台刷新，当前调用立即返回旧值。
func (c *LocalCache[K, V]) revalidateAsync(ctx context.Context, key K, loader func(context.Context) (V, error)) {
	call, owner := c.claimCall(key)
	if !owner {
		return
	}
	c.loadWG.Add(1)
	go func() {
		defer c.loadWG.Done()
		defer c.release(key, call)
		defer func() {
			if r := recover(); r != nil {
				call.err = errors.New("cache loader panic")
			}
		}()

		loadCtx, cancel := c.loadContext(ctx)
		defer cancel()

		loaded, err := loader(loadCtx)
		switch {
		case err == nil:
			c.Set(key, loaded)
			c.revalidations.Add(1)
			call.val = loaded
		case errors.Is(err, ErrNotFound):
			c.SetMissing(key)
			c.revalidations.Add(1)
			call.err = ErrNotFound
		default:
			c.revalidationErrors.Add(1)
			if c.opts.RevalidateErrorPolicy == KeepOnError {
				c.keepAlive(key)
			} else {
				c.Delete(key)
			}
			call.err = err
		}
	}()
}

// keepAlive 给旧值续一小段新鲜期：min(ttl, stale) 与 1s 取大。
func (c *LocalCache[K, V]) keepAlive(key K) {
	extend := c.opts.TTL
	if c.opts.Stale > 0 && (extend <= 0 || c.opts.Stale < extend) {
		extend = c.opts.Stale
	}
	if extend < minKeepAliveFresh {
		extend = minKeepAliveFresh
	}

	shard := c.shardOf(key)
	shard.mu.Lock()
	if e, ok := shard.items.peek(key); ok {
		e.freshUntil = c.now() + int64(extend)
		shard.items.set(key, e)
	}
	shard.mu.Unlock()
}

// GetMany 批量读取：先批量查主缓存与负缓存，只对真正未命中的差集调一次 batchLoader。
func (c *LocalCache[K, V]) GetMany(
	ctx context.Context,
	keys []K,
	batchLoader func(context.Context, []K) (map[K]V, error),
) (map[K]V, error) {
	out := make(map[K]V, len(keys))
	missing := make([]K, 0, len(keys))
	staleKeys := make([]K, 0, len(keys))
	seen := make(map[K]struct{}, len(keys))

	for _, key := range keys {
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}

		kind, val, _ := c.lookup(key, c.now())
		switch kind {
		case lookupFresh:
			c.hits.Add(1)
			out[key] = val
		case lookupStale:
			c.staleHits.Add(1)
			out[key] = val
			staleKeys = append(staleKeys, key)
		case lookupNegative:
			c.negativeHits.Add(1)
		default:
			c.misses.Add(1)
			missing = append(missing, key)
		}
	}

	if len(staleKeys) > 0 {
		c.refreshBatchAsync(ctx, staleKeys, batchLoader)
	}

	if len(missing) == 0 {
		return c.copyMap(out), nil
	}

	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.revalidateTO)
	defer cancel()

	loaded, err := batchLoader(loadCtx, missing)
	if err != nil {
		return nil, err
	}

	missingSet := make(map[K]struct{}, len(missing))
	for _, key := range missing {
		missingSet[key] = struct{}{}
	}
	for key, val := range loaded {
		c.Set(key, val)
		out[key] = val
		delete(missingSet, key)
	}
	for key := range missingSet {
		c.SetMissing(key)
	}
	return c.copyMap(out), nil
}

// refreshBatchAsync 对 stale 命中的键触发一次异步批量刷新（按签名去重）。
func (c *LocalCache[K, V]) refreshBatchAsync(
	ctx context.Context,
	keys []K,
	batchLoader func(context.Context, []K) (map[K]V, error),
) {
	sig := c.batchSignature(keys)

	c.groupMu.Lock()
	if _, running := c.batchInflight[sig]; running {
		c.groupMu.Unlock()
		return
	}
	c.batchInflight[sig] = struct{}{}
	c.groupMu.Unlock()

	batch := slices.Clone(keys)
	c.loadWG.Add(1)
	go func() {
		defer c.loadWG.Done()
		defer func() {
			c.groupMu.Lock()
			delete(c.batchInflight, sig)
			c.groupMu.Unlock()
		}()
		defer func() {
			if r := recover(); r != nil {
				c.revalidationErrors.Add(1)
			}
		}()

		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.revalidateTO)
		defer cancel()

		loaded, err := batchLoader(loadCtx, batch)
		if err != nil {
			c.revalidationErrors.Add(1)
			return
		}
		for key, val := range loaded {
			c.Set(key, val)
		}
		c.revalidations.Add(1)
	}()
}

func (c *LocalCache[K, V]) batchSignature(keys []K) uint64 {
	var sig uint64
	for _, key := range keys {
		sig ^= maphash.Comparable(c.seed, key)
	}
	return sig<<8 ^ uint64(len(keys))
}

func (c *LocalCache[K, V]) copyOnRead(val V) V {
	if c.opts.CopyOnRead == nil {
		return val
	}
	return c.opts.CopyOnRead(val)
}

func (c *LocalCache[K, V]) copyOnWrite(val V) V {
	if c.opts.CopyOnWrite == nil {
		return val
	}
	return c.opts.CopyOnWrite(val)
}

func (c *LocalCache[K, V]) copyMap(in map[K]V) map[K]V {
	if c.opts.CopyOnRead == nil {
		return in
	}
	for key, val := range in {
		in[key] = c.opts.CopyOnRead(val)
	}
	return in
}

// notifyEviction 在释放分片锁之后才回调节外代码，避免持锁调用业务逻辑。
func (c *LocalCache[K, V]) notifyEviction(key K, val V) {
	if c.opts.OnEviction == nil {
		return
	}
	c.opts.OnEviction(key, val)
}

func (c *LocalCache[K, V]) startJanitor(interval time.Duration) {
	c.janitorWG.Add(1)
	go func() {
		defer c.janitorWG.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				c.sweep(c.now())
			}
		}
	}()
}

// sweep 清理两个池里已彻底过期的条目。
func (c *LocalCache[K, V]) sweep(nowNano int64) {
	for _, shard := range c.shards {
		shard.mu.Lock()
		shard.items.deleteExpired(nowNano, func(e localEntry[V], now int64) bool {
			return e.expired(now)
		})
		if shard.missing != nil {
			shard.missing.deleteExpired(nowNano, func(m missingEntry, now int64) bool {
				return now >= m.expiresAt
			})
		}
		shard.mu.Unlock()
	}
}

// Close 幂等关闭：停掉 Janitor 并等后台协程全部退出。
func (c *LocalCache[K, V]) Close() error {
	c.closeOnce.Do(func() {
		close(c.stopCh)
		c.janitorWG.Wait()
		c.loadWG.Wait()
	})
	return nil
}
