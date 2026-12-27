//go:build uitest

package builder

import (
	"context"
	"fmt"
	commerceport "go_wp/internal/builder/commerceport"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/test/browser"
)

// combinationDoc 把会互相影响的组件放进同一张发布页：目录分页、锚点、页签、表单和浮层。
func combinationDoc() string {
	paragraph := `<p>正文段落用于检查长文与侧栏的比例、行宽和换行。同一个页面里还有两张动态商品列表，它们各自维护分页，不能互相覆盖。</p>`
	list := func(id, pageSize string) string {
		return fmt.Sprintf(`{"id":%q,"type":"core.productList","props":{"dataMode":"collection","collectionSource":"content:product","filterStatus":"published","layout":"grid","columns":"%s","columnsTablet":"2","columnsMobile":"1","pageSize":%s,"titleField":"item.name","imageField":"item.images","priceField":"item.priceRange","linkField":"item.url"}}`,
			id, map[bool]string{true: "2", false: "3"}[id == "list-narrow"], pageSize)
	}
	return `{"settings":{"layout":{"mode":"full"},"seo":{"title":"组合页面验收"}},"root":[
	{"id":"site-header","type":"core.container","props":{"tag":"header","advanced":{"position":{"desktop":"sticky"},"offsetYDir":{"desktop":"top"},"offsetY":{"desktop":"0px"},"backgroundColor":{"desktop":"#ffffff"},"zIndex":20,"padding":{"desktop":{"top":"12px","right":"24px","bottom":"12px","left":"24px"}}},"layout":{"engine":"flex","flex":{"direction":"row","justify":"between","align":"center","wrap":true,"gap":"12px"}}},"children":[
		{"id":"brand","type":"core.heading","props":{"text":"组合页面验收","tag":"h2"}},
		{"id":"site-nav","type":"core.nav","props":{"items":[{"label":"商品","url":"#catalog-wide"},{"label":"文章","url":"#article-start"}],"mobileCollapse":true}}
	]},
	{"id":"page-body","type":"core.container","props":{"tag":"main","layout":{"engine":"flex","flex":{"direction":"column","gap":"32px"}},"advanced":{"padding":{"desktop":{"top":"24px","right":"24px","bottom":"24px","left":"24px"},"mobile":{"top":"16px","right":"12px","bottom":"16px","left":"12px"}}}},"children":[
		{"id":"hero","type":"core.heading","props":{"text":"真实组件组合","tag":"h1","subtitle":"多实例目录、页签、浮层与表单在同一页"}},
		{"id":"split","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"preset":{"desktop":"1.5-1"},"columnGap":{"desktop":"24px"},"rowGap":{"desktop":"24px"}}}},"children":[
			{"id":"article","type":"core.container","props":{"tag":"article","anchorId":"article-start","layout":{"engine":"flex","flex":{"direction":"column","gap":"16px"}}},"children":[
				{"id":"article-title","type":"core.heading","props":{"text":"长文与侧栏","tag":"h2"}},
				{"id":"article-body","type":"core.text","props":{"mode":"richtext","text":"` + strings.Repeat(paragraph, 8) + `"}},
				{"id":"article-tabs","type":"core.tabs","props":{"tabs":[{"label":"参数"},{"label":"评价"}]},"children":[
					{"id":"tab-a","type":"core.text","props":{"text":"参数内容"}},
					{"id":"tab-b","type":"core.text","props":{"text":"评价内容"}}
				]}
			]},
			{"id":"aside","type":"core.container","props":{"tag":"aside","layout":{"engine":"flex","flex":{"direction":"column","gap":"16px"}}},"children":[
				{"id":"aside-title","type":"core.heading","props":{"text":"侧栏推荐","tag":"h2"}},
				` + list("list-narrow", "4") + `
			]}
		]},
		{"id":"catalog-section","type":"core.container","props":{"tag":"section","anchorId":"catalog-wide","layout":{"engine":"flex","flex":{"direction":"column","gap":"16px"}}},"children":[
			{"id":"catalog-title","type":"core.heading","props":{"text":"全部商品","tag":"h2"}},
			` + list("list-wide", "12") + `
		]},
		{"id":"layers","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"row","wrap":true,"gap":"12px"}}},"children":[
			{"id":"dlg-a","type":"core.dialog","props":{"trigger":"打开提示","modalId":"dlg-a-modal","titleColor":"#175c45","overlay":true,"title":"提示","content":"第一层内容","closeText":"关闭"}},
			{"id":"dlg-b","type":"core.dialog","props":{"trigger":"打开确认","modalId":"dlg-b-modal","titleColor":"#874315","overlay":true,"title":"确认","content":"第二层内容","closeText":"关闭"}},
			{"id":"sheet","type":"core.bottomsheet","props":{"trigger":"打开筛选","modalId":"sheet-a-modal","titleColor":"#354275","overlay":true,"title":"筛选","content":"选择条件","closeText":"关闭"}},
			{"id":"drawer-open","type":"core.button","props":{"text":"打开抽屉","action":"anchor","value":"drawer-trigger"}},
			{"id":"drawer","type":"core.container","props":{"tag":"div","drawer":{"enabled":true,"side":"right","triggerId":"drawer-trigger","overlay":true}},"children":[{"id":"drawer-text","type":"core.text","props":{"text":"抽屉内容"}}]}
		]},
		{"id":"forms","type":"core.container","props":{"tag":"section","layout":{"engine":"grid","grid":{"preset":{"desktop":"1-1.5"},"columnGap":{"desktop":"24px"},"rowGap":{"desktop":"24px"}}}},"children":[
			{"id":"form-a","type":"core.form","props":{"submitLabel":"提交 A","fields":[
				{"type":"select","label":"方式","name":"channel","options":[{"value":"mail","label":"邮件"},{"value":"phone","label":"电话"}]},
				{"type":"tel","label":"电话","name":"phone","showIfField":"channel","showIfValue":"phone"},
				{"type":"text","label":"姓名","name":"name"}
			]}},
			{"id":"form-b","type":"core.form","props":{"submitLabel":"提交 B","fields":[
				{"type":"select","label":"方式","name":"channel","options":[{"value":"mail","label":"邮件"},{"value":"phone","label":"电话"}]},
				{"type":"tel","label":"电话","name":"phone","showIfField":"channel","showIfValue":"phone"},
				{"type":"text","label":"姓名","name":"name"}
			]}}
		]},
		{"id":"floaters","type":"core.container","props":{"tag":"div"},"children":[
			{"id":"cookie","type":"core.cookiebanner","props":{"text":"本站使用 Cookie","acceptText":"同意","rejectText":"拒绝","position":"bottom","storageKey":"combo-ck"}},
			{"id":"fab","type":"core.fabmenu","props":{"mainLabel":"快捷操作","actions":[{"label":"回到商品","url":"#catalog-wide"},{"label":"外链","url":"https://example.com/x"}]}}
		]}
	]}
]}`
}

// singleCatalogDoc 是单目录对照页：唯一的目录仍应把分页写进地址栏。
func singleCatalogDoc() string {
	return `{"settings":{"layout":{"mode":"full"},"seo":{"title":"单目录对照"}},"root":[
	{"id":"single-title","type":"core.heading","props":{"text":"单目录","tag":"h1"}},
	{"id":"list-single","type":"core.productList","props":{"dataMode":"collection","collectionSource":"content:product","filterStatus":"published","layout":"grid","columns":"3","pageSize":12,"titleField":"item.name","imageField":"item.images","priceField":"item.priceRange","linkField":"item.url"}}
]}`
}

// parseTestDocument 解析完整页面文档；组合与主题套件共用。
func parseTestDocument(t *testing.T, doc string) *Page {
	t.Helper()
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("页面文档解析失败: %v", err)
	}
	return page
}

// TestBuilderCombinationBrowser 在同一发布页验证多实例隔离、分页互不影响、浮层顺序和布局断点。
func TestBuilderCombinationBrowser(t *testing.T) {
	doc := parseTestDocument(t, combinationDoc())
	common := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t))}
	pages := map[string][]byte{}
	var mu sync.Mutex
	compileTo := func(page *Page, name string, mode CompileMode) {
		ctx := fieldContractContext()
		opts := append(common, WithCompileMode(mode), WithContext(t.Context()), WithProjectID(ctx.ProjectID),
			WithLanguage(ctx.Lang), WithLocaleLinks(ctx.Locales), WithCurrentPath("/combo"),
			WithContentResolver(ctx.Content), WithCollectionResolver(ctx.Collection), WithRenderAttachment(commerceport.ProductOption(commerceport.ProductFromContext(ctx))),
			WithBlockResolver(ctx.Block), WithNavigationResolver(ctx.Navigation),
			WithRenderAttachment(commerceport.CheckoutOption(commerceport.CheckoutCountriesFromContext(ctx))), WithArchiveEntity("product", "product-1"))
		cp, err := Compile(page, opts...)
		if err != nil {
			t.Fatalf("%s %s 编译失败: %v", name, mode, err)
		}
		mu.Lock()
		pages["/"+name+".html"] = []byte(strings.ReplaceAll(renderOrFatal(t, cp), "https://example.test/p.jpg", "/media/p.jpg"))
		mu.Unlock()
	}
	compileTo(doc, "page", CompileModePublish)
	compileTo(doc, "preview", CompileModePreview)
	compileTo(parseTestDocument(t, singleCatalogDoc()), "single", CompileModePublish)

	var serverURL string
	const total = 30
	items := func(page, size int) []map[string]any {
		start := (page - 1) * size
		if start > total {
			start = total
		}
		end := start + size
		if end > total {
			end = total
		}
		out := make([]map[string]any, 0, end-start)
		for i := start; i < end; i++ {
			n := i + 1
			out = append(out, map[string]any{
				"id": fmt.Sprintf("p%02d", n), "name": fmt.Sprintf("组合商品 %02d", n),
				"url":    fmt.Sprintf("%s/shop/p%02d", serverURL, n),
				"images": []string{serverURL + "/media/p.jpg"},
				"price":  1000 + n*100, "maxPrice": 1000 + n*100,
			})
		}
		return out
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/favicon.ico":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/media/p.jpg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320"><rect width="480" height="320" fill="#d9e8ea"/><circle cx="240" cy="160" r="90" fill="#355b83"/></svg>`))
		case r.URL.Path == "/api/site/user/session":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-CSRF-Token", "fixture")
			_, _ = w.Write([]byte(`{"code":200,"data":{"authenticated":false}}`))
		case r.URL.Path == "/api/site/product/catalog":
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page < 1 {
				page = 1
			}
			size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
			if size < 1 {
				size = 12
			}
			encoded, err := json.Marshal(map[string]any{"code": 200, "data": map[string]any{
				"items": items(page, size), "total": total, "page": page, "pageSize": size, "pagination": pagination.NewPage(total, page, size),
			}})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(encoded)
		default:
			mu.Lock()
			body, ok := pages[r.URL.Path]
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(body)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	evidence := os.Getenv("GOWP_TEST_EVIDENCE")
	// 发布页显式选择排序，触发目录读取；只读预览仍应保留编译首屏。
	waitCatalog := func(t *testing.T) {
		t.Helper()
		if err := s.WaitFor(`Array.from(document.querySelectorAll('[data-site-catalog]')).every(el =>
			el.getAttribute('aria-busy')!=='true' && !el.hasAttribute('data-site-error')) &&
			document.querySelectorAll('.sky-product-list-item').length>=16 &&
			Array.from(document.images).every(img => {
				const r = img.getBoundingClientRect();
				return !r.width || !r.height || img.complete ||
					(img.loading === 'lazy' && (r.top >= innerHeight || r.bottom <= 0));
			}) && !Array.from(document.querySelectorAll('.sky-product-list-item')).some(el =>
				el.getAnimations().some(a => a.timeline === document.timeline && a.playState === 'running' &&
					a.effect.getTiming().iterations !== Infinity))`, 8*time.Second); err != nil {
			state, _ := browser.Eval[any](s, `Array.from(document.querySelectorAll('[data-site-catalog]')).map(el =>
				[el.getAttribute('aria-busy'), el.hasAttribute('data-site-error'), el.querySelectorAll('.sky-product-list-item').length])`)
			t.Fatalf("%v 状态=%v 问题=%v", err, state, s.Issues())
		}
	}
	columns := func(t *testing.T, selector string) int {
		t.Helper()
		v, err := browser.Eval[int](s, fmt.Sprintf(`(() => {
			const root = document.querySelector(%s);
			if (!root) return 0;
			const rows = new Map();
			for (const card of root.querySelectorAll('.sky-product-list-item')) {
				const top = Math.round(card.getBoundingClientRect().top / 4) * 4;
				rows.set(top, (rows.get(top) || 0) + 1);
			}
			return rows.size ? Math.max(...rows.values()) : 0;
		})()`, jsq(selector)))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	visible := func(t *testing.T, expr string) bool {
		t.Helper()
		v, err := browser.Eval[bool](s, expr)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	jsClick := func(t *testing.T, selector string) {
		t.Helper()
		// 先让滚动落定：迟到的 scroll 事件会把刚打开的下拉收起。
		if _, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { const el=document.querySelector(%s); if(!el) return false; el.scrollIntoView({block:'center'}); return true; })()`, jsq(selector))); err != nil {
			t.Fatal(err)
		}
		_ = s.Sleep(200 * time.Millisecond)
		ok, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { const el=document.querySelector(%s); if(!el) return false; el.click(); return true; })()`, jsq(selector)))
		if err != nil || !ok {
			t.Fatalf("点击 %s 失败: %v", selector, err)
		}
	}
	realClick := func(t *testing.T, selector string) {
		t.Helper()
		if _, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { const el=document.querySelector(%s); if(!el) return false; el.scrollIntoView({block:'center'}); return true; })()`, jsq(selector))); err != nil {
			t.Fatal(err)
		}
		_ = s.Sleep(200 * time.Millisecond)
		if err := s.Click(selector, 3*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	jsTap := func(t *testing.T, selector string) {
		t.Helper()
		ok, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { const el=document.querySelector(%s); if(!el) return false; el.click(); return true; })()`, jsq(selector)))
		if err != nil || !ok {
			t.Fatalf("触发 %s 失败: %v", selector, err)
		}
	}
	waitTrue := func(t *testing.T, expr, what string) {
		t.Helper()
		if err := s.WaitFor(expr, 3*time.Second); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}

	type comboSample struct {
		width int64
		audit browser.QualityReport
	}
	var samples []comboSample
	metrics := map[string]any{}
	for _, width := range []int64{1440, 768, 375} {
		width := width
		t.Run(fmt.Sprintf("%d", width), func(t *testing.T) {
			defer s.CaptureFailure(t)
			if err := s.Do(chromedp.EmulateViewport(width, 960)); err != nil {
				t.Fatal(err)
			}
			if err := s.Navigate(server.URL + "/page.html?orderBy=default"); err != nil {
				t.Fatal(err)
			}
			waitCatalog(t)
			// 固定浮动按钮在窄屏可能压住 Cookie 按钮中心；这里只验证组件的状态切换。
			if _, err := browser.Eval[bool](s, `(() => { const btn=document.querySelector('.sky-cb-accept'); if (btn) btn.click(); return true; })()`); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `(() => { const el=document.querySelector('[data-cookie-banner]'); return !el || !el.checkVisibility({visibilityProperty:true}); })()`, "Cookie 条未关闭")

			if dups, err := browser.Eval[[]string](s, `(() => {
				const ids = Array.from(document.querySelectorAll('[id]'), el => el.id);
				return ids.filter((id, i) => ids.indexOf(id) !== i);
			})()`); err != nil || len(dups) != 0 {
				t.Fatalf("重复 DOM ID: %v %v", dups, err)
			}
			for _, selector := range []string{"#catalog-wide", "#article-start", "#drawer-trigger"} {
				if n, err := browser.Eval[int](s, fmt.Sprintf(`document.querySelectorAll(%s).length`, jsq(selector))); err != nil || n != 1 {
					t.Errorf("锚点或触发目标 %s 数量异常: %d %v", selector, n, err)
				}
			}
			if overflow := visible(t, `document.documentElement.scrollWidth <= innerWidth + 1`); !overflow {
				overflowing, _ := browser.Eval[any](s, `[innerWidth, document.documentElement.scrollWidth,Array.from(document.querySelectorAll("body *")).filter(el=>el.getBoundingClientRect().right>innerWidth+1).slice(0,8).map(el=>[el.getAttribute("class"),Math.round(el.getBoundingClientRect().right)])]`)
				t.Errorf("整页横向溢出 %v", overflowing)
			}
			audit, err := s.InspectQuality(".sky-page", ".sky-page > *", "")
			if err != nil || audit.Coverage["space"] < 2 || audit.Coverage["content"] == 0 {
				t.Fatalf("组合页视觉采样为空: %+v %v", audit, err)
			}

			// 长文与侧栏的断点：窄屏折到下方，宽屏并排，都不能重叠。
			rects, err := browser.Eval[map[string]struct{ X, Y, W, H float64 }](s, `(() => {
				const r = el => { const b = el.getBoundingClientRect(); return {X:b.x, Y:b.y, W:b.width, H:b.height}; };
				return {article: r(document.querySelector('.sky-c-article')), aside: r(document.querySelector('.sky-c-aside'))};
			})()`)
			if err != nil {
				t.Fatal(err)
			}
			article, aside := rects["article"], rects["aside"]
			if article.W < 200 || aside.W < 200 {
				t.Fatalf("长文或侧栏过窄: article=%+v aside=%+v", article, aside)
			}
			if width == 375 {
				if aside.Y < article.Y+article.H-1 {
					t.Errorf("窄屏侧栏未折到长文下方: article=%+v aside=%+v", article, aside)
				}
			} else if aside.X < article.X+article.W-1 && aside.Y < article.Y+article.H-1 {
				t.Errorf("长文与侧栏重叠: article=%+v aside=%+v", article, aside)
			}

			wantWide := map[int64]int{1440: 3, 768: 2, 375: 1}[width]
			// 两个列表都显式配置了平板两列，侧栏容器不应覆盖作者设置。
			wantNarrow := map[int64]int{1440: 2, 768: 2, 375: 1}[width]
			if got := columns(t, ".sky-c-list-wide"); got != wantWide {
				t.Errorf("宽列表列数 %d，预期 %d", got, wantWide)
			}
			if got := columns(t, ".sky-c-list-narrow"); got != wantNarrow {
				t.Errorf("侧栏列表列数 %d，预期 %d", got, wantNarrow)
			}
			if n, err := browser.Eval[int](s, `document.querySelectorAll('.sky-c-list-wide .sky-product-list-item').length`); err != nil || n != 12 {
				t.Errorf("宽列表首屏条数 %d %v", n, err)
			}
			if n, err := browser.Eval[int](s, `document.querySelectorAll('.sky-c-list-narrow .sky-product-list-item').length`); err != nil || n != 4 {
				t.Errorf("侧栏列表首屏条数 %d %v", n, err)
			}

			// 两张目录各自翻页互不影响，也不把分页写进地址栏。
			if err := s.Click(`.sky-c-list-wide [data-catalog-page="2"]`, 3*time.Second); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `document.querySelector('.sky-c-list-wide .sky-product-list-title')?.innerText.trim()==='组合商品 13'`, "宽列表未翻到第二页")
			if got, _ := browser.Eval[string](s, `document.querySelector('.sky-c-list-wide .pagination-pages .pagination-btn.is-active[aria-current="page"]')?.innerText.trim()`); got != "2" {
				t.Errorf("宽列表页码 %q", got)
			}
			if got, _ := browser.Eval[string](s, `document.querySelector('.sky-c-list-narrow .sky-product-list-title')?.innerText.trim()`); got != "组合商品 01" {
				t.Errorf("宽列表翻页影响了侧栏列表: %q", got)
			}
			if err := s.Click(`.sky-c-list-narrow [data-catalog-page="2"]`, 3*time.Second); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `document.querySelector('.sky-c-list-narrow .sky-product-list-title')?.innerText.trim()==='组合商品 05'`, "侧栏列表未翻到第二页")
			if got, _ := browser.Eval[string](s, `document.querySelector('.sky-c-list-wide .sky-product-list-title')?.innerText.trim()`); got != "组合商品 13" {
				t.Errorf("侧栏列表翻页影响了宽列表: %q", got)
			}
			if search, err := browser.Eval[string](s, `location.search`); err != nil || strings.Contains(search, "page=") || strings.Contains(search, "pageSize=") {
				t.Errorf("多目录页把分页写进了地址栏: %q %v", search, err)
			}

			// 页签独立切换。
			if err := s.Click(`label[for="sky-tabs-article-tabs-1"]`, 3*time.Second); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `document.querySelector('#sky-tabs-panel-article-tabs-1')?.offsetHeight>0 && !document.querySelector('#sky-tabs-panel-article-tabs-0')?.offsetHeight`, "页签未切换")

			// 两个同名表单：条件字段与提交数据互不串。
			waitTrue(t, `!document.querySelector('form.sky-c-form-b input[name=phone]').checkVisibility() && !document.querySelector('form.sky-c-form-a input[name=phone]').checkVisibility()`, "电话字段初始应隐藏")
			realClick(t, `form.sky-c-form-b .wbs-trigger`)
			waitTrue(t, `document.querySelector('form.sky-c-form-b .wbs-trigger').getAttribute('aria-expanded')==='true'`, "表单 B 下拉未展开")
			jsTap(t, `form.sky-c-form-b [role=option][data-index="1"]`)

			waitTrue(t, `document.querySelector('form.sky-c-form-b input[name=phone]').checkVisibility() && !document.querySelector('form.sky-c-form-a input[name=phone]').checkVisibility()`, "条件字段显示串到了另一张表单")
			if disabled, _ := browser.Eval[bool](s, `document.querySelector('form.sky-c-form-a input[name=phone]').disabled`); !disabled {
				t.Errorf("表单 A 的电话字段应保持禁用")
			}
			if channel, _ := browser.Eval[string](s, `new FormData(document.querySelector('form.sky-c-form-b')).get('channel')`); channel != "phone" {
				t.Errorf("表单 B 渠道值 %q", channel)
			}
			if channel, _ := browser.Eval[string](s, `new FormData(document.querySelector('form.sky-c-form-a')).get('channel')`); channel != "mail" {
				t.Errorf("表单 A 渠道值被串改: %q", channel)
			}
			if hasPhone, _ := browser.Eval[bool](s, `new FormData(document.querySelector('form.sky-c-form-a')).has('phone')`); hasPhone {
				t.Errorf("表单 A 不应提交隐藏的电话字段")
			}
			realClick(t, `form.sky-c-form-a .wbs-trigger`)
			waitTrue(t, `document.querySelector('form.sky-c-form-a .wbs-trigger').getAttribute('aria-expanded')==='true'`, "表单 A 下拉未展开")
			if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `document.querySelector('form.sky-c-form-a .wbs-trigger').getAttribute('aria-expanded')==='false'`, "下拉未关闭")
			if focused, _ := browser.Eval[bool](s, `document.activeElement===document.querySelector('form.sky-c-form-a .wbs-trigger')`); !focused {
				t.Errorf("下拉关闭后焦点未归还")
			}

			// 同页两个对话框和底部抽屉共用基础样式，节点颜色和窄屏点击区须各自生效。
			waitTrue(t, `(() => {
                const cases = [
                    ['#dlg-a-modal', 'dlg', 'rgb(23, 92, 69)'],
                    ['#dlg-b-modal', 'dlg', 'rgb(135, 67, 21)'],
                    ['#sheet-a-modal', 'bs', 'rgb(53, 66, 117)']
                ];
                return cases.every(([id, kind, expected]) => {
                    const root = document.querySelector(id);
                    const title = root?.querySelector('.sky-' + kind + '-title');
                    const close = root?.querySelector('.sky-' + kind + '-close');
                    return title && close && getComputedStyle(title).color === expected &&
                        // 对话框关闭按钮是 flex 子项，其 inline-flex 的计算值为 flex。
                        getComputedStyle(close).display === (kind === 'dlg' ? 'flex' : 'inline-flex') &&
                        (innerWidth > 767 || getComputedStyle(close).minHeight === '44px');
                });
            })()`, "弹层标题颜色串用或关闭按钮样式缺失")

			// 浮层顺序与焦点归还。
			realClick(t, `[data-dialog-open="#dlg-a-modal"]`)
			waitTrue(t, `document.querySelector('dialog#dlg-a-modal')?.open===true`, "对话框未打开")
			if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `!document.querySelector('dialog[open]')`, "对话框未关闭")
			if focused, _ := browser.Eval[bool](s, `document.activeElement===document.querySelector('[data-dialog-open="#dlg-a-modal"]')`); !focused {
				info, _ := browser.Eval[map[string]string](s, `({tag: document.activeElement?.tagName || '', cls: document.activeElement?.className || '', id: document.activeElement?.id || '', target: document.querySelector('[data-dialog-open="#dlg-a-modal"]')?.outerHTML.slice(0,120) || ''})`)
				t.Errorf("对话框关闭后焦点未归还: %v", info)
			}

			realClick(t, `[data-sheet-open="#sheet-a-modal"]`)
			waitTrue(t, `document.querySelector('dialog#sheet-a-modal')?.open===true`, "底部弹层未打开")
			if err := s.Click(`.sky-c-site-header`, 3*time.Second); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `!document.querySelector('dialog[open]')`, "点击外部未关闭底部弹层")

			realClick(t, `#drawer-trigger`)
			waitTrue(t, `document.querySelector('dialog[data-drawer-side="right"]')?.open===true`, "抽屉未打开")
			if modal, _ := browser.Eval[bool](s, `document.querySelector('dialog[data-drawer-side="right"]').matches(':modal')`); !modal {
				t.Errorf("抽屉未进入模态层")
			}
			if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `!document.querySelector('dialog[open]')`, "抽屉未关闭")
			if focused, _ := browser.Eval[bool](s, `document.activeElement?.id==='drawer-trigger'`); !focused {
				t.Errorf("抽屉关闭后焦点未归还")
			}

			realClick(t, `[data-dialog-open="#dlg-b-modal"]`)
			waitTrue(t, `document.querySelectorAll('dialog[open]').length===1`, "第二个对话框未独占打开")
			if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `!document.querySelector('dialog[open]')`, "第二个对话框未关闭")

			// 粘性页头与锚点：页头保持顶部，锚点目标进入视口；被遮挡的像素记录为复核项。
			if _, err := browser.Eval[bool](s, `(() => { window.scrollTo(0, document.body.scrollHeight); return true; })()`); err != nil {
				t.Fatal(err)
			}
			waitTrue(t, `window.scrollY>100`, "页面未滚动")
			stickyTop, _ := browser.Eval[float64](s, `document.querySelector('.sky-c-site-header').getBoundingClientRect().top`)
			if stickyTop < -1 || stickyTop > 1 {
				t.Errorf("粘性页头未固定在顶部: %v", stickyTop)
			}
			if width == 375 {
				jsClick(t, `.sky-nav-burger`)
			}
			jsClick(t, `.sky-c-site-nav a[href="#catalog-wide"]`)
			waitTrue(t, `window.scrollY>0`, "锚点未触发滚动")
			_ = s.Sleep(300 * time.Millisecond)
			got, err := browser.Eval[map[string]float64](s, `(() => {
				const header = document.querySelector('.sky-c-site-header').getBoundingClientRect();
				const target = document.querySelector('#catalog-wide').getBoundingClientRect();
				return {HeaderBottom: header.top + header.height, TargetTop: target.top,
					TargetBottom: target.bottom, Viewport: innerHeight};
			})()`)
			if err != nil {
				t.Fatal(err)
			}
			if got["TargetBottom"] <= 0 || got["TargetTop"] >= got["Viewport"] {
				t.Errorf("锚点目标不在视口: %+v", got)
			}
			overlap := int(got["HeaderBottom"] - got["TargetTop"])
			if overlap < 0 {
				overlap = 0
			}
			if overlap > 1 {
				audit.Findings = append(audit.Findings, browser.QualityFinding{
					Category: "space", Rule: "anchor-cover", Target: "#catalog-wide", Level: "review",
					Detail: fmt.Sprintf("粘性页头遮住锚点目标 %dpx，检查滚动偏移", overlap),
				})
			}
			metrics[strconv.FormatInt(width, 10)] = map[string]any{"anchor_cover_px": overlap, "sticky_top": stickyTop}
			if evidence != "" {
				if png, err := s.Screenshot(); err == nil {
					browser.SavePNG(t, filepath.Join(evidence, "current", "combination"), fmt.Sprintf("combined-%d", width), png)
				}
			}
			samples = append(samples, comboSample{width: width, audit: audit})
		})
	}

	// 预览产物保留编译器输出的商品，不发目录请求，也不允许重复 ID。
	if err := s.Do(chromedp.EmulateViewport(1440, 960)); err != nil {
		t.Fatal(err)
	}
	if err := s.Navigate(server.URL + "/preview.html?orderBy=default"); err != nil {
		t.Fatal(err)
	}
	waitTrue(t, `window.WPSitePreview?.active===true && window.WPSitePreview.state==='default' &&
		document.querySelectorAll('[data-site-catalog]').length===2 &&
		Array.from(document.querySelectorAll('[data-site-catalog]')).every(el =>
			!el.hasAttribute('data-site-simulated') && !el.hasAttribute('data-site-error') && !el.hasAttribute('aria-busy') &&
			el.querySelector('[data-catalog-pager]')?.hidden && getComputedStyle(el.querySelector('[data-catalog-pager]')).display==='none' &&
			el.querySelectorAll('.sky-product-list-item').length===1 &&
			el.querySelector('[data-catalog-id="row-1"] .sky-product-list-title')?.textContent.trim()==='示例商品')`, "预览页覆盖了编译首屏的商品")
	if n, err := browser.Eval[int](s, `performance.getEntriesByType("resource").filter(entry=>new URL(entry.name).pathname==="/api/site/product/catalog").length`); err != nil || n != 0 {
		t.Errorf("只读预览不应读取访客目录: %d %v", n, err)
	}
	if n, err := browser.Eval[int](s, `document.querySelectorAll('.sky-preview-notice').length`); err != nil || n != 1 {
		t.Errorf("预览提示数量异常: %d %v", n, err)
	}
	if dups, err := browser.Eval[[]string](s, `(() => {
		const ids = Array.from(document.querySelectorAll('[id]'), el => el.id);
		return ids.filter((id, i) => ids.indexOf(id) !== i);
	})()`); err != nil || len(dups) != 0 {
		t.Errorf("预览页重复 DOM ID: %v %v", dups, err)
	}

	// 单目录对照：翻页仍写地址栏，保证常见商品中心行为没有退化。
	if err := s.Navigate(server.URL + "/single.html?orderBy=default"); err != nil {
		t.Fatal(err)
	}
	waitTrue(t, `document.querySelectorAll('.sky-product-list-item').length===12`, "单目录首屏条数异常")
	if err := s.Click(`[data-catalog-page="2"]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	waitTrue(t, `document.querySelector('.sky-product-list-title')?.innerText.trim()==='组合商品 13'`, "单目录未翻到第二页")
	if search, err := browser.Eval[string](s, `location.search`); err != nil || !strings.Contains(search, "page=2") {
		t.Errorf("单目录翻页未同步地址栏: %q %v", search, err)
	}

	if len(samples) != 3 {
		t.Fatalf("组合页三视口采样不完整: %d", len(samples))
	}
	for _, sample := range samples {
		sample.audit.LogQuality(t, "/combined", sample.width, "site", fmt.Sprintf("combination/combined-%d.png", sample.width))
	}
	stats, err := json.Marshal(metrics)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("COMBO-SWEEP %s", stats)
}
