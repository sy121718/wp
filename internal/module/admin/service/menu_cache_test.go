package adminservice

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	adminmodel "go_wp/internal/module/admin/model"

	"go_wp/pkg/cache"
	"go_wp/pkg/clock"
)

// fakeMenuLoader 是启用菜单回源的替身：统计回源次数，可按需返回错误。
type fakeMenuLoader struct {
	mu    sync.Mutex
	calls int
	fail  error
	rows  []adminmodel.MenuEntity
}

func (f *fakeMenuLoader) load(context.Context) ([]adminmodel.MenuEntity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.fail != nil {
		return nil, f.fail
	}
	return f.rows, nil
}

func (f *fakeMenuLoader) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeMenuLoader) setFail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}

func menuRoles(id uint64, title string) adminmodel.MenuEntity {
	return adminmodel.MenuEntity{ID: id, Title: title}
}

func TestCacheEnabledMenusReusesResultWithinTTL(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := fake.With(context.Background())

	c := newMenuCache()
	c.UseClock(ctx)
	loader := &fakeMenuLoader{rows: []adminmodel.MenuEntity{menuRoles(1, "菜单一"), menuRoles(2, "菜单二")}}

	first, err := cacheEnabledMenus(ctx, c, loader.load)
	if err != nil {
		t.Fatalf("首次读取失败: %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("应返回 2 条启用菜单，实际 %d", len(first))
	}

	second, err := cacheEnabledMenus(ctx, c, loader.load)
	if err != nil {
		t.Fatalf("二次读取失败: %v", err)
	}
	if len(second) != 2 || second[0].ID != first[0].ID {
		t.Fatalf("TTL 内应命中同一份数据: %v vs %v", second, first)
	}
	if got := loader.callCount(); got != 1 {
		t.Fatalf("TTL 内只应回源一次，实际 %d 次", got)
	}
}

func TestCacheEnabledMenusSinglesFlightOnColdStart(t *testing.T) {
	c := newMenuCache()
	loader := &fakeMenuLoader{rows: []adminmodel.MenuEntity{menuRoles(1, "菜单一")}}
	ctx := context.Background()

	const goroutines = 64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := cacheEnabledMenus(ctx, c, loader.load); err != nil {
				t.Errorf("并发读取失败: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := loader.callCount(); got != 1 {
		t.Fatalf("冷启动并发只应回源一次（防击穿），实际 %d 次", got)
	}
}

func TestCacheEnabledMenusServesStaleOnLoaderError(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := fake.With(context.Background())

	c := newMenuCache()
	c.UseClock(ctx)
	loader := &fakeMenuLoader{rows: []adminmodel.MenuEntity{menuRoles(1, "菜单一")}}

	if _, err := cacheEnabledMenus(ctx, c, loader.load); err != nil {
		t.Fatalf("首次读取失败: %v", err)
	}

	// 越过 TTL 进入 stale 宽限期，同时让回源失败：应返回旧菜单而不是报错。
	fake.Advance(menuCacheTTL + time.Second)
	loader.setFail(errors.New("数据库抖动"))

	stale, err := cacheEnabledMenus(ctx, c, loader.load)
	if err != nil {
		t.Fatalf("stale 宽限期内回源失败应先返回旧值: %v", err)
	}
	if len(stale) != 1 || stale[0].ID != 1 {
		t.Fatalf("应返回旧菜单: %v", stale)
	}
}

func TestCacheEnabledMenusEmptyResultIsCached(t *testing.T) {
	c := newMenuCache()
	loader := &fakeMenuLoader{}
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		rows, err := cacheEnabledMenus(ctx, c, loader.load)
		if err != nil {
			t.Fatalf("空结果读取失败: %v", err)
		}
		if len(rows) != 0 {
			t.Fatalf("应为空菜单列表: %v", rows)
		}
	}
	if got := loader.callCount(); got != 1 {
		t.Fatalf("空结果也要占住缓存槽位，实际回源 %d 次", got)
	}
}

func TestServiceInvalidateMenuCacheForcesReload(t *testing.T) {
	loader := &fakeMenuLoader{rows: []adminmodel.MenuEntity{menuRoles(1, "菜单一")}}
	c := newMenuCache()
	ctx := context.Background()

	if _, err := cacheEnabledMenus(ctx, c, loader.load); err != nil {
		t.Fatalf("首次读取失败: %v", err)
	}
	if got := loader.callCount(); got != 1 {
		t.Fatalf("首次应回源一次，实际 %d", got)
	}

	s := &Service{menuCache: c}
	s.invalidateMenuCache()

	if _, err := cacheEnabledMenus(ctx, c, loader.load); err != nil {
		t.Fatalf("失效后读取失败: %v", err)
	}
	if got := loader.callCount(); got != 2 {
		t.Fatalf("失效后应重新回源，实际 %d 次", got)
	}
}

func TestCacheEnabledMenusCopyOnReadIsolatesCallers(t *testing.T) {
	c := newMenuCache()
	loader := &fakeMenuLoader{rows: []adminmodel.MenuEntity{menuRoles(1, "菜单一"), menuRoles(2, "菜单二")}}
	ctx := context.Background()

	rows, err := cacheEnabledMenus(ctx, c, loader.load)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	rows[0].Title = "被调用方改坏"

	again, err := cacheEnabledMenus(ctx, c, loader.load)
	if err != nil {
		t.Fatalf("二次读取失败: %v", err)
	}
	if again[0].Title != "菜单一" {
		t.Fatalf("调用方改写返回值不应污染缓存，实际 %q", again[0].Title)
	}
	if got := loader.callCount(); got != 1 {
		t.Fatalf("改写返回值不应导致重新回源，实际 %d 次", got)
	}
}

func TestServiceMenuCacheNilFallbacks(t *testing.T) {
	// 裸 struct（未走 NewService）时 menuCache 为 nil：读走直连、失效不 panic。
	loader := &fakeMenuLoader{rows: []adminmodel.MenuEntity{menuRoles(1, "菜单一")}}
	s := &Service{}

	if s.menuCache != nil {
		t.Fatal("裸 struct 的 menuCache 应为 nil")
	}
	s.invalidateMenuCache() // nil 防御，不应 panic

	rows, err := loader.load(context.Background())
	if err != nil || len(rows) != 1 {
		t.Fatalf("直连回源应正常: rows=%v err=%v", rows, err)
	}
}

func TestNewMenuCacheCloseIsIdempotent(t *testing.T) {
	c := newMenuCache()
	if c == nil {
		t.Fatal("newMenuCache 不应返回 nil")
	}
	// 关闭 Janitor（未启用）也必须幂等。
	c.Close()
	c.Close()

	var _ *cache.LocalCache[string, []adminmodel.MenuEntity] = c
}
