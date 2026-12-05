package l10nservice

import (
	"context"
	"testing"

	"go_wp/pkg/l10n"
)

// TestSourceCacheKeyShape 固定读缓存键的口径：l10n:{projectID}:{lang}:{field}:{hash}。
func TestSourceCacheKeyShape(t *testing.T) {
	got := sourceCacheKey("p1", "en-US", "title", "abc123")
	want := "l10n:p1:en-US:title:abc123"
	if got != want {
		t.Fatalf("key = %q, want %q", got, want)
	}
}

// TestSlotFieldOf 槽位路径取末段字段名，与读路径按字段名寻址的口径一致。
func TestSlotFieldOf(t *testing.T) {
	cases := map[string]string{
		"title":                     "title",
		"blocks/0/title":            "title",
		"blocks/3/items/12/caption": "caption",
		"  intro ":                  "intro",
		"":                          "",
	}
	for in, want := range cases {
		if got := slotFieldOf(in); got != want {
			t.Fatalf("slotFieldOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSourceKeyOf 只在读路径会缓存该项时才给出键。
func TestSourceKeyOf(t *testing.T) {
	hash, err := l10n.SourceHash("标题", l10n.KindPlain)
	if err != nil {
		t.Fatalf("SourceHash: %v", err)
	}
	if key, ok := sourceKeyOf("p1", "en-US", "blocks/0/title", "标题"); !ok {
		t.Fatalf("可翻译槽位应产出缓存键")
	} else if want := sourceCacheKey("p1", "en-US", "title", hash); key != want {
		t.Fatalf("key = %q, want %q", key, want)
	}
	// 读路径同样跳过的项：不需要翻译的取值与缺省参数都不该造键。
	if _, ok := sourceKeyOf("p1", "en-US", "title", "   "); ok {
		t.Fatalf("空原文不该产出缓存键")
	}
	if _, ok := sourceKeyOf("", "en-US", "title", "标题"); ok {
		t.Fatalf("空工程 id 不该产出缓存键")
	}
	if _, ok := sourceKeyOf("p1", "", "title", "标题"); ok {
		t.Fatalf("空语言不该产出缓存键")
	}
}

// TestLocalSourceCacheMissingMarker 负缓存标记必须可观测。
//
// pkg/cache 的 SetMissing 在 Get 层与「未命中」同为 (zero,false)，无法据此跳过查库；
// 所以缺失标记写成空串并由 Get 的 ok 承载，这里锁定该行为。
func TestLocalSourceCacheMissingMarker(t *testing.T) {
	c := newSourceCache()
	key := sourceCacheKey("p1", "en-US", "title", "h1")

	if _, ok := c.Get(key); ok {
		t.Fatalf("空缓存不应命中")
	}
	c.SetWithTTL(key, "", sourceCacheMissingTTL)
	text, ok := c.Get(key)
	if !ok {
		t.Fatalf("缺失标记应命中")
	}
	if text != "" {
		t.Fatalf("缺失标记的值应为空串，got %q", text)
	}

	c.Set(key, "译文")
	if text, ok := c.Get(key); !ok || text != "译文" {
		t.Fatalf("写入译文后应命中，got (%q,%v)", text, ok)
	}
	c.Delete(key)
	if _, ok := c.Get(key); ok {
		t.Fatalf("Delete 后不应命中")
	}
}

// TestInvalidateSourceCacheImmediateWithoutTx 非事务作用域下立即删除精确 key。
func TestInvalidateSourceCacheImmediateWithoutTx(t *testing.T) {
	s := &Service{sourceCache: newSourceCache()}
	key, ok := sourceKeyOf("p1", "en-US", "blocks/0/title", "标题")
	if !ok {
		t.Fatalf("应产出缓存键")
	}
	s.sourceCache.Set(key, "旧译文")

	s.invalidateSourceCacheAfterCommit(context.Background(), "p1", "en-US", "blocks/0/title", "标题")
	if _, ok := s.sourceCache.Get(key); ok {
		t.Fatalf("无事务时应在提交后语义下立即删除")
	}
	// 只删精确键：同字段不同原文的条目必须保留。
	other, _ := sourceKeyOf("p1", "en-US", "blocks/0/title", "副标题")
	s.sourceCache.Set(other, "另一条译文")
	s.invalidateSourceCacheAfterCommit(context.Background(), "p1", "en-US", "blocks/0/title", "标题")
	if _, ok := s.sourceCache.Get(other); !ok {
		t.Fatalf("无关条目不应当被删除")
	}
}

// TestTranslateSourcesHitNeverTouchesDB 命中缓存与命中缺失标记都必须零查库。
//
// 这里刻意不给 Service 装配 DB：只要读路径进事务就会拿到 rls 的 ErrTxDBNil，
// 于是「无错误」本身就是「没查库」的证据。
func TestTranslateSourcesHitNeverTouchesDB(t *testing.T) {
	s := &Service{sourceCache: newSourceCache()}
	ctx := context.Background()
	hit := l10n.SourceTranslation{Field: "title", Source: "标题"}
	miss := l10n.SourceTranslation{Field: "title", Source: "副标题"}

	hitKey, ok := sourceKeyOf("p1", "en-US", "blocks/0/title", hit.Source)
	if !ok {
		t.Fatalf("应产出缓存键")
	}
	missKey, ok := sourceKeyOf("p1", "en-US", "blocks/0/title", miss.Source)
	if !ok {
		t.Fatalf("应产出缓存键")
	}
	s.sourceCache.Set(hitKey, "Translated")
	s.sourceCache.SetWithTTL(missKey, "", sourceCacheMissingTTL)

	out, err := s.TranslateSources(ctx, "p1", "en-US", []l10n.SourceTranslation{hit, miss})
	if err != nil {
		t.Fatalf("命中缓存时不应进事务，got err = %v", err)
	}
	if got := out[hit]; got != "Translated" {
		t.Fatalf("命中译文 = %q, want %q", got, "Translated")
	}
	if _, ok := out[miss]; ok {
		t.Fatalf("命中缺失标记不应产出译文")
	}

	// 未缓存项必然进事务：DB 为 nil 时应报错，反证上面的「零查库」。
	unknown := l10n.SourceTranslation{Field: "title", Source: "未缓存原文"}
	if _, err := s.TranslateSources(ctx, "p1", "en-US", []l10n.SourceTranslation{unknown}); err == nil {
		t.Fatalf("未命中缓存的项应进事务查库")
	}
}

// TestServiceNewHasSourceCache 装配后读路径必须带缓存实例。
func TestServiceNewHasSourceCache(t *testing.T) {
	s := New(Deps{})
	if s.sourceCache == nil {
		t.Fatalf("New 应初始化 sourceCache")
	}
	if _, ok := s.sourceCache.Get(sourceCacheKey("p1", "en-US", "title", "h1")); ok {
		t.Fatalf("新缓存不应命中")
	}
}
