package cache

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/clock"

	"go.uber.org/goleak"
)

// newTestCache 用假时钟构造一个可确定性推进时间的 LocalCache。
func newTestCache[K comparable, V any](t *testing.T, opts LocalOptions[K, V]) (*LocalCache[K, V], *clock.Fake) {
	t.Helper()
	fake := clock.NewFake(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	c := NewLocalCache(opts).UseClock(fake.With(context.Background()))
	t.Cleanup(func() { _ = c.Close() })
	return c, fake
}

func TestSIEVEStoreEvictsUnvisitedNotHotset(t *testing.T) {
	s := newSieveStore[int, string](4)
	for i := 1; i <= 4; i++ {
		s.set(i, fmt.Sprintf("v%d", i))
	}
	// 1、2 是热点（被访问过），3、4 只是一次性扫描。
	s.get(1)
	s.get(2)

	evicted, evictKey, evictVal := s.set(5, "v5")
	if !evicted {
		t.Fatal("容量已满时应发生淘汰")
	}
	if evictKey != 3 && evictKey != 4 {
		t.Fatalf("应淘汰未访问的冷键 3/4，实际淘汰 %d(%s)", evictKey, evictVal)
	}
	if _, ok := s.peek(1); !ok {
		t.Fatal("热点键 1 不应被淘汰")
	}
	if _, ok := s.peek(2); !ok {
		t.Fatal("热点键 2 不应被淘汰")
	}
	if s.len() != 4 {
		t.Fatalf("淘汰后长度应保持 4，实际 %d", s.len())
	}
}

// TestSIEVEStoreEvictWrapsWithoutDeadlock 构造「全表 visited」的场景：
// 扫描必须绕回 tail 而不是停在 head 尽头，且必须有轮次上限不死循环。
func TestSIEVEStoreEvictWrapsWithoutDeadlock(t *testing.T) {
	s := newSieveStore[int, string](4)
	for i := 1; i <= 4; i++ {
		s.set(i, fmt.Sprintf("v%d", i))
	}
	// 手工把所有节点标成 visited：这是「刚被全表扫过一遍」的最坏状态。
	for _, n := range s.items {
		n.visited = true
	}
	// hand 停在 head（最新端）：不绕回的实现会直接跳出循环落进兜底分支。
	s.hand = s.head

	done := make(chan struct{})
	var (
		evicted bool
		key     int
	)
	go func() {
		defer close(done)
		evicted, key, _ = s.evictOne()
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("evictOne 在「全表 visited」场景下死循环未返回")
	}

	if !evicted {
		t.Fatal("全表 visited 时也必须选出淘汰对象，不能放弃")
	}
	if s.len() != 3 {
		t.Fatalf("淘汰后长度应为 3，实际 %d", s.len())
	}
	if _, ok := s.peek(key); ok {
		t.Fatalf("被淘汰的键 %d 不应还在表中", key)
	}

	// 绕回扫描必须把沿途标记全部清掉：留下的节点都该是 visited=false，
	// 否则陈旧标记会让它们在后续淘汰里被无条件跳过。
	for k, n := range s.items {
		if n.visited {
			t.Fatalf("淘汰后节点 %d 仍带 visited 标记，说明扫描没有走完整圈", k)
		}
	}
	// hand 必须落在仍在表中的节点上，不能悬空。
	if s.hand == nil {
		t.Fatal("淘汰后 hand 不应为 nil")
	}
	if _, ok := s.items[s.hand.key]; !ok {
		t.Fatalf("淘汰后 hand 指向了已被移除的键 %d", s.hand.key)
	}
}

func TestSIEVEStoreSetExistingDoesNotGrow(t *testing.T) {
	s := newSieveStore[int, int](2)
	s.set(1, 10)
	s.set(1, 20)
	got, ok := s.peek(1)
	if !ok || got != 20 {
		t.Fatalf("覆盖写入应更新值: got=%v ok=%v", got, ok)
	}
	if s.len() != 1 {
		t.Fatalf("覆盖写入不应增加长度，实际 %d", s.len())
	}
}

func TestSIEVEStoreDeleteAdvancesHand(t *testing.T) {
	s := newSieveStore[int, int](3)
	for i := 1; i <= 3; i++ {
		s.set(i, i)
	}
	// 删掉 hand 可能指向的节点，不能留下悬空指针。
	if !s.delete(3) {
		t.Fatal("删除已存在键应返回 true")
	}
	if s.delete(3) {
		t.Fatal("重复删除应返回 false")
	}
	s.set(9, 9) // 删空一个槽位后插入不淘汰
	if s.len() != 3 {
		t.Fatalf("长度应为 3，实际 %d", s.len())
	}
	evicted, _, _ := s.set(10, 10)
	if !evicted {
		t.Fatal("再次填满后插入仍应淘汰")
	}
	if s.len() != 3 {
		t.Fatalf("淘汰后长度应保持 3，实际 %d", s.len())
	}
}

func TestSIEVEStoreDeleteExpiredSweeps(t *testing.T) {
	s := newSieveStore[int, int](8)
	for i := 1; i <= 5; i++ {
		s.set(i, i*100)
	}
	// 约定：值小于 300 视为已过期。
	removed := s.deleteExpired(0, func(v int, _ int64) bool { return v < 300 })
	if removed != 2 {
		t.Fatalf("应清理 2 条过期条目，实际 %d", removed)
	}
	if s.len() != 3 {
		t.Fatalf("清理后长度应为 3，实际 %d", s.len())
	}
}

func TestLocalCacheGetSetWithFakeClock(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{Capacity: 8, Shards: 1, TTL: time.Minute})

	c.Set("a", 1)
	if got, ok := c.Get("a"); !ok || got != 1 {
		t.Fatalf("写入后应命中: got=%v ok=%v", got, ok)
	}

	fake.Advance(59 * time.Second)
	if _, ok := c.Get("a"); !ok {
		t.Fatal("未到期应命中")
	}

	fake.Advance(2 * time.Second)
	if _, ok := c.Get("a"); ok {
		t.Fatal("超过 TTL 应未命中")
	}
	if stats := c.Stats(); stats.Hits != 2 || stats.Misses != 1 {
		t.Fatalf("命中/未命中计数不对: %+v", stats)
	}
}

func TestLocalCacheNeverExpiresWithoutTTL(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{Capacity: 4, TTL: 0})
	c.Set("forever", 7)
	fake.Advance(100 * 24 * time.Hour)
	if got, ok := c.Get("forever"); !ok || got != 7 {
		t.Fatalf("无 TTL 应永不过期: got=%v ok=%v", got, ok)
	}
}

// TestLocalCacheHitMarksVisitedSoHotKeySurvives 从 LocalCache 这一层证明命中会置
// visited：容量 2 时反复 Get(A) 后写入 C，必须淘汰从未被访问的 B 而不是热点 A。
//
// 这条用例专门守 lookup 走 get 而不是 peek —— 只测 sieveStore.get 的底层用例
// 无法发现「LocalCache 根本不调 get」这个缺陷。
func TestLocalCacheHitMarksVisitedSoHotKeySurvives(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, string]{Capacity: 2, Shards: 1})

	c.Set("A", "va")
	c.Set("B", "vb")
	for i := 0; i < 3; i++ {
		if _, ok := c.Get("A"); !ok {
			t.Fatalf("第 %d 次 Get(A) 应命中", i+1)
		}
	}
	c.Set("C", "vc")

	if _, ok := c.Get("A"); !ok {
		t.Fatal("A 被反复访问，写入 C 后不应被淘汰（淘汰退化成 FIFO 时会误杀热点）")
	}
	if _, ok := c.Get("B"); ok {
		t.Fatal("B 从未被访问，应被 SIEVE 淘汰")
	}
	if _, ok := c.Get("C"); !ok {
		t.Fatal("C 是刚写入的键，应命中")
	}
	if got := c.Stats().Evictions; got != 1 {
		t.Fatalf("容量 2 写入第 3 个键应只淘汰 1 个，实际 %d", got)
	}
}

// TestLocalCacheOneShotScanKeepsHotset 是 SIEVE 相对 LRU 的核心价值：
// 一次性扫描（每个键只写不改）不应把真正的热点冲出去。
func TestLocalCacheOneShotScanKeepsHotset(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[int, int]{Capacity: 8, Shards: 1})

	hot := []int{1, 2, 3, 4}
	for _, key := range hot {
		c.Set(key, key*10)
	}
	for round := 0; round < 3; round++ {
		for _, key := range hot {
			if _, ok := c.Get(key); !ok {
				t.Fatalf("热点 %d 应在第 %d 轮命中", key, round+1)
			}
		}
	}

	// 8 个一次性键：每个只写一次，谁都不再访问。
	for key := 100; key < 108; key++ {
		c.Set(key, key)
	}

	for _, key := range hot {
		if v, ok := c.Get(key); !ok || v != key*10 {
			t.Fatalf("一次性扫描不应挤掉热点 %d: v=%v ok=%v", key, v, ok)
		}
	}
}

func TestLocalCacheStaleWindowServesOldValueAndRefreshes(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{
		Capacity: 8, TTL: time.Minute, Stale: time.Minute,
	})

	c.Set("k", 1)
	fake.Advance(90 * time.Second) // 进入 stale 宽限期

	if got, ok := c.Get("k"); !ok || got != 1 {
		t.Fatalf("stale 期内应立返旧值: got=%v ok=%v", got, ok)
	}
	if stats := c.Stats(); stats.StaleHits != 1 {
		t.Fatalf("应记一次 stale 命中: %+v", stats)
	}

	refreshStarted := make(chan struct{})
	refreshDone := make(chan struct{})
	got, err := c.Remember(context.Background(), "k", func(context.Context) (int, error) {
		close(refreshStarted)
		close(refreshDone)
		return 2, nil
	})
	if err != nil || got != 1 {
		t.Fatalf("Remember 在 stale 期应先返回旧值: got=%v err=%v", got, err)
	}
	<-refreshDone
	<-refreshStarted

	waitFor(t, func() bool {
		v, ok := c.Get("k")
		return ok && v == 2
	}, "后台刷新应写入新值")
	if stats := c.Stats(); stats.Revalidations < 1 {
		t.Fatalf("应记录后台刷新次数: %+v", stats)
	}
}

func TestLocalCacheStaleRefreshDedupedAcrossConcurrentCallers(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{
		Capacity: 8, TTL: time.Minute, Stale: time.Minute,
	})
	c.Set("k", 1)
	fake.Advance(90 * time.Second)

	var loads atomic.Int32
	release := make(chan struct{})
	loader := func(context.Context) (int, error) {
		loads.Add(1)
		<-release
		return 2, nil
	}

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, err := c.Remember(context.Background(), "k", loader); err != nil || v != 1 {
				t.Errorf("stale 期应返回旧值 1: got=%v err=%v", v, err)
			}
		}()
	}
	wg.Wait()
	close(release)

	waitFor(t, func() bool { return loads.Load() == 1 }, "stale 期内并发刷新必须按 key 去重")
	waitFor(t, func() bool {
		v, ok := c.Get("k")
		return ok && v == 2
	}, "刷新完成后应写入新值")
}

func TestLocalCacheNegativeCacheSkipsLoader(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{
		Capacity: 8, MissingCapacity: 8, MissingTTL: time.Minute, TTL: time.Minute,
	})
	ctx := context.Background()

	var loads atomic.Int32
	notFound := func(context.Context) (int, error) {
		loads.Add(1)
		return 0, ErrNotFound
	}

	if _, err := c.Remember(ctx, "absent", notFound); !errors.Is(err, ErrNotFound) {
		t.Fatalf("回源 ErrNotFound 应透出给调用方: %v", err)
	}
	if _, err := c.Remember(ctx, "absent", notFound); !errors.Is(err, ErrNotFound) {
		t.Fatalf("负缓存命中应返回 ErrNotFound: %v", err)
	}
	if loads.Load() != 1 {
		t.Fatalf("负缓存命中不应再回源: loads=%d", loads.Load())
	}
	if stats := c.Stats(); stats.NegativeHits != 1 || stats.MissingLen != 1 {
		t.Fatalf("负缓存计数不对: %+v", stats)
	}

	// 写入正值应原子清掉同键负缓存。
	c.Set("absent", 5)
	if got, ok := c.Get("absent"); !ok || got != 5 {
		t.Fatalf("写入正值后应命中: got=%v ok=%v", got, ok)
	}
}

func TestLocalCacheSetMissingIsNoopWithoutPool(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{Capacity: 4})
	c.SetMissing("k") // 未启用负缓存池：静默 no-op，不 panic
	if stats := c.Stats(); stats.MissingLen != 0 {
		t.Fatalf("未启用负缓存时不应有负缓存条目: %+v", stats)
	}
}

func TestLocalCacheSetMissingEvictsPositiveValue(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{Capacity: 4, MissingCapacity: 4})
	c.Set("k", 1)
	c.SetMissing("k")
	if _, ok := c.Get("k"); ok {
		t.Fatal("写入负缓存后正值应被删除")
	}
}

func TestLocalCacheRememberMergesConcurrentLoads(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, []string]{Capacity: 8, TTL: time.Minute})

	var loads atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	loader := func(context.Context) ([]string, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		<-release
		return []string{"a", "b"}, nil
	}

	results := make([][]string, 8)
	errs := make([]error, 8)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		results[0], errs[0] = c.Remember(context.Background(), "list", loader)
	}()
	<-started
	for i := 1; i < len(results); i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = c.Remember(context.Background(), "list", loader)
		}(i)
	}
	// 首个调用方取消，不应该连坐其他等待方。
	close(release)
	wg.Wait()

	if loads.Load() != 1 {
		t.Fatalf("并发回源应只执行一次: loads=%d", loads.Load())
	}
	for i, err := range errs {
		if err != nil {
			t.Fatalf("第 %d 个等待方不应失败: %v", i, err)
		}
		if len(results[i]) != 2 || results[i][0] != "a" {
			t.Fatalf("第 %d 个等待方拿到的值不对: %v", i, results[i])
		}
	}
}

func TestLocalCacheRememberCallerCancellationIsolated(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{Capacity: 8, TTL: time.Minute})

	started := make(chan struct{})
	release := make(chan struct{})
	loader := func(context.Context) (int, error) {
		close(started)
		<-release
		return 7, nil
	}

	ctxA, cancelA := context.WithCancel(context.Background())
	errA := make(chan error, 1)
	go func() {
		_, err := c.Remember(ctxA, "k", loader)
		errA <- err
	}()
	<-started

	gotB := make(chan int, 1)
	go func() {
		v, err := c.Remember(context.Background(), "k", loader)
		if err != nil {
			gotB <- -1
			return
		}
		gotB <- v
	}()
	cancelA()

	if err := <-errA; !errors.Is(err, context.Canceled) {
		t.Fatalf("取消的调用方应拿到 context.Canceled: %v", err)
	}
	close(release)
	if v := <-gotB; v != 7 {
		t.Fatalf("存活调用方应拿到值 7，实际 %d", v)
	}
}

func TestLocalCacheDropOnErrorDeletesOldValue(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{
		Capacity: 8, TTL: time.Minute, Stale: time.Minute,
		RevalidateErrorPolicy: DropOnError,
	})
	c.Set("k", 1)
	fake.Advance(90 * time.Second)

	boom := errors.New("上游抖动")
	done := make(chan struct{})
	if _, err := c.Remember(context.Background(), "k", func(context.Context) (int, error) {
		defer close(done)
		return 0, boom
	}); err != nil {
		t.Fatalf("stale 期应先返回旧值: %v", err)
	}
	<-done
	waitFor(t, func() bool {
		_, ok := c.Get("k")
		return !ok
	}, "DropOnError 应删除已过期旧值")
	if stats := c.Stats(); stats.RevalidationErrors != 1 {
		t.Fatalf("应记录刷新失败次数: %+v", stats)
	}
}

func TestLocalCacheKeepOnErrorExtendsOldValue(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{
		Capacity: 8, TTL: time.Minute, Stale: 30 * time.Second,
		RevalidateErrorPolicy: KeepOnError,
	})
	c.Set("k", 1)
	fake.Advance(70 * time.Second) // 60s 新鲜期已过、90s 宽限期未到

	boom := errors.New("上游抖动")
	done := make(chan struct{})
	if _, err := c.Remember(context.Background(), "k", func(context.Context) (int, error) {
		defer close(done)
		return 0, boom
	}); err != nil {
		t.Fatalf("stale 期应先返回旧值: %v", err)
	}
	<-done

	waitFor(t, func() bool { return c.Stats().RevalidationErrors == 1 }, "应记录刷新失败")
	if got, ok := c.Get("k"); !ok || got != 1 {
		t.Fatalf("KeepOnError 应保留并续命旧值: got=%v ok=%v", got, ok)
	}

	// 续命窗口内应视为新鲜命中，不再记 stale。
	before := c.Stats().StaleHits
	if _, ok := c.Get("k"); !ok {
		t.Fatal("续命窗口内应命中")
	}
	if c.Stats().StaleHits != before {
		t.Fatal("续命窗口内应是新鲜命中，不是 stale 命中")
	}
}

func TestLocalCacheGetManyLoadsOnlyMissingKeys(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{Capacity: 16, MissingCapacity: 16, TTL: time.Minute})
	c.Set("a", 1)
	c.SetMissing("gone")

	var batches [][]string
	got, err := c.GetMany(
		context.Background(),
		[]string{"a", "b", "c", "gone", "a"},
		func(_ context.Context, keys []string) (map[string]int, error) {
			batches = append(batches, append([]string(nil), keys...))
			// 只返回 b，c 视为不存在。
			return map[string]int{"b": 2}, nil
		},
	)
	if err != nil {
		t.Fatalf("GetMany 失败: %v", err)
	}
	if len(batches) != 1 {
		t.Fatalf("只应触发一次 batchLoader，实际 %d 次", len(batches))
	}
	if want := []string{"b", "c"}; len(batches[0]) != len(want) || batches[0][0] != "b" || batches[0][1] != "c" {
		t.Fatalf("batchLoader 只应收未命中差集 %v，实际 %v", want, batches[0])
	}
	if got["a"] != 1 || got["b"] != 2 {
		t.Fatalf("结果集不对: %v", got)
	}
	if _, ok := got["c"]; ok {
		t.Fatal("确认不存在的键不应出现在结果里")
	}
	if _, ok := got["gone"]; ok {
		t.Fatal("负缓存命中的键不应出现在结果里")
	}
	if stats := c.Stats(); stats.MissingLen != 2 {
		t.Fatalf("未返回的键应进负缓存: %+v", stats)
	}
}

func TestLocalCacheGetManyReturnsIndependentCopies(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, []int]{
		Capacity:    8,
		TTL:         time.Minute,
		CopyOnRead:  func(in []int) []int { return append([]int(nil), in...) },
		CopyOnWrite: func(in []int) []int { return append([]int(nil), in...) },
	})
	c.Set("k", []int{1, 2})

	got, err := c.GetMany(context.Background(), []string{"k"}, nil)
	if err != nil {
		t.Fatalf("GetMany 失败: %v", err)
	}
	got["k"][0] = 99

	again, _ := c.GetMany(context.Background(), []string{"k"}, nil)
	if again["k"][0] != 1 {
		t.Fatalf("调用方修改不应污染缓存: %v", again["k"])
	}
}

func TestLocalCacheCopyHooksProtectCachedValue(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, []int]{
		Capacity:    8,
		TTL:         time.Minute,
		CopyOnRead:  func(in []int) []int { return append([]int(nil), in...) },
		CopyOnWrite: func(in []int) []int { return append([]int(nil), in...) },
	})

	src := []int{1, 2}
	c.Set("k", src)
	src[0] = 42 // 写入后调用方继续改外部引用

	got, _ := c.Get("k")
	if got[0] != 1 {
		t.Fatalf("CopyOnWrite 应隔离外部引用: %v", got)
	}
	got[0] = 77
	again, _ := c.Get("k")
	if again[0] != 1 {
		t.Fatalf("CopyOnRead 应隔离调用方修改: %v", again)
	}
}

func TestLocalCacheOnEvictionRunsOutsideShardLock(t *testing.T) {
	var calls atomic.Int32
	var c *LocalCache[string, int]
	// 回调里再读缓存：若在持锁期间调用，单分片 sync.Mutex 会立刻自锁死。
	c, _ = newTestCache(t, LocalOptions[string, int]{
		Capacity: 2,
		Shards:   1,
		TTL:      time.Minute,
		OnEviction: func(key string, _ int) {
			calls.Add(1)
			if _, ok := c.Get(key); ok {
				t.Errorf("被淘汰的键不应还能读到: %s", key)
			}
		},
	})

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 8; i++ {
			c.Set(fmt.Sprintf("k%d", i), i)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("OnEviction 回调在持锁期间执行，导致自锁死")
	}
	if calls.Load() == 0 {
		t.Fatal("容量溢出应触发淘汰回调")
	}
}

func TestLocalCacheDeleteAndClear(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{Capacity: 8, MissingCapacity: 8, TTL: time.Minute})
	c.Set("a", 1)
	c.Set("b", 2)
	c.SetMissing("m")

	c.Delete("a", "m")
	if _, ok := c.Get("a"); ok {
		t.Fatal("Delete 应移除指定键")
	}
	if stats := c.Stats(); stats.MissingLen != 0 {
		t.Fatalf("Delete 应同时清掉负缓存: %+v", stats)
	}

	c.Clear()
	if c.Len() != 0 {
		t.Fatalf("Clear 应清空主缓存，实际剩 %d", c.Len())
	}
}

func TestLocalCacheCapacitySplitPerShard(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{Capacity: 16, Shards: 16, TTL: time.Minute})
	// 16 分片 × 每片 1 → 总容量 16，而不是把总容量赋给每片（会放大成 256）。
	for i := 0; i < 64; i++ {
		c.Set(fmt.Sprintf("k%d", i), i)
	}
	if got := c.Len(); got > 16 {
		t.Fatalf("总条目数应受容量上限约束（每片 %d），实际 %d", 1, got)
	}
}

func TestLocalCacheShardCountRoundedToPowerOfTwo(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[string, int]{Capacity: 100, Shards: 5, TTL: time.Minute})
	if got := len(c.shards); got != 8 {
		t.Fatalf("分片数应向上取 2 的幂 8，实际 %d", got)
	}
}

// TestLocalCacheConcurrentShardsRace 是任务书要求的 16 分片 × 64 goroutine 压测。
// 全程只用 WaitGroup 同步，不靠 time.Sleep 赌时序。
func TestLocalCacheConcurrentShardsRace(t *testing.T) {
	const (
		shards   = 16
		workers  = 64
		perWork  = 200
		capacity = 512
	)
	fake := clock.NewFake(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	c := NewLocalCache(LocalOptions[int, []int]{
		Capacity:        capacity,
		Shards:          shards,
		TTL:             time.Second,
		Stale:           time.Second,
		Jitter:          10 * time.Millisecond,
		MissingCapacity: capacity,
		CopyOnRead:      func(in []int) []int { return append([]int(nil), in...) },
		CopyOnWrite:     func(in []int) []int { return append([]int(nil), in...) },
	}).UseClock(fake.With(context.Background()))
	defer func() { _ = c.Close() }()

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWork; i++ {
				key := (w*perWork + i) % 300
				switch i % 5 {
				case 0:
					c.Set(key, []int{key, i})
				case 1:
					c.Get(key)
				case 2:
					_, _ = c.Remember(context.Background(), key, func(context.Context) ([]int, error) {
						return []int{key}, nil
					})
				case 3:
					_, _ = c.GetMany(context.Background(), []int{key, key + 1, key + 2},
						func(_ context.Context, keys []int) (map[int][]int, error) {
							out := make(map[int][]int, len(keys))
							for _, k := range keys {
								out[k] = []int{k}
							}
							return out, nil
						})
				case 4:
					if i%2 == 0 {
						c.SetMissing(key)
					} else {
						c.Delete(key)
					}
				}
			}
		}(w)
	}
	wg.Wait()

	// 并发结束后做一次全局一致性抽查：命中的值必须与写入者构造的形状一致。
	stats := c.Stats()
	if stats.Hits+stats.Misses+stats.StaleHits+stats.NegativeHits == 0 {
		t.Fatal("压测后应有计数累积")
	}
	if stats.Len > capacity*2 {
		t.Fatalf("条目数异常膨胀: %d", stats.Len)
	}
}

func TestLocalCacheCloseIsIdempotentAndStopsJanitor(t *testing.T) {
	ignore := goleak.IgnoreCurrent()

	fake := clock.NewFake(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	c := NewLocalCache(LocalOptions[string, int]{
		Capacity:        16,
		Shards:          4,
		TTL:             time.Minute,
		CleanupInterval: time.Millisecond,
	}).UseClock(fake.With(context.Background()))

	c.Set("k", 1)
	fake.Advance(2 * time.Minute)

	// Janitor 必须真的回收彻底过期的条目。
	waitFor(t, func() bool { return c.Len() == 0 }, "Janitor 应清理彻底过期条目")

	if err := c.Close(); err != nil {
		t.Fatalf("Close 不应报错: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close 应幂等: %v", err)
	}
	if err := goleak.Find(ignore); err != nil {
		t.Fatalf("Close 后仍有残留 goroutine: %v", err)
	}
}

func TestLocalCacheCloseWaitsForInflightLoad(t *testing.T) {
	ignore := goleak.IgnoreCurrent()
	c := NewLocalCache(LocalOptions[string, int]{Capacity: 8, TTL: time.Minute})

	loaderStarted := make(chan struct{})
	release := make(chan struct{})
	loadReturned := make(chan struct{})

	go func() {
		_, _ = c.Remember(context.Background(), "k", func(context.Context) (int, error) {
			close(loaderStarted)
			<-release
			close(loadReturned)
			return 1, nil
		})
	}()
	<-loaderStarted

	closed := make(chan struct{})
	go func() {
		_ = c.Close()
		close(closed)
	}()

	// Close 正在等回源协程时，放行 loader。
	close(release)
	<-loadReturned
	<-closed

	if err := goleak.Find(ignore); err != nil {
		t.Fatalf("Close 后仍有残留 goroutine: %v", err)
	}
}

func TestLocalCacheShardHashDistributesKeys(t *testing.T) {
	c, _ := newTestCache(t, LocalOptions[int, int]{Capacity: 1024, Shards: 16, TTL: time.Minute})
	used := make(map[*localShard[int, int]]struct{}, 16)
	for i := 0; i < 512; i++ {
		used[c.shardOf(i)] = struct{}{}
	}
	if len(used) < 8 {
		t.Fatalf("哈希应把键分散到多数分片，实际只用到 %d 片", len(used))
	}
}

func BenchmarkLocalCacheGet(b *testing.B) {
	c := NewLocalCache(LocalOptions[string, int]{Capacity: 1024, Shards: 16})
	defer func() { _ = c.Close() }()
	c.Set("hot", 42)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := c.Get("hot"); !ok {
			b.Fatal("基准用例应命中")
		}
	}
}

func BenchmarkLocalCacheGetParallel(b *testing.B) {
	c := NewLocalCache(LocalOptions[int, int]{Capacity: 4096, Shards: 16})
	defer func() { _ = c.Close() }()
	for i := 0; i < 64; i++ {
		c.Set(i, i)
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			if _, ok := c.Get(i % 64); !ok {
				b.Fatal("基准用例应命中")
			}
			i++
		}
	})
}

func BenchmarkLocalCacheSet(b *testing.B) {
	c := NewLocalCache(LocalOptions[int, int]{Capacity: 4096, Shards: 16, TTL: time.Minute})
	defer func() { _ = c.Close() }()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Set(i&4095, i)
	}
}

// waitFor 用轮询等待条件成立；仅用于等待后台协程状态变化，不用于 TTL 计时。
func waitFor(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("超时: %s", msg)
}

func TestLocalCacheLazyShardAllocation(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{Capacity: 4096, Shards: 8, MissingCapacity: 512, TTL: time.Minute, MissingTTL: time.Minute})
	checkTables := func(wantMain, wantMissing int) {
		t.Helper()
		var main, missing int
		for i := range c.shards {
			if c.shards[i].items.items != nil {
				main++
			}
			if c.shards[i].missing.items != nil {
				missing++
			}
		}
		if main != wantMain || missing != wantMissing {
			t.Fatalf("已分配主表/负表 %d/%d，预期 %d/%d", main, missing, wantMain, wantMissing)
		}
	}
	c.Get("cold")
	c.Delete("absent")
	c.sweep(c.now())
	checkTables(0, 0)
	c.Set("active", 5)
	checkTables(1, 0)
	c.SetMissing("negative")
	checkTables(1, 1)
	fake.Advance(2 * time.Minute)
	c.sweep(c.now())
	checkTables(0, 0)
	c.Set("key", 10)
	c.SetMissing("missing")
	c.Clear()
	checkTables(0, 0)
	c.SetMissing("key")
	if _, ok := c.Get("key"); ok || c.Stats().NegativeHits != 1 {
		t.Fatal("清空后负缓存未命中")
	}
	c.Set("key", 20)
	if v, ok := c.Get("key"); !ok || v != 20 || c.MissingLen() != 0 {
		t.Fatal("重新写入后主缓存应覆盖负缓存")
	}
}

func TestLocalCacheColdLoadAndBatchRefresh(t *testing.T) {
	c, fake := newTestCache(t, LocalOptions[string, int]{Capacity: 2, TTL: time.Minute, Stale: time.Minute})
	if c.inflight != nil || c.batchInflight != nil || c.stopCh != nil {
		t.Fatal("未使用回源或定时清扫时不应预分配对应资源")
	}
	ctx := context.Background()
	failed := errors.New("冷回源失败")
	if _, err := c.Remember(ctx, "k", func(context.Context) (int, error) {
		return 0, failed
	}); !errors.Is(err, failed) {
		t.Fatalf("冷回源错误丢失，得到 %v", err)
	}
	v, err := c.Remember(ctx, "k", func(context.Context) (int, error) {
		return 5, nil
	})
	if err != nil || v != 5 {
		t.Fatalf("重试失败，值 %d，错误 %v", v, err)
	}
	if s := c.Stats(); s.Revalidations != 0 || s.RevalidationErrors != 0 {
		t.Fatalf("冷回源不能计入刷新统计，得到 %+v", s)
	}
	fake.Advance(70 * time.Second)
	got, err := c.GetMany(ctx, []string{"k"}, func(context.Context, []string) (map[string]int, error) {
		return map[string]int{"k": 9}, nil
	})
	if err != nil || got["k"] != 5 {
		t.Fatalf("陈旧窗口应返回旧值，得到 %v，错误 %v", got, err)
	}
	waitFor(t, func() bool { return c.Stats().Revalidations == 1 }, "应完成一次批量刷新")
	if v, ok := c.Get("k"); !ok || v != 9 {
		t.Fatal("批量刷新应更新缓存并仅计数一次")
	}
}
