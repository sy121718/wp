package builder

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
	jet "go_wp/pkg/view/engine"
)

func TestNodeCacheSubtreeMutation(t *testing.T) {
	set := mustComponentSet(t)
	const first = `{"id":"t1","type":"core.text","props":{"text":"Product info #0"}}`
	const second = `{"id":"h1","type":"core.heading","props":{"text":"标题","tag":"h2"}}`
	const spacer = `{"id":"s1","type":"core.spacer","props":{"height":{"desktop":"24px"}}}`
	wrap := func(children string) string {
		return rootDoc(`[{"id":"outer","type":"core.container","props":{"tag":"section","layout":{"engine":"flex"}},"children":[{"id":"inner","type":"core.container","props":{},"children":[` + children + `]}]}]`)
	}
	base := wrap(first + "," + second)
	for label, children := range map[string]string{
		"内容": `{"id":"t1","type":"core.text","props":{"text":"REPLACED-TEXT"}},` + second,
		"样式": first + `,{"id":"h1","type":"core.heading","props":{"text":"标题","tag":"h2","advanced":{"customCss":"color: #df0102"}}}`,
		"顺序": second + "," + first,
		"增加": first + "," + second + "," + spacer,
		"删除": first,
		"隐藏": `{"id":"t1","type":"core.text","hidden":true,"props":{"text":"Product info #0"}},` + second,
	} {
		t.Run(label, func(t *testing.T) {
			cache := NewMemoryNodeCache(16)
			old := compileDoc(t, set, base, WithNodeCache(cache))
			want := compileDoc(t, set, wrap(children))
			if reflect.DeepEqual(artifactOf(old), artifactOf(want)) {
				t.Fatal("样本没有改变产物")
			}
			for range 2 {
				got := compileDoc(t, set, wrap(children), WithNodeCache(cache))
				if !reflect.DeepEqual(artifactOf(got), artifactOf(want)) {
					t.Fatal("缓存命中与重新编译产物不同")
				}
			}
			if cache.(NodeCacheCounters).Hits() == 0 {
				t.Fatal("同一静态子树应当复用")
			}
		})
	}
}

func TestNodeCacheCancelledCompile(t *testing.T) {
	set := mustComponentSet(t)
	page, err := ParsePage([]byte(rootDoc(`[{"id":"t1","type":"core.text","props":{"text":"原文"}}]`)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish), WithContext(ctx), WithNodeCache(NewMemoryNodeCache(8))); !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的编译应及时返回，实际 %v", err)
	}
}

type cachedField string

func (f cachedField) ResolveString(string) (string, error) { return string(f), nil }

func TestNodeCacheBypassesDynamicSubtree(t *testing.T) {
	set := mustComponentSet(t)
	for label, node := range map[string]string{
		"旧字段绑定":  `{"id":"c","type":"core.container","props":{},"children":[{"id":"h","type":"core.heading","props":{"binding":{"field":"post.title"}}}]}`,
		"容器链接":   `{"id":"c","type":"core.container","props":{"linkUrl":"/detail"}}`,
		"背景图":    `{"id":"c","type":"core.container","props":{"visual":{"bgImage":{"desktop":"/storage/bg.jpg"}}}}`,
		"富文本链接":  `{"id":"t","type":"core.text","props":{"text":"<p><a href=\"/detail\">查看</a></p>"}}`,
		"节点字段绑定": `{"id":"c","type":"core.container","props":{},"children":[{"id":"t","type":"core.text","props":{"text":"fallback"},"bindings":{"text":{"field":"post.title"}}}]}`,
		"文字绑定":   `{"id":"t","type":"core.text","props":{"binding":{"field":"post.title"}}}`,
	} {
		t.Run(label, func(t *testing.T) {
			cache := NewMemoryNodeCache(16)
			for _, value := range []string{"one", "two"} {
				doc := rootDoc("[" + node + "]")
				opts := []CompileOption{WithContentResolver(cachedField(value)), WithSiteLinkResolver(func(s string) string { return "/" + value + s })}
				want := compileDoc(t, set, doc, opts...)
				got := compileDoc(t, set, doc, append(opts, WithNodeCache(cache))...)
				if !reflect.DeepEqual(artifactOf(got), artifactOf(want)) {
					t.Fatal("绑定或站点数据已变化，仍使用旧值")
				}
			}
			if cache.(NodeCacheCounters).Stores() != 0 {
				t.Fatal("动态或含媒体子树不应被缓存")
			}
		})
	}
}

func TestNodeCacheScope(t *testing.T) {
	set := mustComponentSet(t)
	doc := rootDoc(`[{"id":"h","type":"core.heading","props":{"text":"测试"}}]`)
	cache := NewMemoryNodeCache(12)
	for _, opts := range [][]CompileOption{{WithSiteID("a")}, {WithSiteID("b")}, {WithSiteID("b"), WithCurrentPath("/two")}, {WithSiteID("b"), WithSiteBaseURL("https://other.test")}, {WithSiteID("b"), WithSiteName("站点乙")}} {
		compileDoc(t, set, doc, append(opts, WithNodeCache(cache))...)
	}
	if n := cache.(NodeCacheCounters).Hits(); n != 0 {
		t.Fatalf("模板或站点隔离失效 %d", n)
	}
}

func TestNodeCacheKeepsIndependentEffects(t *testing.T) {
	set := mustComponentSet(t)
	const a = `{"id":"a","type":"core.container","props":{"advanced":{"interaction":{"entrance":"fade-in"}},"styleEx":{"groupParent":true}}}`
	const b = `{"id":"b","type":"core.container","props":{"advanced":{"interaction":{"entrance":"fade-in"}},"styleEx":{"groupParent":true}}}`
	cache := NewMemoryNodeCache(16)
	for _, roots := range []string{a + "," + b, b, b + "," + a, a} {
		doc := rootDoc("[" + roots + "]")
		want := compileDoc(t, set, doc, WithNodeStyles())
		got := compileDoc(t, set, doc, WithNodeCache(cache), WithNodeStyles())
		if !reflect.DeepEqual(artifactOf(got), artifactOf(want)) || !reflect.DeepEqual(got.NodeStyles, want.NodeStyles) || !reflect.DeepEqual(got.Features.Attrs(), want.Features.Attrs()) {
			t.Errorf("共享的样式或特征被前序根吞掉 %s", roots)
		}
	}
	if cache.(NodeCacheCounters).Hits() == 0 {
		t.Fatal("独立根不应全部失效")
	}
}

func TestNodeCacheCustomJetContext(t *testing.T) {
	type reqKey struct{}
	cache := NewMemoryNodeCache(8)
	doc := rootDoc(`[{"id":"t","type":"core.text","props":{"text":"test"}}]`)
	loader := jet.NewInMemLoader()
	loader.Set("_nodewrap", "{{probe}}")
	set := jet.NewSet(loader)
	var observed string
	set.AddGlobal("probe", jet.RendererFunc(func(r *jet.Runtime) { observed, _ = r.RequestContext().Value(reqKey{}).(string) }))
	for _, value := range []string{"first", "second"} {
		compileDoc(t, set, doc, WithNodeCache(cache), WithContext(context.WithValue(t.Context(), reqKey{}, value)))
		if observed != value {
			t.Fatalf("Jet 请求值 %q，预期 %q", observed, value)
		}
	}
	disk, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatal(err)
	}
	compileDoc(t, disk, doc, WithNodeCache(cache))
	compileDoc(t, mustComponentSet(t), doc, WithNodeCache(cache), WithL10nSnapshot(&publish.L10nSnapshot{Digest: "explicit"}))
	if cache.(NodeCacheCounters).Stores() != 0 {
		t.Fatal("开发模板、未知模板集或翻译快照不应存入静态缓存")
	}
}

func TestNodeCacheReplaysBudget(t *testing.T) {
	page, err := ParsePage([]byte(benchmarkNodeCachePage))
	if err != nil {
		t.Fatal(err)
	}
	cache := NewMemoryNodeCache(8)
	opts := []CompileOption{WithNodeCache(cache), WithComponentSet(mustComponentSet(t)), WithCompileMode(CompileModePublish)}
	if _, err := Compile(page, opts...); err != nil {
		t.Fatal(err)
	}
	opts = append(opts, WithRenderAttachment(func(ctx *core.RenderContext) {
		for range core.MaxExpandedNodes - 4 {
			if err := ctx.NodeBudget.Take(); err != nil {
				t.Fatal(err)
			}
		}
	}))
	if _, err := Compile(page, opts...); err == nil || !strings.Contains(err.Error(), "展开后的节点数") {
		t.Fatalf("命中缓存后未按整棵子树计费 %v", err)
	}
	if cache.(NodeCacheCounters).Hits() != 1 {
		t.Fatal("预算回归未命中前次编译结果")
	}
}

func TestNodeCacheSkipsItemScope(t *testing.T) {
	set := mustComponentSet(t)
	cache := NewMemoryNodeCache(8)
	doc := rootDoc(`[{"id":"t","type":"core.text","hidden":true,"props":{"text":"隐藏"}}]`)
	compileDoc(t, set, doc, WithNodeCache(cache))
	item := WithContentResolver(core.ItemScope{})
	want := compileDoc(t, set, doc, item)
	got := compileDoc(t, set, doc, item, WithNodeCache(cache))
	if !reflect.DeepEqual(artifactOf(got), artifactOf(want)) || cache.(NodeCacheCounters).Hits() != 0 {
		t.Fatal("循环行隐藏节点不能使用整页可见性缓存")
	}
}
