package engine

import (
	"context"
	"strings"
	"testing"
	"time"

	localcache "go_wp/pkg/cache"
	"go_wp/pkg/clock"
)

func TestLocalCacheAdapterCachesParsedTemplate(t *testing.T) {
	local := localcache.NewLocalCache[string, *Template](localcache.LocalOptions[string, *Template]{Capacity: 16})
	loader := NewInMemLoader()
	loader.Set("page.jet", "hello")
	set := NewSet(loader, WithCache(NewLocalCacheAdapter(local)))

	if _, err := set.GetTemplate("page.jet"); err != nil {
		t.Fatalf("首次取模板失败: %v", err)
	}
	// 改掉源模板：缓存命中时应仍然拿到旧模板（证明真的走了缓存）。
	loader.Set("page.jet", "changed")
	tpl, err := set.GetTemplate("page.jet")
	if err != nil {
		t.Fatalf("二次取模板失败: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if out.String() != "hello" {
		t.Fatalf("期望命中缓存得到 hello，得到 %q", out.String())
	}
}

func TestLocalCacheAdapterExpiresWithClock(t *testing.T) {
	fake := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	local := localcache.NewLocalCache[string, *Template](localcache.LocalOptions[string, *Template]{
		Capacity: 16,
		TTL:      time.Minute,
	}).UseClock(fake.With(context.Background()))

	loader := NewInMemLoader()
	loader.Set("ttl.jet", "v1")
	set := NewSet(loader, WithCache(NewLocalCacheAdapter(local)))

	if _, err := set.GetTemplate("ttl.jet"); err != nil {
		t.Fatalf("首次取模板失败: %v", err)
	}
	loader.Set("ttl.jet", "v2")

	// 未过期：仍是旧模板。
	if tpl, err := set.GetTemplate("ttl.jet"); err != nil || tpl == nil {
		t.Fatalf("未过期取模板失败: %v", err)
	}

	fake.Advance(2 * time.Minute)

	tpl, err := set.GetTemplate("ttl.jet")
	if err != nil {
		t.Fatalf("过期后取模板失败: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if out.String() != "v2" {
		t.Fatalf("缓存过期后应重新解析得到 v2，得到 %q", out.String())
	}
}
