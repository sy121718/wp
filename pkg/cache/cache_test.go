package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/clock"

	"github.com/redis/go-redis/v9"
)

func TestSetJSONKeepTTLIfExistsHandlesMissingAndHit(t *testing.T) {
	UseMemory(t)
	ctx := context.Background()

	updated, err := SetJSONKeepTTLIfExists(ctx, "missing:key", map[string]int{"v": 1})
	if err != nil {
		t.Fatalf("键不存在不应报错: %v", err)
	}
	if updated {
		t.Fatal("键不存在时 updated 应为 false")
	}

	if err := SetJSON(ctx, "exist:key", map[string]int{"v": 1}, 5*time.Minute); err != nil {
		t.Fatalf("SetJSON 失败: %v", err)
	}
	updated, err = SetJSONKeepTTLIfExists(ctx, "exist:key", map[string]int{"v": 2})
	if err != nil || !updated {
		t.Fatalf("已存在键刷新应返回 true,nil: updated=%v err=%v", updated, err)
	}
	got, err := GetJSON[map[string]int](ctx, "exist:key")
	if err != nil || got["v"] != 2 {
		t.Fatalf("刷新后读取值异常: got=%v err=%v", got, err)
	}
	rem, err := TTL(ctx, "exist:key")
	if err != nil || rem <= 0 {
		t.Fatalf("KeepTTL 应保留正剩余时间: rem=%v err=%v", rem, err)
	}
}

func TestRememberJSONIsolatesCallerCancellationAndClonesValues(t *testing.T) {
	UseMemory(t)

	var loads atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})

	loader := func(_ context.Context) ([]string, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		<-release
		return []string{"a", "b"}, nil
	}

	ctxA, cancelA := context.WithCancel(context.Background())
	errChA := make(chan error, 1)
	go func() {
		_, err := RememberJSON(ctxA, "shared:list", time.Minute, 0, loader)
		errChA <- err
	}()

	<-started

	var (
		wg   sync.WaitGroup
		gotB []string
		errB error
		gotC []string
		errC error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		gotB, errB = RememberJSON(context.Background(), "shared:list", time.Minute, 0, loader)
	}()
	go func() {
		defer wg.Done()
		gotC, errC = RememberJSON(context.Background(), "shared:list", time.Minute, 0, loader)
	}()

	// 首个调用方取消，不应连坐等待中的正常调用方 B/C。
	cancelA()
	if err := <-errChA; !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消调用方应拿到 context.Canceled, got=%v", err)
	}

	close(release)
	wg.Wait()

	if errB != nil || errC != nil {
		t.Fatalf("存活调用方不应被连坐取消: errB=%v errC=%v", errB, errC)
	}
	// 不断言回源次数：singleflight 只合并「时间上重叠」的 flight，flight 刚结束的瞬间
	// 另一个刚好读完缓存未命中的调用方会合法地再开一次。本用例要守的契约是
	// 「取消不连坐」与「各调用方拿到独立副本」，次数断言会随调度抖动而误报。
	if loads.Load() < 1 {
		t.Fatal("loader 应至少被调用一次")
	}

	// 修改 B 的切片不应污染 C 或后续读取。
	gotB[0] = "mutated"
	if gotC[0] != "a" {
		t.Fatalf("并发调用方共享了同一底层数组: gotC=%v", gotC)
	}
	fresh, err := GetJSON[[]string](context.Background(), "shared:list")
	if err != nil || fresh[0] != "a" {
		t.Fatalf("缓存内数据被调用方污染: fresh=%v err=%v", fresh, err)
	}
}

func TestMemoryStoreHonoursInjectedClock(t *testing.T) {
	base := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	UseMemoryAt(t, fake.With(context.Background()))
	ctx := context.Background()

	if err := SetJSON(ctx, "clock:key", map[string]int{"v": 1}, time.Minute); err != nil {
		t.Fatalf("SetJSON 失败: %v", err)
	}
	if _, err := GetJSON[map[string]int](ctx, "clock:key"); err != nil {
		t.Fatalf("未到期应命中: %v", err)
	}

	fake.Advance(30 * time.Second)
	rem, err := TTL(ctx, "clock:key")
	if err != nil {
		t.Fatalf("TTL 读取失败: %v", err)
	}
	if rem != 30*time.Second {
		t.Fatalf("TTL 应随注入时钟推进剩 30s，实际 %v", rem)
	}

	fake.Advance(31 * time.Second)
	if _, err := GetJSON[map[string]int](ctx, "clock:key"); !errors.Is(err, redis.Nil) {
		t.Fatalf("超过 TTL 应未命中，实际 err=%v", err)
	}
}

func TestRememberJSONWithMissingCachesNotFound(t *testing.T) {
	UseMemory(t)
	ctx := context.Background()

	var loads atomic.Int32
	loader := func(context.Context) (map[string]int, error) {
		loads.Add(1)
		return nil, ErrNotFound
	}

	got, ok, err := RememberJSONWithMissing(ctx, "absent:key", time.Minute, time.Minute, 0, loader)
	if err != nil {
		t.Fatalf("确认不存在不应报错: %v", err)
	}
	if ok || got != nil {
		t.Fatalf("确认不存在应返回 (zero,false): ok=%v got=%v", ok, got)
	}

	got, ok, err = RememberJSONWithMissing(ctx, "absent:key", time.Minute, time.Minute, 0, loader)
	if err != nil || ok || got != nil {
		t.Fatalf("负缓存命中应返回 (zero,false,nil): ok=%v got=%v err=%v", ok, got, err)
	}
	if loads.Load() != 1 {
		t.Fatalf("负缓存命中不应再回源: loads=%d", loads.Load())
	}
}

func TestRememberJSONWithMissingReturnsValueAndPropagatesErrors(t *testing.T) {
	UseMemory(t)
	ctx := context.Background()

	got, ok, err := RememberJSONWithMissing(ctx, "hit:key", time.Minute, time.Minute, 0,
		func(context.Context) (map[string]int, error) { return map[string]int{"v": 3}, nil })
	if err != nil || !ok || got["v"] != 3 {
		t.Fatalf("首次回源应返回值: ok=%v got=%v err=%v", ok, got, err)
	}

	boom := errors.New("db 挂掉")
	got, ok, err = RememberJSONWithMissing(ctx, "err:key", time.Minute, time.Minute, 0,
		func(context.Context) (map[string]int, error) { return nil, boom })
	if !errors.Is(err, boom) || ok || got != nil {
		t.Fatalf("普通错误应透出且不写缓存: ok=%v got=%v err=%v", ok, got, err)
	}
	if _, err := getRawBytes(ctx, "err:key"); !errors.Is(err, redis.Nil) {
		t.Fatalf("普通错误不应写缓存，实际 err=%v", err)
	}
}

func TestRememberStaleJSONServesFreshThenRefreshes(t *testing.T) {
	base := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	UseMemoryAt(t, fake.With(context.Background()))
	ctx := fake.With(context.Background())

	var loads atomic.Int32
	loader := func(context.Context) (map[string]int, error) {
		n := loads.Add(1)
		return map[string]int{"gen": int(n)}, nil
	}

	first, err := RememberStaleJSON(ctx, "swr:key", time.Minute, time.Minute, 0, false, loader)
	if err != nil || first["gen"] != 1 {
		t.Fatalf("首次回源应返回第 1 代: got=%v err=%v", first, err)
	}

	fake.Advance(30 * time.Second)
	fresh, err := RememberStaleJSON(ctx, "swr:key", time.Minute, time.Minute, 0, false, loader)
	if err != nil || fresh["gen"] != 1 {
		t.Fatalf("新鲜期内应直接命中: got=%v err=%v", fresh, err)
	}
	if loads.Load() != 1 {
		t.Fatalf("新鲜期内不应回源: loads=%d", loads.Load())
	}

	fake.Advance(40 * time.Second) // 过了 60s 新鲜期，仍在 120s 物理窗口内
	stale, err := RememberStaleJSON(ctx, "swr:key", time.Minute, time.Minute, 0, false, loader)
	if err != nil || stale["gen"] != 1 {
		t.Fatalf("stale 期应先返回旧值: got=%v err=%v", stale, err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && loads.Load() < 2 {
		time.Sleep(time.Millisecond)
	}
	if loads.Load() < 2 {
		t.Fatalf("stale 命中应触发后台刷新: loads=%d", loads.Load())
	}
}

func TestRememberStaleJSONKeepOnErrorRetainsEnvelope(t *testing.T) {
	UseMemory(t)
	ctx := context.Background()

	if _, err := RememberStaleJSON(ctx, "keep:key", time.Minute, time.Minute, 0, false,
		func(context.Context) (int, error) { return 42, nil }); err != nil {
		t.Fatalf("首次回源失败: %v", err)
	}

	// 直接把信封改成已过新鲜期，模拟进入 stale 窗口。
	mem := currentMemoryStore()
	if mem == nil {
		t.Fatal("应处于内存替身模式")
	}
	env, err := readStaleEnvelope(ctx, "keep:key")
	if err != nil {
		t.Fatalf("读取信封失败: %v", err)
	}
	env.FreshUntil = clock.Now(ctx).Add(-time.Second).UnixNano()
	if serr := writeStaleEnvelope(ctx, "keep:key", env, time.Minute, time.Minute, 0); serr != nil {
		t.Fatalf("改写信封失败: %v", serr)
	}

	boom := errors.New("上游抖动")
	got, err := RememberStaleJSON(ctx, "keep:key", time.Minute, time.Minute, 0, true,
		func(context.Context) (int, error) { return 0, boom })
	if err != nil || got != 42 {
		t.Fatalf("keepOnError 应先返回旧值: got=%v err=%v", got, err)
	}

	// 后台刷新失败后旧值仍在 Redis 侧（不删键）。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, rerr := readStaleEnvelope(ctx, "keep:key"); rerr == nil {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("keepOnError 刷新失败后不应删除缓存键")
}
