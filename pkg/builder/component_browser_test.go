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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/test/browser"
)

// 复用真实 Jet 字段契约的样本。需要上下文的组件选可发布的有内容分支，而不是编辑占位。
func browserFixture(t *testing.T, typ string) templateFieldFixture {
	t.Helper()
	preferred := map[string]string{
		"core.infobox": "infobox-icon",
		"core.text":    "text-rich", "core.entityExtraSlot": "entityextraslot-expanded", "core.table": "table-full", "core.form": "form-fields",
		"core.cartIcon": "carticon-inline", "core.orderList": "orderlist-title", "core.productList": "productlist-cards",
		"core.languages": "languages-code", "core.image": "image-lightbox", "core.slider": "slider-autoplay",
		"core.button": "button-external-blank", "core.productSelector": "productselector", "core.searchResults": "searchresults-placeholder",
	}
	for _, f := range templateFieldFixtures {
		if f.typ != typ || (preferred[typ] != "" && preferred[typ] != f.name) {
			continue
		}
		// 只检查本地封面与播放入口，不请求第三方流媒体。
		if typ == "core.video" {
			f.props = `{"url":"https://example.test/v.mp4","poster":"https://example.test/p.jpg","lightbox":true}`
		}
		if typ == "core.pricingtoggle" {
			f.props = `{"plans":[],"monthlyPrice":"99","yearlyPrice":"990","pricePrefix":"¥","badge":"省17%"}`
		}
		// 字段测试直接调用 BuildView，页面编译还要经过媒体地址校验。
		f.props = strings.ReplaceAll(f.props, `"/a.jpg"`, `"https://example.test/a.jpg"`)
		f.props = strings.ReplaceAll(f.props, `"/b.jpg"`, `"https://example.test/b.jpg"`)
		return f
	}
	t.Fatalf("%s 缺少可发布的浏览器样本", typ)
	return templateFieldFixture{}
}

// 每个内容样本都必须呈现一项已知业务值，不能靠空外框或预览提示通过。
var componentTexts = map[string]string{
	"acrylicorbit": "卡片一", "avatarstack": "+3", "balancepoll": "偏爱哪种节奏？",
	"genevapager": "页卡一", "glassmetrics": "18ms", "interactivepad": "磁吸实验", "matrixdigits": "实时节点",
	"motionart": "无限轨迹", "reaction": "赞赏", "statusbadgefx": "已识别", "voicepulse": "实时语音",
	"accordion": "一", "addToCart": "加入购物车", "announcementbar": "限时优惠",
	"articleContent": "正文内容", "articleList": "示例文章", "articleTags": "#设计", "articleToc": "第一章",
	"badge": "新品", "barlist": "搜索", "bottomsheet": "打开", "brandlogo": "ACME", "breadcrumb": "详情",
	"button": "外链", "card": "正文", "cardstack": "子内容", "cartIcon": "购物车", "catalogExplorer": "精选目录",
	"checkoutForm": "联系信息", "collectionLoop": "示例商品", "container": "子内容", "cookiebanner": "同意",
	"datalist": "材质", "deckstage": "展台一", "dialog": "打开", "divider": "分隔", "entityComments": "读者评论", "entityExtraSlot": "块内标题",
	"faq": "问", "filterchips": "热卖", "flowmenu": "首页", "form": "姓名", "globalref": "块内标题",
	"heading": "高亮标题", "infobox": "正文", "infoboxcarousel": "第一张", "languages": "English",
	"layoutSlot": "块内标题", "list": "项", "marquee": "子内容", "multicard": "基础", "orderList": "订单中心",
	"postNav": "前一篇", "pricingtoggle": "99", "productBrands": "SONIC", "productCategories": "耳机",
	"productNav": "旗舰耳机", "productSelector": "颜色", "productSpecs": "32Ω", "productTabs": "推荐好物",
	"progress": "完成度", "quote": "引用内容", "sidebarcollapse": "后台", "slider": "子内容", "statcard": "24,800",
	"stepper": "确认", "table": "甲", "tabs": "子内容", "text": "正文", "timeline": "灵感", "treemenu": "产品",
}

var componentControls = map[string]string{
	"ditherbg": "canvas.sky-dbg-canvas", "miniCart": "summary.sky-minicart-trigger", "scramble": ".sky-scr-text",
	"arcgallery": ".sky-ag-item img", "compareimage": ".sky-ci-handle", "countdown": ".cd-item",
	"counter": ".sky-counter-value", "dockmenu": ".sky-dock-link", "fabmenu": "summary", "gallery": "img",
	"hamburger": "summary", "icon": "svg", "image": ".sky-image-media", "imagecarousel": ".sky-imgcarousel-img",
	"nav": ".sky-nav-burger, a[href]", "productGallery": "[data-pg-main]", "productHotspot": "[data-ph-dot]",
	"productList": ".sky-product-list-price", "rating": ".sky-star svg", "searchResults": "input[name=q]",
	"shapedivider": "svg", "social_buttons": ".sky-social-btn", "userForms": "input[type=password]",
	"video": ".sky-video-play", "audio": "[data-audio-player] [data-au-toggle]",
}

var interactionTypes = strings.Fields(`accordion faq hamburger fabmenu sidebarcollapse treemenu dialog bottomsheet
	tabs compareimage filterchips matrixdigits genevapager pricingtoggle multicard productGallery productSelector productHotspot cookiebanner form slider imagecarousel`)

type componentSample struct {
	typ, mode string
	width     int64
	audit     browser.QualityReport
}

type contrastStats struct {
	measured, unchecked, probed int
}

func jsq(raw string) string {
	encoded, _ := json.Marshal(raw)
	return string(encoded)
}

// browserOriginContent / browserOriginCollections 把契约样本的外部媒体地址换成本机测试源。
type browserOriginContent struct {
	core.ContentResolver
	origin string
}

func (c browserOriginContent) ResolveString(field string) (string, error) {
	value, err := c.ContentResolver.ResolveString(field)
	return strings.ReplaceAll(value, "https://example.test/", c.origin), err
}

// 商品列表优先读取独立的商品端口，也要使用本地图片并保留筛选和结构声明。
type browserOriginProducts struct {
	commerceport.ProductDataSource
	origin string
}

func (p browserOriginProducts) ResolveCollection(ctx context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	return browserOriginCollections{p.ProductDataSource, p.origin}.ResolveCollection(ctx, source, filter)
}

type browserOriginCollections struct {
	core.CollectionResolver
	origin string
}

func (c browserOriginCollections) ResolveCollection(ctx context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	rows, err := c.CollectionResolver.ResolveCollection(ctx, source, filter)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		replaceExampleOrigin(row, c.origin)
	}
	return rows, nil
}

func replaceExampleOrigin(value any, origin string) {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if text, ok := item.(string); ok {
				typed[key] = strings.ReplaceAll(text, "https://example.test/", origin)
			} else {
				replaceExampleOrigin(item, origin)
			}
		}
	case []string:
		for i, item := range typed {
			typed[i] = strings.ReplaceAll(item, "https://example.test/", origin)
		}
	case []any:
		for i, item := range typed {
			if text, ok := item.(string); ok {
				typed[i] = strings.ReplaceAll(text, "https://example.test/", origin)
			} else {
				replaceExampleOrigin(item, origin)
			}
		}
	}
}

func compileComponentSample(t *testing.T, f templateFieldFixture, ctx *core.RenderContext, common []CompileOption, mode CompileMode, origin string) *CompiledPage {
	t.Helper()
	typ := f.typ
	doc := strings.ReplaceAll(fixtureDoc(f), "https://example.test/", origin)
	page := frontendPage(t, "["+doc+"]")
	collector := &DegradeCollector{}
	options := append(append([]CompileOption{}, common...), WithCompileMode(mode), WithDegradeCollector(collector),
		WithContext(t.Context()), WithProjectID(ctx.ProjectID), WithLanguage(ctx.Lang), WithLocaleLinks(ctx.Locales),
		WithCurrentPath(ctx.CurrentPath), WithContentResolver(ctx.Content), WithCollectionResolver(ctx.Collection),
		WithRenderAttachment(commerceport.ProductOption(commerceport.ProductFromContext(ctx))), WithBlockResolver(ctx.Block), WithNavigationResolver(ctx.Navigation),
		WithRenderAttachment(commerceport.CheckoutOption(commerceport.CheckoutCountriesFromContext(ctx))), WithArchiveEntity("product", "product-1"))
	compiled, err := Compile(page, options...)
	if err != nil {
		t.Fatalf("%s %s 编译失败: %v", typ, mode, err)
	}
	if strings.TrimSpace(compiled.HTML) == "" || len(collector.Items()) != 0 {
		t.Fatalf("%s %s 输出为空或降级：%v", typ, mode, collector.Items())
	}

	return compiled
}

// TestBuilderComponentBrowser 以生产注册表为清单，验证预览、发布和各视口的独立组件输出。
func TestBuilderComponentBrowser(t *testing.T) {
	var mu sync.Mutex
	pages := map[string][]byte{}
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, "/media/") {
			switch {
			case strings.HasSuffix(path, ".mp4"):
				w.Header().Set("Content-Type", "video/mp4")
			case strings.HasSuffix(path, ".vtt"):
				w.Header().Set("Content-Type", "text/vtt")
				_, _ = w.Write([]byte("WEBVTT\n\n"))
			default:
				w.Header().Set("Content-Type", "image/svg+xml")
				_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320"><rect width="480" height="320" fill="#d9e8ea"/><circle cx="240" cy="160" r="90" fill="#355b83"/></svg>`))
			}
			return
		}
		if strings.HasPrefix(path, "/static/img/") {
			name := filepath.Base(strings.TrimPrefix(path, "/static/img/"))
			data, err := os.ReadFile(filepath.Join("../../internal/templates/static/img", name))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(data)
			return
		}
		if strings.HasPrefix(path, "/api/site/") {
			var data any
			switch {
			case path == "/api/site/user/session":
				data = map[string]any{"authenticated": false, "subject": ""}
			case path == "/api/site/cart/ui/count", path == "/api/site/cart/ui", path == "/api/site/cart/ui/state",
				path == "/api/site/cart/ui/summary", path == "/api/site/product/purchase-options":
				// 按真实片段标记激活控件，不能将读取失败时的重试按钮作为正常首屏采样。
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				body := "<p>购物车为空</p>"
				switch path {
				case "/api/site/cart/ui/count":
					body = "0"
				case "/api/site/cart/ui/state":
					body = `<span data-cart-state data-cart-total="0" data-cart-currency="CNY" data-cart-empty="true" data-cart-can-checkout="false"></span>`
				case "/api/site/product/purchase-options":
					body = `<section data-purchase-facts><label data-purchase-quantity>购买数量<input type="number" name="quantity" min="1" value="1" required></label></section>`
				}
				if _, err := w.Write([]byte(body)); err != nil {
					t.Error(err)
				}
				return
			case path == "/api/site/cart":
				data = map[string]any{"items": []any{}, "itemCount": 0, "total": 0, "empty": true, "currency": "CNY"}
			case path == "/api/site/checkout/payment-methods":
				data = []any{}
			case strings.HasPrefix(path, "/api/site/product/catalog"):
				data = map[string]any{"items": []any{map[string]any{"id": "row-1", "name": "示例商品", "url": "/shop/p1",
					"price": 9900, "maxPrice": 9900, "images": []any{serverURL + "/media/p.jpg"}}}, "page": 1, "pageSize": 12, "total": 1}
			case strings.HasPrefix(path, "/api/site/product/variants"):
				data = []any{map[string]any{"id": "v1", "known": true, "enabled": true, "price": 9900, "available": 10},
					map[string]any{"id": "v2", "known": true, "enabled": true, "price": 10900, "available": 7}}
			case strings.HasPrefix(path, "/api/site/search"):
				data = map[string]any{"articles": []any{}, "products": []any{}}
			default:
				http.NotFound(w, r)
				return
			}
			encoded, err := json.Marshal(map[string]any{"code": 200, "data": data})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-CSRF-Token", "fixture")
			_, _ = w.Write(encoded)
			return
		}
		mu.Lock()
		body, ok := pages[path]
		mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(body)
	}))
	defer server.Close()
	serverURL = server.URL
	origin := serverURL + "/media/"

	types := core.Types()
	if len(types) == 0 {
		t.Fatal("组件注册表为空")
	}
	common := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t))}
	compilePage := func(t *testing.T, rootJSON, name string) {
		t.Helper()
		rootJSON = strings.ReplaceAll(rootJSON, "https://example.test/", origin)
		page := frontendPage(t, rootJSON)
		collector := &DegradeCollector{}
		options := append(append([]CompileOption{}, common...), WithCompileMode(CompileModePublish),
			WithDegradeCollector(collector), WithContext(t.Context()))
		compiled, err := Compile(page, options...)
		if err != nil {
			t.Fatalf("%s 编译失败: %v", name, err)
		}
		if len(collector.Items()) != 0 {
			t.Fatalf("%s 出现降级: %v", name, collector.Items())
		}
		mu.Lock()
		pages["/"+name] = []byte(renderOrFatal(t, compiled))
		mu.Unlock()
	}
	// 先编译两种模式，再由同一次浏览器运行逐页验收。
	for _, typ := range types {
		t.Run(typ, func(t *testing.T) {
			f := browserFixture(t, typ)
			for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
				ctx := fieldContractContext()
				if f.mutate != nil {
					f.mutate(ctx)
				}
				// 契约样本里的媒体地址统一指向本机测试源，避免浏览器访问外部域。
				if ctx.Content != nil {
					ctx.Content = browserOriginContent{ContentResolver: ctx.Content, origin: origin}
				}
				if products := commerceport.ProductFromContext(ctx); products != nil {
					commerceport.SetProduct(ctx, browserOriginProducts{products, origin})
				}
				if ctx.Collection != nil {
					ctx.Collection = browserOriginCollections{CollectionResolver: ctx.Collection, origin: origin}
				}
				compiled := compileComponentSample(t, f, ctx, common, mode, origin)
				mu.Lock()
				pages["/"+typ+"-"+string(mode)+".html"] = []byte(renderOrFatal(t, compiled))
				mu.Unlock()
			}
		})
	}
	compilePage(t, `[{"id":"clip-a","type":"core.video","props":{"url":"https://example.test/v1.mp4","poster":"https://example.test/p.jpg","lightbox":true}},
		{"id":"clip-b","type":"core.video","props":{"url":"https://example.test/v2.mp4","poster":"https://example.test/p2.jpg","lightbox":true}}]`, "_composition.html")
	if t.Failed() {
		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: serverURL, Headless: true, Hover: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	evidence := os.Getenv("GOWP_TEST_EVIDENCE")
	var hiddenSlots int
	var samples []componentSample
	var contrast contrastStats
	interactions := map[string]int{}
	for _, width := range []int64{375, 768, 1440} {
		if err := s.Do(chromedp.EmulateViewport(width, 900)); err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"publish", "preview"} {
			for _, typ := range types {
				name := strings.TrimPrefix(typ, "core.")
				label := typ + "-" + mode + "-" + fmt.Sprint(width)
				if err := s.Navigate(serverURL + "/" + typ + "-" + mode + ".html"); err != nil {
					t.Errorf("%s 打开失败: %v", label, err)
					continue
				}
				if err := s.WaitFor(`(() => document.fonts.status === 'loaded' &&
					!document.querySelector('[data-site-read][aria-busy=true], [data-read-src][aria-busy=true]') &&
					!document.getAnimations().some(a => a.timeline === document.timeline && a.playState === 'running' &&
						a.effect.getTiming().iterations !== Infinity))()`, 4*time.Second); err != nil {
					t.Errorf("%s 未稳定: %v", label, err)
					continue
				}
				notice, err := browser.Eval[int](s, "document.querySelectorAll('.sky-preview-notice').length")
				if err != nil || notice != map[bool]int{true: 1, false: 0}[mode == "preview"] {
					t.Errorf("%s 预览提示数量异常: %d %v", label, notice, err)
				}
				if errors, err := browser.Eval[int](s, "document.querySelectorAll('[data-site-error], [data-read-retry], [data-user-retry]:not([hidden])').length"); err != nil || errors != 0 {
					t.Errorf("%s 动态读取失败: %d %v", label, errors, err)
				}
				if mode == "publish" {
					ready := ""
					switch typ {
					case "core.addToCart":
						ready = `[data-add-to-cart] [data-cart-submit]:enabled`
					case "core.userForms":
						ready = `[data-user-section]:not([hidden]) [data-user-fields]:enabled`
					case "core.checkoutForm":
						ready = `[data-cart-state-reader] [data-cart-state]`
					}
					if ready != "" {
						if err := s.WaitFor("!!document.querySelector("+jsq(ready)+")", 3*time.Second); err != nil {
							t.Errorf("%s 访客表单未就绪: %v", label, err)
						}
					}
				}
				rootSelector := ".sky-c-n1"
				if typ == "core.layoutSlot" {
					rootSelector = ".sky-c-n1-b-block-heading"
				}
				if roots, err := browser.Eval[int](s, "document.querySelectorAll("+jsq(rootSelector)+").length"); err != nil || roots != 1 {
					t.Errorf("%s 组件根数量异常: %d %v", label, roots, err)
					continue
				}
				if overflow, err := browser.Eval[bool](s, "document.documentElement.scrollWidth <= innerWidth + 1"); err != nil || !overflow {
					t.Errorf("%s 整页横向溢出: %v", label, err)
				}
				if err := s.WaitFor(`(() => Array.from(document.images).every(img => {
					const rect = img.getBoundingClientRect();
					return !rect.width || !rect.height || rect.top >= innerHeight || rect.bottom <= 0 ||
						!img.checkVisibility({visibilityProperty:true, opacityProperty:true}) || (img.complete && img.naturalWidth > 0);
				}))()`, 3*time.Second); err != nil {
					t.Errorf("%s 图片未加载: %v", label, err)
				}
				if unique, err := browser.Eval[bool](s, `(() => {
					const ids = Array.from(document.querySelectorAll('[id]'), el => el.id).filter(Boolean);
					return new Set(ids).size === ids.length;
				})()`); err != nil || !unique {
					t.Errorf("%s 组件生成了重复 ID", label)
				}
				// 插槽是隐藏的替换标记，本身不提供可见内容。
				if typ == "core.slot" {
					if ok, err := browser.Eval[bool](s, `(() => {const el=document.querySelector('.sky-c-n1[data-sky-slot="title"]');return el?.hidden && !el.getClientRects().length;})()`); err != nil || !ok {
						t.Errorf("%s 插槽名称或隐藏状态错误 %v", label, err)
					} else {
						hiddenSlots++
					}
					continue
				}
				// 首屏懒加载图片在解码前可能仍是零尺寸，不能在图片组件上按隐藏项跳过。
				if typ == "core.image" || typ == "core.gallery" {
					if err := s.WaitFor(`Array.from(document.images).some(img=>img.complete && img.naturalWidth > 0 && img.getBoundingClientRect().height > 0)`, 3*time.Second); err != nil {
						t.Errorf("%s 首图不可见: %v", label, err)
					}
				}
				assertComponentContent(t, s, typ, name, width, rootSelector, label)
				host, items := "body", rootSelector
				switch typ {
				case "core.cookiebanner":
					host, items = rootSelector, ".sky-cb-text"
				case "core.fabmenu":
					host, items = rootSelector, ".sky-fab-main"
				}
				audit, err := s.InspectQualityWith(host, items, ".btn-primary", nil, name == "spacer")
				if err != nil || audit.Coverage["space"] < 1 {
					t.Errorf("%s 视觉采样为空: %v", label, err)
					continue
				}
				if evidence != "" {
					if png, err := s.Screenshot(); err == nil {
						browser.SavePNG(t, filepath.Join(evidence, "current", "builder"), label, png)
					}
				}
				samples = append(samples, componentSample{typ: typ, mode: mode, width: width, audit: audit})
				if mode != "publish" {
					continue
				}
				base, err := auditContrast(t, s, label, rootSelector)
				if err != nil {
					t.Errorf("%s 对比度测量失败: %v", label, err)
				}
				contrast.measured += base.measured
				contrast.unchecked += base.unchecked
				contrast.probed += base.probed
				if runInteraction(t, s, name, label) {
					interactions[typ]++
				}
			}
		}
	}
	if err := compositionCheck(t, s); err != nil {
		t.Errorf("多浮层组合验收失败: %v", err)
	}
	for _, sample := range samples {
		sample.audit.LogQuality(t, sample.typ, sample.width, sample.mode,
			"builder/"+sample.typ+"-"+sample.mode+"-"+fmt.Sprint(sample.width)+".png")
	}
	if hiddenSlots != 6 {
		t.Errorf("隐藏插槽验证不完整 %d/6", hiddenSlots)
	}
	if len(samples) != (len(types)-1)*6 {
		t.Fatalf("视觉样本不完整：%d/%d", len(samples), (len(types)-1)*6)
	}
	// 对比度只对带文字的交互控件测量；图标按钮的可访问名由 a11y 审计负责。
	if contrast.measured < 80 || contrast.probed < 40 {
		t.Fatalf("交互文字对比度覆盖面不足：测量 %d、控件 %d、需复核 %d", contrast.measured, contrast.probed, contrast.unchecked)
	}
	for _, name := range interactionTypes {
		if interactions["core."+name] != 3 {
			t.Errorf("%s 未完成三个视口的发布交互", name)
		}
	}
	stats, err := json.Marshal(map[string]any{"types": len(types), "samples": len(samples), "interactions": interactions,
		"contrast": map[string]int{"measured": contrast.measured, "probed": contrast.probed, "unchecked": contrast.unchecked}})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("BUILDER-SWEEP %s", stats)
}

func assertComponentContent(t *testing.T, s *browser.Session, typ, name string, width int64, rootSelector, label string) {
	t.Helper()
	if want := componentTexts[name]; want != "" {
		ok, err := browser.Eval[bool](s, fmt.Sprintf(`document.querySelector(%s).innerText.includes(%s)`, jsq(rootSelector), jsq(want)))
		if err != nil || !ok {
			t.Errorf("%s 缺少样本内容 %q: %v", label, want, err)
		}
		return
	}
	if name == "spacer" {
		height, err := browser.Eval[float64](s, "document.querySelector('.sky-c-n1').offsetHeight")
		want := map[int64]float64{375: 24, 768: 48, 1440: 80}[width]
		if err != nil || height != want {
			t.Errorf("%s 间隔高度 %v，预期 %v: %v", label, height, want, err)
		}
		return
	}
	if selector := componentControls[name]; selector != "" {
		expr := fmt.Sprintf(`(() => {
			const root = document.querySelector(%s);
			const els = root.matches(%s) ? [root] : Array.from(root.querySelectorAll(%s));
			return els.some(el => el.checkVisibility({visibilityProperty:true, opacityProperty:true}) &&
				el.getBoundingClientRect().width > 0 && el.getBoundingClientRect().height > 0);
		})()`, jsq(rootSelector), jsq(selector), jsq(selector))
		ok, err := browser.Eval[bool](s, expr)
		if err != nil || !ok {
			t.Errorf("%s 缺少可见控件 %s: %v", label, selector, err)
		}
		return
	}
	t.Errorf("%s 缺少组件内容契约", label)
}

// auditContrast 测量带文字交互控件的默认与悬停对比度；悬停才展开的子菜单不算可测样本。
func auditContrast(t *testing.T, s *browser.Session, label, rootSelector string) (contrastStats, error) {
	t.Helper()
	var stats contrastStats
	_ = s.MoveMouse(0, 0)
	targets := fmt.Sprintf(`Array.from(document.querySelector(%s).querySelectorAll(':is(a,button,summary,input[type=submit],input[type=button],label)')).filter(el => el.checkVisibility({visibilityProperty:true,opacityProperty:true}) && el.getBoundingClientRect().width > 0 && el.getBoundingClientRect().height > 0 && el.innerText.trim())`, jsq(rootSelector))
	count, err := browser.Eval[int](s, "(() => "+targets+".length)()")
	if err != nil {
		return stats, err
	}
	if count > 6 {
		count = 6
	}
	clear := func() {
		_, _ = browser.Eval[bool](s, `(() => { document.querySelectorAll('[data-audit-contrast]').forEach(n => n.removeAttribute('data-audit-contrast')); return true; })()`)
	}
	for i := 0; i < count; i++ {
		ok, err := browser.Eval[bool](s, fmt.Sprintf(`(() => {
			const el = %s[%d];
			if (!el) return false;
			document.querySelectorAll('[data-audit-contrast]').forEach(n => n.removeAttribute('data-audit-contrast'));
			el.setAttribute('data-audit-contrast', '');
			el.scrollIntoView({block:'center', inline:'center'});
			return true;
		})()`, targets, i))
		if err != nil || !ok {
			continue
		}
		base, err := s.InspectVisual("[data-audit-contrast]", "label", false)
		if err != nil {
			clear()
			return stats, err
		}
		hidden := false
		for _, detail := range base.Errors {
			hidden = hidden || strings.Contains(detail, "不可见")
		}
		if hidden {
			clear()
			stats.unchecked++
			t.Logf("对比度复核 %s 控件[%d] %v %v", label, i, base.Errors, base.Review)
			continue
		}
		if len(base.Errors) > 0 {
			t.Errorf("%s 交互文字默认态不可读：%v", label, base.Errors)
		}
		if base.Measured == 0 && len(base.Review) > 0 {
			stats.unchecked++
			t.Logf("对比度复核 %s 控件[%d] %v %v", label, i, base.Errors, base.Review)
		}
		stats.measured += base.Measured
		if hoverErr := s.Hover("[data-audit-contrast]", 2*time.Second); hoverErr != nil {
			clear()
			_ = s.MoveMouse(0, 0)
			continue
		}
		// 悬停过渡（背景色/文字色）结束后再测；中途取样会把插值色当成最终对比度。
		_ = s.WaitFor(`!document.getAnimations().some(a=>a.timeline===document.timeline && a.playState==='running' && a.effect.getTiming().iterations!==Infinity)`, 2*time.Second)
		hover, err := s.InspectVisual("[data-audit-contrast]", "label", false)
		clear()
		_ = s.MoveMouse(0, 0)
		if err != nil {
			return stats, err
		}
		if len(hover.Errors) > 0 {
			t.Errorf("%s 交互文字悬停态不可读：%v", label, hover.Errors)
		}
		stats.measured += hover.Measured
		stats.probed++
	}
	return stats, nil
}

func clickJS(s *browser.Session, selector string, last bool) error {
	index := "0"
	if last {
		index = "els.length - 1"
	}
	result, err := s.ClickExpr(fmt.Sprintf(`(() => {
		const els = document.querySelectorAll(%s);
		if (!els.length) return 'not-found';
		els[%s].click();
		return 'clicked';
	})()`, jsq(selector), index))
	if err != nil {
		return err
	}
	if result != "clicked" {
		return fmt.Errorf("%s 未找到", selector)
	}
	return nil
}

func runInteraction(t *testing.T, s *browser.Session, name, label string) bool {
	t.Helper()
	wait := func(expr, what string) bool {
		t.Helper()
		if err := s.WaitFor(expr, 2*time.Second); err != nil {
			t.Errorf("%s %s 未达成: %v", label, what, err)
			return false
		}
		return true
	}
	key := func(code string) { _ = s.Do(chromedp.KeyEvent(code)) }
	switch name {
	case "accordion", "faq", "hamburger", "fabmenu", "sidebarcollapse", "treemenu":
		opened, err := browser.Eval[bool](s, "document.querySelector('details')?.open === true")
		if err != nil {
			t.Errorf("%s 读取折叠状态失败: %v", label, err)
			return false
		}
		if err := clickJS(s, "details summary", false); err != nil {
			t.Errorf("%s 点击折叠项失败: %v", label, err)
			return false
		}
		return wait(fmt.Sprintf("document.querySelector('details').open === %t", !opened), "折叠切换")
	case "dialog", "bottomsheet":
		trigger := "[data-dialog-open]"
		if name == "bottomsheet" {
			trigger = "[data-sheet-open]"
		}
		if err := clickJS(s, trigger, false); err != nil {
			t.Errorf("%s 打开弹层失败: %v", label, err)
			return false
		}
		if !wait("!!document.querySelector('dialog[open]')", "弹层打开") {
			return false
		}
		key(kb.Escape)
		return wait("!document.querySelector('dialog[open]')", "Esc 关闭")
	case "tabs":
		if err := clickJS(s, ".sky-tabs-tab", true); err != nil {
			t.Errorf("%s 切换页签失败: %v", label, err)
			return false
		}
		if !wait("document.querySelector('#sky-tabs-panel-n1-1')?.offsetHeight > 0 && !document.querySelector('#sky-tabs-panel-n1-0')?.offsetHeight", "切到第二页") {
			return false
		}
		key(kb.ArrowLeft)
		return wait("document.querySelector('#sky-tabs-panel-n1-0')?.offsetHeight > 0", "方向键回退")
	case "compareimage":
		if err := s.Do(chromedp.Focus(chromedp.CSS("input.sky-ci-range")), chromedp.KeyEvent(kb.ArrowRight)); err != nil {
			t.Errorf("%s 键盘操作对比滑块失败: %v", label, err)
			return false
		}
		return wait(`document.querySelector('input.sky-ci-range')?.value === '41' &&
			document.querySelector('[data-compare-image]').style.getPropertyValue('--sky-ci-pos') === '41%'`, "对比位置更新")
	case "filterchips":
		if err := clickJS(s, ".sky-chip", true); err != nil {
			t.Errorf("%s 点击筛选标签失败: %v", label, err)
			return false
		}
		return wait(`document.querySelectorAll('.sky-chip')[1]?.getAttribute('aria-pressed') === 'true' &&
			document.querySelectorAll('input[name=tag]').length === 2`, "筛选选择")
	case "matrixdigits":
		if err := clickJS(s, "[data-md-idx]", true); err != nil {
			t.Errorf("%s 切换读数失败 %v", label, err)
			return false
		}
		return wait(`document.querySelector('[data-md-idx="1"]')?.getAttribute('aria-pressed')==='true'`, "点阵读数切换")
	case "genevapager":
		if err := clickJS(s, "[data-gp-dot]", true); err != nil {
			t.Errorf("%s 切换页卡失败 %v", label, err)
			return false
		}
		return wait(`document.querySelector('[data-gp-cur]')?.textContent==='03'`, "机械页卡切换")
	case "pricingtoggle":
		if err := clickJS(s, ".sky-pt-btn", true); err != nil {
			t.Errorf("%s 切换年付失败: %v", label, err)
			return false
		}
		if !wait("document.querySelector('.sky-pt-amount')?.textContent === '¥990'", "年付价格") {
			return false
		}
		if err := clickJS(s, ".sky-pt-btn", false); err != nil {
			return false
		}
		return wait("document.querySelector('.sky-pt-amount')?.textContent === '¥99'", "月付价格")
	case "multicard":
		if err := clickJS(s, ".sky-mc-card", true); err != nil {
			t.Errorf("%s 选择卡片失败: %v", label, err)
			return false
		}
		return wait("document.querySelectorAll('.sky-mc-check')[1]?.checked === true", "卡片选中")
	case "productGallery":
		if err := clickJS(s, "[data-pg-thumb]", true); err != nil {
			t.Errorf("%s 切换图集失败: %v", label, err)
			return false
		}
		if !wait("document.querySelector('[data-pg-main]')?.getAttribute('src')?.endsWith('/media/b.jpg')", "主图切换") {
			return false
		}
		if err := clickJS(s, "[data-pg-open]", false); err != nil {
			return false
		}
		if !wait("document.querySelector('[data-pg-dialog]')?.open === true", "放大查看") {
			return false
		}
		key(kb.Escape)
		return wait("document.querySelector('[data-pg-dialog]')?.open !== true", "Esc 关闭放大")
	case "productSelector":
		if err := clickJS(s, ".sky-selector-values label", true); err != nil {
			t.Errorf("%s 选择规格失败: %v", label, err)
			return false
		}
		return wait(`(() => {
			const a = document.querySelector('[data-variant-row="v1"]'), b = document.querySelector('[data-variant-row="v2"]');
			return b && b.offsetParent !== null && b.innerText.includes('库存充足') && a && a.offsetParent === null;
		})()`, "规格联动")
	case "productHotspot":
		if err := clickJS(s, "[data-ph-close]", false); err != nil {
			t.Errorf("%s 关闭热区浮窗失败: %v", label, err)
			return false
		}
		if !wait("document.querySelector('[data-ph-dot]')?.getAttribute('aria-expanded') === 'false'", "浮窗关闭") {
			return false
		}
		if err := clickJS(s, "[data-ph-dot]", false); err != nil {
			return false
		}
		return wait("document.querySelector('[data-ph-dot]')?.getAttribute('aria-expanded') === 'true'", "浮窗打开")
	case "cookiebanner":
		if err := clickJS(s, "[data-cookie-choice=reject]", false); err != nil {
			t.Errorf("%s 拒绝 Cookie 失败: %v", label, err)
			return false
		}
		if !wait("!document.querySelector('[data-cookie-banner]') || document.querySelector('[data-cookie-banner]').hidden === true", "Cookie 条隐藏") {
			return false
		}
		// 同一次会话还要访问其他视口；清掉选择，避免后续样本被直接隐藏。
		_, _ = browser.Eval[bool](s, `(() => { localStorage.removeItem('ck'); return true; })()`)
		return true
	case "form":
		invalid, err := browser.Eval[bool](s, "!document.querySelector('#sky-form-n1-name').checkValidity()")
		if err != nil || !invalid {
			t.Errorf("%s 必填校验未生效: %v", label, err)
			return false
		}
		if err := s.Do(chromedp.SendKeys(chromedp.CSS("#sky-form-n1-name"), "周末配送")); err != nil {
			t.Errorf("%s 填写表单失败: %v", label, err)
			return false
		}
		return wait("document.querySelector('#sky-form-n1-name').checkValidity()", "表单校验通过")
	case "slider", "imagecarousel":
		if err := clickJS(s, ".sky-slider-dot, .sky-ifc-dot", true); err != nil {
			t.Errorf("%s 切换轮播失败: %v", label, err)
			return false
		}
		return wait(`(() => {
			const dots = document.querySelectorAll('.sky-slider-dot, .sky-ifc-dot');
			return dots.length > 1 && dots[dots.length - 1].classList.contains('is-active');
		})()`, "轮播切到末页")
	}
	return false
}

// compositionCheck 同一页叠开两个视频灯箱：重扫不重复绑定，Esc 一次只关最上层。
func compositionCheck(t *testing.T, s *browser.Session) error {
	t.Helper()
	if err := s.Navigate(s.BaseURL() + "/_composition.html"); err != nil {
		return err
	}
	if err := s.WaitFor(`document.fonts.status === 'loaded' && document.querySelectorAll('[data-video-lightbox][data-video-lightbox-bound]').length === 2`, 3*time.Second); err != nil {
		return err
	}
	if _, err := browser.Eval[bool](s, `(() => { for (let i = 0; i < 2; i++) { if (window.WBUI?.scan) WBUI.scan(document); } return true; })()`); err != nil {
		return err
	}
	open := func(index int) error {
		_, err := browser.Eval[bool](s, fmt.Sprintf("(() => { document.querySelectorAll('[data-video-lightbox] .sky-video-play')[%d].click(); return true; })()", index))
		return err
	}
	count := func() (int, error) {
		return browser.Eval[int](s, "document.querySelectorAll('[data-sky-video-overlay]').length")
	}
	if err := s.Click(".sky-c-clip-a .sky-video-play", 3*time.Second); err != nil {
		return err
	}
	if err := s.WaitFor("document.querySelectorAll('[data-sky-video-overlay]').length === 1", 2*time.Second); err != nil {
		return err
	}
	if err := open(1); err != nil {
		return err
	}
	if err := s.WaitFor("document.querySelectorAll('[data-sky-video-overlay]').length === 2", 2*time.Second); err != nil {
		return err
	}
	if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
		return err
	}
	if err := s.WaitFor("document.querySelectorAll('[data-sky-video-overlay]').length === 1", 2*time.Second); err != nil {
		return err
	}
	if err := s.Do(chromedp.KeyEvent(kb.Escape)); err != nil {
		return err
	}
	if err := s.WaitFor("document.querySelectorAll('[data-sky-video-overlay]').length === 0", 2*time.Second); err != nil {
		return err
	}
	remaining, err := count()
	if err != nil || remaining != 0 {
		return fmt.Errorf("灯箱未清空: %d %v", remaining, err)
	}
	return nil
}
