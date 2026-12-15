package builder

import (
	"testing"

	"go_wp/internal/templates"
	jet "go_wp/pkg/view/engine"
)

// benchmarkNodeCachePage 是基准用的单页：四个纯静态组件，全部可缓存。
const benchmarkNodeCachePage = `{"settings":{"layout":{"mode":"full"},"seo":{"title":"缓存基准"}},"root":[
  {"id":"c1","type":"core.container","props":{"tag":"section","layout":{"engine":"flex"}},"children":[
    {"id":"h1","type":"core.heading","props":{"text":"标题一","tag":"h2"}},
    {"id":"t1","type":"core.text","props":{"text":"正文一"}},
    {"id":"d1","type":"core.divider","props":{"thickness":"1px"}},
    {"id":"s1","type":"core.spacer","props":{"height":{"desktop":"24px"}}}
  ]}
]}`

func benchmarkCompilePage(b *testing.B) (*Page, *jet.Set) {
	b.Helper()
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		b.Fatalf("NewComponentSet: %v", err)
	}
	page, err := ParsePage([]byte(benchmarkNodeCachePage))
	if err != nil {
		b.Fatalf("ParsePage: %v", err)
	}
	return page, set
}

// BenchmarkCompileNodeCacheOff 是缓存关闭的基线。
func BenchmarkCompileNodeCacheOff(b *testing.B) {
	page, set := benchmarkCompilePage(b)
	opts := []CompileOption{WithComponentSet(set), WithCompileMode(CompileModePublish)}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Compile(page, opts...); err != nil {
			b.Fatalf("Compile: %v", err)
		}
	}
}

// BenchmarkCompileNodeCacheHot 是热缓存：同一页反复编译，全部节点命中。
func BenchmarkCompileNodeCacheHot(b *testing.B) {
	page, set := benchmarkCompilePage(b)
	cache := NewMemoryNodeCache(64)
	opts := []CompileOption{WithComponentSet(set), WithCompileMode(CompileModePublish), WithNodeCache(cache)}
	if _, err := Compile(page, opts...); err != nil {
		b.Fatalf("预热 Compile: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Compile(page, opts...); err != nil {
			b.Fatalf("Compile: %v", err)
		}
	}
	b.StopTimer()
	counters := cache.(NodeCacheCounters)
	b.ReportMetric(float64(counters.Hits()), "hits")
}
