package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	jet "go_wp/pkg/view/engine"
)

// TestNodeCacheKeyDoesNotCrossNodes 校验「同 props、不同 nodeID」不会共用产物。
func TestNodeCacheKeyDoesNotCrossNodes(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(64)

	docA := rootDoc(`[{"id":"a1","type":"core.heading","props":{"text":"同一句话","tag":"h2","anchorId":"head-a"}}]`)
	docB := rootDoc(`[{"id":"b1","type":"core.heading","props":{"text":"同一句话","tag":"h2","anchorId":"head-b"}}]`)

	gotA := compileDoc(t, set, docA, WithNodeCache(cache))
	gotB := compileDoc(t, set, docB, WithNodeCache(cache))

	if !strings.Contains(gotA.HTML, "head-a") {
		t.Fatalf("A 页未渲染自己的 anchorId：%s", gotA.HTML)
	}
	if !strings.Contains(gotB.HTML, "head-b") {
		t.Fatalf("B 页未渲染自己的 anchorId（可能命中了 A 的产物）：%s", gotB.HTML)
	}
	if strings.Contains(gotB.HTML, "head-a") {
		t.Fatalf("B 页串用了 A 页的产物：%s", gotB.HTML)
	}
}

// TestNodeCacheKeySeparatesProject 校验不同工程不共用产物（工程影响链接解析）。
func TestNodeCacheKeySeparatesProject(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(64)
	doc := rootDoc(`[{"id":"h1","type":"core.heading","props":{"text":"工程隔离","tag":"h2"}}]`)

	gotA := compileDoc(t, set, doc, WithNodeCache(cache), WithProjectID("project-a"))
	gotB := compileDoc(t, set, doc, WithNodeCache(cache), WithProjectID("project-b"))
	if gotA.HTML == "" || gotB.HTML == "" {
		t.Fatal("编译结果为空")
	}
	counters := cache.(NodeCacheCounters)
	if counters.Hits() != 0 {
		t.Fatalf("不同工程不应命中彼此缓存：hits=%d", counters.Hits())
	}
}

// TestNodeCacheKeySeparatesLanguage 校验不同语言不共用产物。
func TestNodeCacheKeySeparatesLanguage(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(64)
	doc := rootDoc(`[{"id":"h1","type":"core.heading","props":{"text":"语言隔离","tag":"h2"}}]`)

	compileDoc(t, set, doc, WithNodeCache(cache), WithLanguage("zh-CN"))
	compileDoc(t, set, doc, WithNodeCache(cache), WithLanguage("en-US"))
	counters := cache.(NodeCacheCounters)
	if counters.Hits() != 0 {
		t.Fatalf("不同语言不应命中彼此缓存：hits=%d", counters.Hits())
	}
}

// TestNodeCacheKeySeparatesTheme 校验主题变更不会复用旧产物。
func TestNodeCacheKeySeparatesTheme(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(64)
	doc := rootDoc(`[{"id":"h1","type":"core.heading","props":{"text":"主题隔离","tag":"h2"}}]`)

	themeA := &ThemeSettings{}
	themeB := &ThemeSettings{}
	themeB.Images.LazyLoad = "off"

	compileDoc(t, set, doc, WithNodeCache(cache), WithThemeSettings(themeA))
	counters := cache.(NodeCacheCounters)
	before := counters.Hits()
	compileDoc(t, set, doc, WithNodeCache(cache), WithThemeSettings(themeB))
	if counters.Hits() != before {
		t.Fatalf("影响节点产物的主题事实变化不应命中旧产物：hits %d → %d", before, counters.Hits())
	}
}

// TestNodeCacheThemeDigestGranular 校验只影响全局 CSS 变量的主题字段变化不使节点产物失效。
func TestNodeCacheThemeDigestGranular(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(64)
	doc := rootDoc(`[{"id":"h1","type":"core.heading","props":{"text":"主题粒度","tag":"h2"}}]`)

	themeA := &ThemeSettings{}
	themeB := &ThemeSettings{}
	themeB.Colors.Primary = "#123456"

	compileDoc(t, set, doc, WithNodeCache(cache), WithThemeSettings(themeA))
	before := cache.(NodeCacheCounters).Hits()
	compileDoc(t, set, doc, WithNodeCache(cache), WithThemeSettings(themeB))
	if cache.(NodeCacheCounters).Hits() <= before {
		t.Fatal("仅全局颜色变量变化不应让节点产物缓存失效")
	}
}

// TestNodeCacheSkipsNonCacheable 校验未声明 Cacheable 的组件不进缓存。
func TestNodeCacheSkipsNonCacheable(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(64)
	doc := rootDoc(`[{"id":"c1","type":"core.card","props":{"advanced":{"customId":"card-once"}}}]`)

	compileDoc(t, set, doc, WithNodeCache(cache))
	compileDoc(t, set, doc, WithNodeCache(cache))
	counters := cache.(NodeCacheCounters)
	if counters.Stores() != 0 || counters.Hits() != 0 {
		t.Fatalf("不可缓存组件不应进缓存：stores=%d hits=%d", counters.Stores(), counters.Hits())
	}
}

func mustComponentSet(t *testing.T) *jet.Set {
	t.Helper()
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	return set
}

func compileDoc(t *testing.T, set *jet.Set, doc string, opts ...CompileOption) *CompiledPage {
	t.Helper()
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	all := append([]CompileOption{WithComponentSet(set), WithCompileMode(CompileModePublish)}, opts...)
	compiled, err := Compile(page, all...)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return compiled
}

// TestNodeCacheCachesStaticContainerSubtree 校验纯静态无绑定/动作的 container 子树参与节点缓存。
func TestNodeCacheCachesStaticContainerSubtree(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(64)
	doc := rootDoc(`[{"id":"c1","type":"core.container","props":{"tag":"section","layout":{"engine":"flex"}},"children":[{"id":"h1","type":"core.heading","props":{"text":"容器标题","tag":"h2"}}]}]`)
	first := compileDoc(t, set, doc, WithNodeCache(cache))
	second := compileDoc(t, set, doc, WithNodeCache(cache))
	counters := cache.(NodeCacheCounters)
	if counters.Hits() == 0 {
		t.Fatalf("纯静态容器子树热缓存应命中，hits=%d stores=%d", counters.Hits(), counters.Stores())
	}
	if first.HTML != second.HTML || first.CSS != second.CSS {
		t.Fatalf("容器缓存命中前后产物不一致")
	}
}
