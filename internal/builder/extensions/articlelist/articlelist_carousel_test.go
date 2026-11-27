package articlelist

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// alMany 造 n 篇文章，标题/摘要带序号，便于断言顺序。
func alMany(n int) []map[string]any {
	items := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, map[string]any{
			"id":      "id" + string(rune('a'+i)),
			"slug":    "post-" + string(rune('a'+i)),
			"title":   "第" + string(rune('a'+i)) + "篇",
			"excerpt": "摘要",
		})
	}
	return items
}

// 三种呈现方式的产物结构矩阵：轮播才带轮播契约，分页才带页码脚本，网格两者都无。
func TestArticleListDisplayHTMLMatrix(t *testing.T) {
	items := alMany(3)
	cases := []struct {
		display       string
		wantCarousel  bool
		wantPager     bool
		slideCount    int
		forbiddenMark string
	}{
		{DisplayCarousel, true, false, 3, "data-sky-al-pager="},
		{DisplayPaged, false, true, 0, "data-imgcarousel="},
		{DisplayGrid, false, false, 0, "data-imgcarousel="},
		{DisplayList, false, false, 0, "data-imgcarousel="},
	}
	for _, c := range cases {
		p := &Props{CollectionSource: SourceArticle, Display: c.display, PageSize: 1, ShowArrows: true, ShowDots: true}
		html := alRenderTemplate(t, alBuild(t, p, &fakePager{items: items}))
		if got := strings.Contains(html, "data-imgcarousel="); got != c.wantCarousel {
			t.Errorf("%s: 轮播契约存在=%v，应为 %v\n%s", c.display, got, c.wantCarousel, html)
		}
		if got := strings.Contains(html, "data-sky-al-pager="); got != c.wantPager {
			t.Errorf("%s: 分页契约存在=%v，应为 %v\n%s", c.display, got, c.wantPager, html)
		}
		if strings.Contains(html, c.forbiddenMark) {
			t.Errorf("%s: 不该出现 %q\n%s", c.display, c.forbiddenMark, html)
		}
		if c.slideCount > 0 {
			if got := strings.Count(html, `class="sky-ifc-slide"`); got != c.slideCount {
				t.Errorf("轮播屏数应为 %d，实际 %d\n%s", c.slideCount, got, html)
			}
			for _, want := range []string{
				"sky-ifc", "sky-ifc-viewport", "sky-ifc-track", "data-imgcarousel-track",
				"data-effect=", "data-step=", "data-total=", "tabindex=\"0\"",
				"data-prev=", "data-next=", "sky-ifc-dots", "data-goto=",
			} {
				if !strings.Contains(html, want) {
					t.Errorf("轮播产物缺少 %q\n%s", want, html)
				}
			}
		}
		if got := strings.Count(html, `class="sky-article-list-card`); got != len(items) {
			t.Errorf("%s: 卡片应全量静态渲染 %d 张，实际 %d", c.display, len(items), got)
		}
	}
}

// 每屏篇数只走 CSS 变量：产物里不能另带一份数字，脚本按 --sky-ifc-pv 读。
func TestArticleListPerViewOnlyInCSS(t *testing.T) {
	p := &Props{CollectionSource: SourceArticle, Display: DisplayCarousel, PerViewDesktop: 2, PerViewTablet: 1, PerViewMobile: 1}
	html := alRenderTemplate(t, alBuild(t, p, &fakePager{items: alMany(4)}))
	if strings.Contains(html, "data-per-view") || strings.Contains(html, "data-perview") {
		t.Errorf("每屏篇数不该进 DOM 属性：%s", html)
	}
	css := alCSSFor(p)
	if !strings.Contains(css, "--sky-ifc-pv: 2") {
		t.Errorf("桌面档每屏篇数应写成 --sky-ifc-pv：\n%s", css)
	}
	if !strings.Contains(css, "--sky-ifc-pv: 1") {
		t.Errorf("平板/手机档应覆盖 --sky-ifc-pv：\n%s", css)
	}
	// 我们自己不写第二份 perView 计算：分页脚本里不该出现 perView 字样。
	if strings.Contains(enhanceJS, "perView") {
		t.Error("articlelist 的增强脚本不该自己算每屏篇数")
	}
}

// DeclareFeatures 三态：轮播声明轮播契约、分页声明页码脚本、其余不声明。
func TestArticleListDeclareFeatures(t *testing.T) {
	carousel := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel, ShowArrows: true, Loop: true, Autoplay: 3}, &fakePager{items: alMany(3)})
	attrs, classes := carousel.DeclareFeatures()
	for _, want := range []string{"data-imgcarousel", "data-imgcarousel-track", "data-effect", "data-step", "data-total", "data-prev", "data-next", "data-autoplay", "data-loop"} {
		if !containsStr(attrs, want) {
			t.Errorf("轮播应声明 %q，实得 %v", want, attrs)
		}
	}
	if !containsStr(classes, "sky-ifc") {
		t.Errorf("轮播应声明 sky-ifc 类，实得 %v", classes)
	}

	paged := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayPaged, PageSize: 1}, &fakePager{items: alMany(3)})
	attrs, classes = paged.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-sky-al-pager" || classes != nil {
		t.Errorf("分页只声明 data-sky-al-pager，实得 %v / %v", attrs, classes)
	}

	grid := alBuild(t, &Props{CollectionSource: SourceArticle}, &fakePager{items: alMany(3)})
	if attrs, classes = grid.DeclareFeatures(); attrs != nil || classes != nil {
		t.Errorf("网格不该声明任何特征，实得 %v / %v", attrs, classes)
	}
}

// 特效内核来自 imagecarousel.css：五档代表效果的规则块必须逐字复制过来（类名即脚本契约）。
func TestArticleListCarouselCSSParity(t *testing.T) {
	src, err := os.ReadFile("../../../../pkg/builder/components/imagecarousel/imagecarousel.css")
	if err != nil {
		t.Fatalf("读取 imagecarousel.css: %v", err)
	}
	re := regexp.MustCompile("&\\[data-effect=\"(cube|coverflow|fade|iris|blinds)\"\\][^{\\n]*")
	selectors := re.FindAllString(string(src), -1)
	if len(selectors) == 0 {
		t.Fatal("没有从 imagecarousel.css 抓到特效选择器")
	}
	// 比对 embed 的源 CSS：选择器里的 & 与尾随空格在编译期会被改写，源码才代表复制关系。
	mine := string(articlelistCSS)
	for _, sel := range selectors {
		if !strings.Contains(mine, sel) {
			t.Errorf("articlelist.css 缺少 imagecarousel 的特效规则 %q（特效段必须同步）", sel)
		}
	}
	for _, want := range []string{"@keyframes sky-ifc-iris", "@keyframes sky-ifc-blinds", "sky-imgcarousel-arrow", "sky-ifc-dot"} {
		if !strings.Contains(mine, want) {
			t.Errorf("轮播样式缺少 %q", want)
		}
	}
}

// 圆点页数与 core.imagecarousel 同口径：起点最多走到 total-perView，每步推进 step 篇。
func TestArticleListCarouselDots(t *testing.T) {
	cases := []struct {
		total, perView, step, want int
	}{
		{5, 3, 1, 3},
		{6, 3, 3, 2},
		{2, 3, 1, 1},
		{5, 1, 2, 3},
	}
	for _, c := range cases {
		if got := pageCountFor(c.total, c.perView, c.step); got != c.want {
			t.Errorf("pageCountFor(%d,%d,%d)=%d，应为 %d", c.total, c.perView, c.step, got, c.want)
		}
	}

	v := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel, PerViewDesktop: 3, ShowDots: true}, &fakePager{items: alMany(5)})
	if len(v.Dots) != 3 {
		t.Fatalf("5 篇每屏 3 篇应有 3 个圆点，实得 %d", len(v.Dots))
	}
	for i, d := range v.Dots {
		if d.Goto != i {
			t.Errorf("第 %d 个圆点的 Goto 应为 %d，实得 %d", i, i, d.Goto)
		}
		if d.Anchor == "" {
			t.Errorf("第 %d 个圆点缺少锚点", i)
		}
	}
}

// 3D 单篇效果遇到多篇同屏降级为平移（与 imagecarousel 同规则），用户选的值不动。
func TestArticleListCarouselEffectFallback(t *testing.T) {
	multi := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel, Effect: EffectCube}, &fakePager{items: alMany(3)})
	if multi.Effect != EffectSlide {
		t.Errorf("多篇同屏时 cube 应降级为平移，实得 %q", multi.Effect)
	}
	single := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel, Effect: EffectCube, PerViewDesktop: 1}, &fakePager{items: alMany(3)})
	if single.Effect != EffectCube {
		t.Errorf("每屏一篇时 cube 应保留，实得 %q", single.Effect)
	}
	if v := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel}, &fakePager{items: alMany(2)}); v.Effect != defaultEffect {
		t.Errorf("默认效果应为 %q，实得 %q", defaultEffect, v.Effect)
	}
}

// 取词：箭头与圆点都要有可读的 aria 文案（走共享渲染基础设施的取词函数）。
func TestArticleListCarouselI18n(t *testing.T) {
	v := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel, PerViewDesktop: 1, ShowDots: true, ShowArrows: true}, &fakePager{items: alMany(2)})
	v.ApplyI18n(func(key, fallback string) string {
		if key == TextKeyPrev {
			return "prev-custom"
		}
		if key == TextKeySlideLabel {
			return "slide %s"
		}
		return fallback
	})
	if v.PrevLabel != "prev-custom" {
		t.Errorf("上一张文案应走词条，实得 %q", v.PrevLabel)
	}
	if v.NextLabel != textFallbackNext {
		t.Errorf("下一张应回落内置文案，实得 %q", v.NextLabel)
	}
	if len(v.Dots) != 2 || v.Dots[1].Label != "slide 2" {
		t.Errorf("圆点标签应带页号，实得 %+v", v.Dots)
	}

	// 没有取词函数时用内置中文，不能留下空 aria-label。
	v2 := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel, ShowDots: true}, &fakePager{items: alMany(4)})
	v2.ApplyI18n(nil)
	if v2.PrevLabel == "" || v2.Dots[0].Label == "" {
		t.Errorf("空取词函数时应回落到内置文案：%+v", v2)
	}
}

// 空集合在轮播里也走空态，不输出轮播骨架（否则脚本会对空轨道初始化）。
func TestArticleListCarouselEmpty(t *testing.T) {
	v := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayCarousel}, &fakePager{items: nil})
	if !v.Empty || v.IsCarousel {
		t.Errorf("空集合应是空态且不装配轮播：%+v", v)
	}
	html := alRenderTemplate(t, v)
	if strings.Contains(html, "data-imgcarousel") || !strings.Contains(html, "sky-article-list-empty") {
		t.Errorf("空集合产物应只有空态：%s", html)
	}
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
