package builder

import (
	"context"
	"strings"
	"testing"

	"go_wp/internal/templates"
)

type articleListRenderSource struct{ empty bool }

func (s articleListRenderSource) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	if s.empty {
		return nil, nil
	}
	return []map[string]any{{"title": "第一篇", "slug": "first", "excerpt": "第一摘要"}, {"title": "第二篇", "slug": "second"}}, nil
}

func TestArticleListPublishedHTMLUsesDeclaredViewFieldsInsideRange(t *testing.T) {
	page, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","label":"继续阅读 & 了解","titleTag":"h3","linkPrefix":"/notes"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatal(err)
	}
	for _, empty := range []bool{false, true} {
		compiled, err := Compile(page, WithComponentSet(set), WithCollectionResolver(articleListRenderSource{empty}), WithCompileMode(CompileModePublish))
		if err != nil {
			t.Fatal(err)
		}
		if empty {
			if !strings.Contains(compiled.HTML, `class="sky-article-list-empty">暂无文章</p>`) || strings.Contains(compiled.HTML, "sky-article-list-card") {
				t.Fatalf("空集合必须是现有空态: %s", compiled.HTML)
			}
			continue
		}
		for _, want := range []string{`<h3 class="sky-article-list-title"><a href="/notes/first">第一篇</a></h3>`, `<h3 class="sky-article-list-title"><a href="/notes/second">第二篇</a></h3>`} {
			if !strings.Contains(compiled.HTML, want) {
				t.Fatalf("卡片范围中的标题/链接必须消费同一View: 缺%s\n%s", want, compiled.HTML)
			}
		}
		if strings.Count(compiled.HTML, `继续阅读 &amp; 了解</a>`) != 2 || strings.Count(compiled.HTML, `class="sky-article-list-excerpt"`) != 1 {
			t.Fatalf("每张有链接卡片必须输出转义后的声明文案，仅有摘要卡片输出摘要: %s", compiled.HTML)
		}
	}
}

// 分页是静态全量渲染：数据全在 HTML 里，增强脚本只做页内切分与页码条，无 JS 时全部可见。
func TestArticleListPagedPublishCarriesEnhanceScript(t *testing.T) {
	page, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","collectionLimit":2,"display":"paged","pageSize":1,"skin":"overlay"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatal(err)
	}
	enhance, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := Compile(page, WithComponentSet(set), WithCollectionResolver(articleListRenderSource{}), WithCompileMode(CompileModePublish), WithEnhanceSource(enhance))
	if err != nil {
		t.Fatal(err)
	}
	assertFeatureCrosscheck(t, compiled)

	for _, want := range []string{
		`sky-article-list--overlay`,
		`data-sky-al-pager="numbers"`,
		`data-sky-al-page-size="1"`,
		`data-sky-al-pager-nav hidden`,
	} {
		if !strings.Contains(compiled.HTML, want) {
			t.Fatalf("分页产物缺 %s:\n%s", want, compiled.HTML)
		}
	}
	// 每页 1 条、共 2 条 → 两个页码按钮；卡片仍全部静态落在 HTML 里。
	if got := strings.Count(compiled.HTML, `data-sky-al-page="`); got != 2 {
		t.Fatalf("页码按钮数量应为 2，实际 %d:\n%s", got, compiled.HTML)
	}
	if strings.Count(compiled.HTML, `class="sky-article-list-card`) != 2 {
		t.Fatalf("分页不得减少静态卡片数量:\n%s", compiled.HTML)
	}

	doc, err := RenderDocument(compiled)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc, "runSiteEnhancements([initArticleListPager])") || !strings.Contains(doc, "function initArticleListPager(") {
		t.Fatalf("产物必须注入文章列表分页增强脚本")
	}
}

// 轮播复用 core.imagecarousel 的 DOM 契约：发布产物里的属性必须与登记的特征一一对上，
// 这样 imagecarousel 的脚本（含 initImageCarousels）不用改一行就能接管。
func TestArticleListCarouselPublishDeclaresCarouselContract(t *testing.T) {
	for _, tc := range []struct{ name, props, effect string }{
		{"default-multicard", `"perViewDesktop":3`, "slide"},
		{"explicit-fade", `"perViewDesktop":1,"effect":"fade"`, "fade"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","collectionLimit":3,"display":"carousel",` + tc.props + `,"showArrows":true,"showDots":true,"loop":true,"autoplay":4}}]}`))
			if err != nil {
				t.Fatal(err)
			}
			set, err := templates.NewComponentSet("../../internal/templates/components")
			if err != nil {
				t.Fatal(err)
			}
			enhance, err := templates.StaticJS("enhance.js")
			if err != nil {
				t.Fatal(err)
			}
			compiled, err := Compile(page, WithComponentSet(set), WithCollectionResolver(articleListRenderSource{}), WithCompileMode(CompileModePublish), WithEnhanceSource(enhance))
			if err != nil {
				t.Fatal(err)
			}
			assertFeatureCrosscheck(t, compiled)

			for _, want := range []string{
				"sky-article-list--carousel", "sky-ifc", "sky-ifc-viewport", "sky-ifc-track",
				"data-imgcarousel-track", `data-effect="` + tc.effect + `"`, `data-step="1"`, `data-total="2"`,
				`data-autoplay="4"`, "data-loop", `tabindex="0"`, "data-prev=", "data-next=", "data-goto=",
			} {
				if !strings.Contains(compiled.HTML, want) {
					t.Fatalf("轮播产物缺 %s:\n%s", want, compiled.HTML)
				}
			}
			if got := strings.Count(compiled.HTML, `class="sky-ifc-slide"`); got != 2 {
				t.Fatalf("每篇文章一屏，应为 2 屏，实际 %d:\n%s", got, compiled.HTML)
			}
			if strings.Contains(compiled.HTML, "data-sky-al-pager=") {
				t.Fatalf("轮播不该同时带分页契约:\n%s", compiled.HTML)
			}

			doc, err := RenderDocument(compiled)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(doc, `runSiteEnhancements([[initImageCarousels,"[data-imgcarousel]"]])`) || !strings.Contains(doc, "function initImageCarousels(") {
				t.Fatalf("轮播产物必须注入 imagecarousel 的既有增强脚本")
			}
		})
	}
}
