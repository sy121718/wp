package builder

import (
	"fmt"
	"sync"
	"testing"

	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
)

// 节点级缓存的五态等价测试：缓存关闭 / 冷缓存 / 热缓存 / 并发=1 / 并发=8
// 必须产出逐字节一致的完整 Artifact。pages 是同一次发布里的一组页面。
const nodeCachePagesJSON = `[
  {"settings":{"layout":{"mode":"full"},"seo":{"title":"缓存等价页一"}},"root":[
    {"id":"h1","type":"core.heading","props":{"text":"标题一","tag":"h2"}},
    {"id":"t1","type":"core.text","props":{"text":"正文一"}},
    {"id":"d1","type":"core.divider","props":{"thickness":"1px"}},
    {"id":"s1","type":"core.spacer","props":{"height":{"desktop":"24px"}}}
  ]},
  {"settings":{"layout":{"mode":"full"},"seo":{"title":"缓存等价页二"}},"root":[
    {"id":"h1","type":"core.heading","props":{"text":"标题一","tag":"h2"}},
    {"id":"h2","type":"core.heading","props":{"text":"标题二","tag":"h3"}},
    {"id":"b1","type":"core.badge","props":{"text":"新"}},
    {"id":"s2","type":"core.spacer","props":{"height":{"desktop":"32px"}}}
  ]}
]`

func nodeCacheTestPages(t *testing.T) []*Page {
	t.Helper()
	raw, err := parsePageList(nodeCachePagesJSON)
	if err != nil {
		t.Fatalf("解析测试页失败: %v", err)
	}
	if len(raw) != 2 {
		t.Fatalf("测试页数量应为 2，实际 %d", len(raw))
	}
	return raw
}

// compiledArtifact 是「完整 Artifact」的比对面：HTML + CSS + 特征 + 引用依赖。
type compiledArtifact struct {
	HTML     string
	CSS      string
	Features map[string]struct{}
}

func compileAllForEquivalence(t *testing.T, pages []*Page, opts ...CompileOption) []compiledArtifact {
	t.Helper()
	out := make([]compiledArtifact, 0, len(pages))
	for _, page := range pages {
		compiled, err := Compile(page, opts...)
		if err != nil {
			t.Fatalf("编译失败: %v", err)
		}
		out = append(out, artifactOf(compiled))
	}
	return out
}

// TestNodeCacheFiveStateEquivalence 覆盖缓存关闭 / 冷 / 热 / 并发=1 / 并发=8 五态逐字节等价。
func TestNodeCacheFiveStateEquivalence(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("NewEmbeddedComponentSet: %v", err)
	}
	pages := nodeCacheTestPages(t)

	baseOpts := []CompileOption{WithComponentSet(set), WithCompileMode(CompileModePublish)}
	baseline := compileAllForEquivalence(t, pages, baseOpts...)

	t.Run("冷缓存", func(t *testing.T) {
		got := compileAllForEquivalence(t, pages, append(baseOpts, WithNodeCache(NewMemoryNodeCache(64)))...)
		assertArtifactsEqual(t, "冷缓存", baseline, got)
	})

	t.Run("热缓存", func(t *testing.T) {
		cache := NewMemoryNodeCache(64)
		first := compileAllForEquivalence(t, pages, append(baseOpts, WithNodeCache(cache))...)
		assertArtifactsEqual(t, "热缓存-首轮", baseline, first)
		second := compileAllForEquivalence(t, pages, append(baseOpts, WithNodeCache(cache))...)
		assertArtifactsEqual(t, "热缓存-二轮", baseline, second)
		counters, ok := cache.(NodeCacheCounters)
		if !ok {
			t.Fatal("内存缓存必须暴露命中统计")
		}
		if counters.Hits() == 0 {
			t.Fatalf("第二轮应命中缓存，实际 hits=%d misses=%d", counters.Hits(), counters.Misses())
		}
	})

	t.Run("并发等于一", func(t *testing.T) {
		got := compileInParallel(t, pages, 1)
		assertArtifactsEqual(t, "并发=1", baseline, got)
	})

	t.Run("并发等于八", func(t *testing.T) {
		got := compileInParallel(t, pages, 8)
		assertArtifactsEqual(t, "并发=8", baseline, got)
	})
}

// compileInParallel 用给定并发度编译同一批页面（共享一个缓存），按页面顺序汇总。
//
// 并行路径按真实发布共享只读模板和热缓存，按页面分别收集副作用。
// 汇总顺序固定为输入顺序，不依赖完成顺序。
func compileInParallel(t *testing.T, pages []*Page, workers int) []compiledArtifact {
	t.Helper()
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("NewEmbeddedComponentSet: %v", err)
	}
	cache := NewMemoryNodeCache(64)
	compileAllForEquivalence(t, pages, WithComponentSet(set), WithCompileMode(CompileModePublish), WithNodeCache(cache))
	hits := cache.(NodeCacheCounters).Hits()
	out := make([]compiledArtifact, len(pages))
	errs := make([]error, len(pages))
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	for i, page := range pages {
		wg.Add(1)
		go func(i int, page *Page) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish), WithNodeCache(cache))
			if err != nil {
				errs[i] = err
				return
			}
			out[i] = artifactOf(compiled)
		}(i, page)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("第 %d 页并发编译失败: %v", i, err)
		}
	}
	if cache.(NodeCacheCounters).Hits() <= hits {
		t.Fatal("并行路径未命中预热缓存")
	}
	return out
}

func assertArtifactsEqual(t *testing.T, label string, want, got []compiledArtifact) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("%s: 页数不一致 want=%d got=%d", label, len(want), len(got))
	}
	for i := range want {
		if want[i].HTML != got[i].HTML {
			t.Fatalf("%s: 第 %d 页 HTML 不一致\n--- want ---\n%s\n--- got ---\n%s", label, i, want[i].HTML, got[i].HTML)
		}
		if want[i].CSS != got[i].CSS {
			t.Fatalf("%s: 第 %d 页 CSS 不一致\n--- want ---\n%s\n--- got ---\n%s", label, i, want[i].CSS, got[i].CSS)
		}
		wantFeatures, gotFeatures := sortedFeatureKeys(want[i].Features), sortedFeatureKeys(got[i].Features)
		if fmt.Sprint(wantFeatures) != fmt.Sprint(gotFeatures) {
			t.Fatalf("%s: 第 %d 页特征不一致 want=%v got=%v", label, i, wantFeatures, gotFeatures)
		}
	}
}

// artifactOf 把编译结果折成可逐字节比对的形状：特征集并成一张键表。
func artifactOf(compiled *CompiledPage) compiledArtifact {
	features := map[string]struct{}{}
	if compiled.Features != nil {
		for key := range compiled.Features.Attrs() {
			features["attr:"+key] = struct{}{}
		}
		for key := range compiled.Features.Classes() {
			features["class:"+key] = struct{}{}
		}
	}
	return compiledArtifact{HTML: compiled.HTML, CSS: compiled.CSS, Features: features}
}

// parsePageList 解析「多页 JSON 数组」（发布期的一次编译批次）。
func parsePageList(raw string) ([]*Page, error) {
	var docs []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &docs); err != nil {
		return nil, err
	}
	out := make([]*Page, 0, len(docs))
	for _, doc := range docs {
		page, err := ParsePage(doc)
		if err != nil {
			return nil, err
		}
		out = append(out, page)
	}
	return out, nil
}
