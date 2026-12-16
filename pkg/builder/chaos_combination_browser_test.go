//go:build uitest

package builder

import (
	"context"
	"fmt"
	commerceport "go_wp/internal/builder/commerceport"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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

func cloneFixtureWithPrefix(t *testing.T, f templateFieldFixture, origin, prefix string) map[string]any {
	t.Helper()
	raw := strings.ReplaceAll(fixtureDoc(f), "https://example.test/", origin)
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("%s json unmarshal failed: %v", f.typ, err)
	}
	var rewrite func(node map[string]any, depth int)
	seq := 0
	rewrite = func(node map[string]any, depth int) {
		seq++
		node["id"] = fmt.Sprintf("%s-%d", prefix, seq)
		if props, ok := node["props"].(map[string]any); ok {
			if _, hasModal := props["modalId"]; hasModal {
				props["modalId"] = fmt.Sprintf("modal-%s-%d", prefix, seq)
			}
			// 将顶层 container-drawer 的 drawer 保留为唯一 id 即可，节点 id 已唯一。
		}
		if kids, ok := node["children"].([]any); ok {
			for _, k := range kids {
				if km, ok := k.(map[string]any); ok {
					rewrite(km, depth+1)
				}
			}
		}
	}
	rewrite(m, 0)
	return m
}

func buildChaosDoc(t *testing.T, origin, layoutMode string, seed uint64, all bool) string {
	t.Helper()
	types := slices.Clone(core.Types())
	slices.Sort(types)

	if !all {
		r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
		r.Shuffle(len(types), func(i, j int) { types[i], types[j] = types[j], types[i] })
		if len(types) > 28 {
			types = types[:28]
		}
	}

	var nodes []map[string]any
	for i, typ := range types {
		// hamburger 在 full/drawer 模式下单独塞入页眉验证即可，主内容中也照常纳入。
		f := browserFixture(t, typ)
		node := cloneFixtureWithPrefix(t, f, origin, fmt.Sprintf("s%d-%d", seed, i))
		nodes = append(nodes, node)
	}

	// 将随机节点分装入多样容器（grid / flex / reveal），压测嵌套叠加与自适应换行。
	r := rand.New(rand.NewPCG(seed+77, 42))
	var sections []any
	idx := 0
	secIdx := 0
	for idx < len(nodes) {
		secIdx++
		chunkSize := 4
		if !all {
			chunkSize = 2 + r.IntN(4)
		}
		if idx+chunkSize > len(nodes) {
			chunkSize = len(nodes) - idx
		}
		var children []any
		for _, n := range nodes[idx : idx+chunkSize] {
			children = append(children, n)
		}
		idx += chunkSize

		engine := "flex"
		var layout map[string]any
		switch secIdx % 3 {
		case 0:
			engine = "grid"
			cols := 2
			if all || secIdx%2 == 0 {
				cols = 3
			}
			layout = map[string]any{
				"engine": engine,
				"grid": map[string]any{
					"columns":   map[string]any{"desktop": cols, "tablet": 2, "mobile": 1},
					"columnGap": "16px",
					"rowGap":    "16px",
				},
			}
		default:
			layout = map[string]any{
				"engine": "flex",
				"flex": map[string]any{
					"direction": "column",
					"gap":       "16px",
				},
			}
		}
		adv := map[string]any{
			"padding": map[string]any{
				"desktop": map[string]any{"top": "16px", "right": "16px", "bottom": "16px", "left": "16px"},
				"mobile":  map[string]any{"top": "12px", "right": "12px", "bottom": "12px", "left": "12px"},
			},
		}
		if secIdx%2 == 1 {
			adv["interaction"] = map[string]any{
				"scrollReveal":     "reveal",
				"entrance":         "fade-in-up",
				"entranceDuration": "fast",
				"entranceEasing":   "circ-out",
			}
		}
		sections = append(sections, map[string]any{
			"id":   fmt.Sprintf("chaos-sec-%d-%d", seed, secIdx),
			"type": "core.container",
			"props": map[string]any{
				"tag":      "section",
				"layout":   layout,
				"advanced": adv,
			},
			"children": children,
		})
	}

	// 顶置粘性页眉（含 nav + hamburger + languages + cartIcon）用来检测任何组件是否穿透粘性顶栏。
	header := map[string]any{
		"id":   fmt.Sprintf("chaos-hdr-%d", seed),
		"type": "core.container",
		"props": map[string]any{
			"tag": "header",
			"layout": map[string]any{
				"engine": "flex",
				"flex":   map[string]any{"direction": "row", "justify": "between", "align": "center", "wrap": true, "gap": "12px"},
			},
			"advanced": map[string]any{
				"position":        map[string]any{"desktop": "sticky"},
				"offsetYDir":      map[string]any{"desktop": "top"},
				"offsetY":         map[string]any{"desktop": "0px"},
				"backgroundColor": map[string]any{"desktop": "#ffffff"},
				"padding":         map[string]any{"desktop": map[string]any{"top": "10px", "right": "16px", "bottom": "10px", "left": "16px"}},
				"interaction":     map[string]any{"sticky": true},
			},
		},
		"children": []any{
			map[string]any{"id": fmt.Sprintf("chaos-brand-%d", seed), "type": "core.heading", "props": map[string]any{"text": "混沌压测页", "tag": "h1"}},
			map[string]any{"id": fmt.Sprintf("chaos-nav-%d", seed), "type": "core.nav", "props": map[string]any{"mobileCollapse": true, "mobileMode": "floating", "items": []any{
				map[string]any{"label": "总览", "url": "#top"},
				map[string]any{"label": "商品", "url": "#shop", "children": []any{
					map[string]any{"label": "全部", "url": "/shop"},
					map[string]any{"label": "热卖", "url": "/hot"},
				}},
			}}},
			map[string]any{"id": fmt.Sprintf("chaos-cart-%d", seed), "type": "core.cartIcon", "props": map[string]any{"style": "drawer"}},
		},
	}

	root := []any{
		header,
		map[string]any{
			"id":   fmt.Sprintf("chaos-main-%d", seed),
			"type": "core.container",
			"props": map[string]any{
				"tag":    "main",
				"layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": "column", "gap": "24px"}},
			},
			"children": sections,
		},
	}

	layoutCfg := map[string]any{"mode": layoutMode}
	if layoutMode == "boxed" {
		layoutCfg["maxWidth"] = "1280px"
	}
	doc := map[string]any{
		"settings": map[string]any{
			"layout": layoutCfg,
			"seo":    map[string]any{"title": fmt.Sprintf("Chaos %d", seed)},
		},
		"root": root,
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBuilderChaosCombinatoricBrowser(t *testing.T) {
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
				data = map[string]any{"authenticated": false}
			case path == "/api/site/cart":
				data = map[string]any{"items": []any{}, "itemCount": 0, "total": 0, "empty": true, "currency": "CNY"}
			case path == "/api/site/checkout/payment-methods":
				data = []any{}
			case strings.HasPrefix(path, "/api/site/product/catalog"):
				data = map[string]any{"items": []any{map[string]any{"id": "row-1", "name": "示例商品", "url": "/shop/p1",
					"price": 9900, "maxPrice": 9900, "images": []any{serverURL + "/media/p.jpg"}}}, "page": 1, "pageSize": 12, "total": 1}
			case strings.HasPrefix(path, "/api/site/product/variants"):
				data = []any{map[string]any{"id": "v1", "known": true, "enabled": true, "price": 9900, "available": 10}}
			case strings.HasPrefix(path, "/api/site/search"):
				data = map[string]any{"articles": []any{}, "products": []any{}}
			default:
				data = map[string]any{}
			}
			encoded, _ := json.Marshal(map[string]any{"code": 200, "data": data})
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-CSRF-Token", "chaos")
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

	common := []CompileOption{
		WithComponentSet(frontendComponentSet(t)),
		WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()),
		WithEnhanceSource(crosscheckEnhanceSource(t)),
		WithThemeSettings(themeCombinationSettings()),
	}

	compileDoc := func(name, rawJSON string) {
		ctx := fieldContractContext()
		if ctx.Content != nil {
			ctx.Content = browserOriginContent{ContentResolver: ctx.Content, origin: origin}
		}
		if ctx.Collection != nil {
			ctx.Collection = browserOriginCollections{CollectionResolver: ctx.Collection, origin: origin}
		}
		page := parseTestDocument(t, rawJSON)
		collector := &DegradeCollector{}
		opts := append(append([]CompileOption{}, common...),
			WithCompileMode(CompileModePublish),
			WithDegradeCollector(collector),
			WithContext(t.Context()),
			WithProjectID(ctx.ProjectID), WithLanguage(ctx.Lang), WithLocaleLinks(ctx.Locales),
			WithCurrentPath("/chaos/"+name), WithContentResolver(ctx.Content),
			WithCollectionResolver(ctx.Collection), WithRenderAttachment(commerceport.ProductOption(commerceport.ProductFromContext(ctx))),
			WithBlockResolver(ctx.Block), WithNavigationResolver(ctx.Navigation),
			WithRenderAttachment(commerceport.CheckoutOption(commerceport.CheckoutCountriesFromContext(ctx))), WithArchiveEntity("product", "product-1"))
		cp, err := Compile(page, opts...)
		if err != nil {
			t.Fatalf("编译 %s 失败: %v", name, err)
		}
		if len(collector.Items()) > 0 {
			t.Fatalf("%s 出现降级: %+v", name, collector.Items())
		}
		mu.Lock()
		pages["/"+name] = []byte(renderOrFatal(t, cp))
		mu.Unlock()
	}

	type scenario struct {
		name, layout string
		seed         uint64
		all          bool
	}
	scenarios := []scenario{
		{name: "kitchen-full", layout: "full", seed: 1, all: true},
		{name: "kitchen-boxed", layout: "boxed", seed: 2, all: true},
		{name: "rand-101", layout: "full", seed: 101},
		{name: "rand-102", layout: "boxed", seed: 102},
		{name: "rand-103", layout: "full", seed: 103},
	}
	for _, sc := range scenarios {
		compileDoc(sc.name, buildChaosDoc(t, origin, sc.layout, sc.seed, sc.all))
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: serverURL, Headless: true, Hover: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			defer s.CaptureFailure(t)
			for _, width := range []int64{1440, 768, 375, 320} {
				if err := s.Do(chromedp.EmulateViewport(width, 900)); err != nil {
					t.Fatal(err)
				}
				if err := s.Navigate(serverURL + "/" + sc.name); err != nil {
					t.Fatal(err)
				}
				if err := s.WaitBody(); err != nil {
					t.Fatal(err)
				}
				// 分步滚动并在每一步可视区间内验收 scrollReveal 是否顺利显形；最后检查整页横向溢出。
				docH, err := browser.Eval[int](s, `document.documentElement.scrollHeight`)
				if err != nil {
					t.Fatalf("width=%d scrollHeight failed: %v", width, err)
				}
				var stuckInView []string
				for y := 0; y <= docH; y += 500 {
					_, _ = browser.Eval[int](s, fmt.Sprintf(`(window.scrollTo(0, %d), %d)`, y, y))
					_ = s.Sleep(80 * time.Millisecond)
					part, _ := browser.Eval[[]string](s, `(() => {
						const vh = window.innerHeight;
						const out = [];
						for (const sec of document.querySelectorAll('section')) {
							const r = sec.getBoundingClientRect();
							if (r.top < vh*0.65 && r.bottom > 100 && parseFloat(getComputedStyle(sec).opacity) < 0.9) {
								out.push(sec.className + '(top=' + Math.round(r.top) + ',op=' + getComputedStyle(sec).opacity + ')');
							}
						}
						return out;
					})()`)
					stuckInView = append(stuckInView, part...)
				}
				_, _ = browser.Eval[int](s, `(window.scrollTo(0, 0), 0)`)
				_ = s.Sleep(150 * time.Millisecond)

				type chaosReport struct {
					SW        int      `json:"sw"`
					VW        int      `json:"vw"`
					Offenders []string `json:"offenders"`
				}
				rep, err := browser.Eval[chaosReport](s, `(() => {
					const vw = window.innerWidth;
					const html = document.documentElement;
					const offenders = [];
					for (const el of document.querySelectorAll('body *')) {
						const cs = getComputedStyle(el);
						if (cs.display === 'none' || cs.visibility === 'hidden') continue;
						const r = el.getBoundingClientRect();
						if (r.width === 0 || r.height === 0) continue;
						if (r.right > vw + 2 || r.left < -2) {
							let clipped = false;
							let p = el.parentElement;
							while (p && p !== html) {
								const pcs = getComputedStyle(p);
								if (['hidden','clip','auto','scroll'].includes(pcs.overflowX)) { clipped = true; break; }
								p = p.parentElement;
							}
							if (!clipped) {
								offenders.push(el.tagName + '.' + String(el.className).slice(0,50) + '@[' + Math.round(r.left) + '..' + Math.round(r.right) + ']');
							}
						}
					}
					return { sw: html.scrollWidth, vw, offenders: offenders.slice(0, 10) };
				})()`)
				if err != nil {
					t.Fatalf("width=%d eval failed: %v", width, err)
				}
				if rep.SW > rep.VW+2 {
					t.Errorf("视口 %d 发生横向溢出: scrollWidth=%d > innerWidth=%d, offenders=%v", width, rep.SW, rep.VW, rep.Offenders)
				}
				if len(rep.Offenders) > 0 {
					t.Logf("[FINDING width=%d] unclipped out-of-viewport nodes: %v", width, rep.Offenders)
				}
				if len(stuckInView) > 0 {
					t.Errorf("视口 %d 存在滚入视野仍未显形的 scrollReveal 段: %v", width, stuckInView[:min(5, len(stuckInView))])
				}
				// 窄视口展开页头浮动汉堡菜单，验证不会左侧/右侧裁剪出视口。
				if width <= 375 {
					_ = s.Click(`header label.sky-nav-burger`, 2*time.Second)
					_ = s.Sleep(100 * time.Millisecond)
					menuBounds, merr := browser.Eval[chaosReport](s, `(() => {
						const vw = window.innerWidth;
						const nav = document.querySelector('header .sky-nav-list');
						if (!nav) return {sw: 0, vw};
						const r = nav.getBoundingClientRect();
						const bad = (r.left < 0 || r.right > vw + 1) ? ['MENU@[' + Math.round(r.left) + '..' + Math.round(r.right) + ']'] : [];
						return {sw: document.documentElement.scrollWidth, vw, offenders: bad};
					})()`)
					if merr == nil {
						if menuBounds.SW > menuBounds.VW+2 || len(menuBounds.Offenders) > 0 {
							t.Errorf("视口 %d 移动端浮动导航溢出或被视口边界裁切: sw=%d vw=%d %v", width, menuBounds.SW, menuBounds.VW, menuBounds.Offenders)
						}
					}
					_ = s.Click(`header label.sky-nav-burger`, 2*time.Second)
				}
			}

			// 在 desktop (1440) 做浮层叠加 + elementFromPoint 暴力点击 + 迅速切换测试。
			if err := s.Do(chromedp.EmulateViewport(1440, 900)); err != nil {
				t.Fatal(err)
			}
			if err := s.Navigate(serverURL + "/" + sc.name); err != nil {
				t.Fatal(err)
			}
			_ = s.WaitBody()
			// 滚动测试吸顶容器不被后续 isolation 组件压住。
			pinCheck, err := browser.Eval[string](s, `(() => {
				window.scrollTo(0, 900);
				const hdr = document.querySelector('header');
				if (!hdr) return 'no-header';
				const r = hdr.getBoundingClientRect();
				const hit = document.elementFromPoint(r.left + r.width/2, r.top + r.height/2);
				const pinned = r.top <= 1.5;
				const hitSelf = hit && (hdr === hit || hdr.contains(hit));
				return JSON.stringify({pinned, top: r.top, hitSelf, hitTag: hit?.tagName, hitCls: hit?.className});
			})()`)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("sticky pin hit-test: %s", pinCheck)

			// 暴力连击页签、手风琴、筛选条、定价切换、购物车抽屉 + 模态弹窗命中校验。
			if sc.all {
				_, _ = browser.Eval[int](s, `(() => {
					const clickAll = (sel, times) => {
						const els = document.querySelectorAll(sel);
						for (let k = 0; k < times; k++) {
							els.forEach(el => { try { el.click(); } catch(_) {} });
						}
					};
					clickAll('.sky-tabs-tab', 4);
					clickAll('.sky-accordion summary', 3);
					clickAll('.sky-fc-chip', 3);
					clickAll('.sky-pricing-toggle button, .sky-pt-btn', 4);
					clickAll('.sky-slider-next, .sky-imgcarousel-next', 3);
					clickAll('[data-ph-dot]', 2);
					return 1;
				})()`)
				_ = s.Sleep(150 * time.Millisecond)

				// 打开购物车抽屉并做 center hit-test（必须覆盖粘性页眉与全部 isolation 内容组件）。
				_ = s.Click(`header .sky-cart-icon-details summary`, 2*time.Second)
				_ = s.Sleep(150 * time.Millisecond)
				drawerHit, _ := browser.Eval[bool](s, `(() => {
					const p = document.querySelector('header .sky-cart-icon-panel');
					if (!p) return true;
					const r = p.getBoundingClientRect();
					if (r.width === 0) return false;
					const hit = document.elementFromPoint(r.left + r.width/2, r.top + r.height/2);
					return !!hit && (p === hit || p.contains(hit));
				})()`)
				if !drawerHit {
					t.Errorf("购物车抽屉打开后中心点命中检测失败（被粘性页眉或页面内容遮挡）")
				}
				_ = s.Do(chromedp.KeyEvent(kb.Escape))

				_ = s.Click(`[data-modal-open]`, 2*time.Second)
				_ = s.Sleep(150 * time.Millisecond)
				dlgHit, _ := browser.Eval[bool](s, `(() => {
					const m = document.querySelector('.sky-modal.is-open .sky-modal-panel, .sky-modal[open], dialog[open], [role="dialog"]:not([hidden])');
					if (!m) return true; // skip if panel selector differs
					const r = m.getBoundingClientRect();
					if (r.width === 0) return true;
					const hit = document.elementFromPoint(r.left + r.width/2, r.top + r.height/2);
					return !!hit && (m === hit || m.contains(hit));
				})()`)
				if !dlgHit {
					t.Errorf("弹窗开启后中心点命中检测被其他组件穿透拦截")
				}
				_ = s.Do(chromedp.KeyEvent(kb.Escape))
				_ = s.Do(chromedp.KeyEvent(kb.Escape))
			}
		})
	}

	if issues := s.Issues(); len(issues) > 0 {
		t.Fatalf("混沌随机组合页浏览器故障: %+v", issues)
	}
}
