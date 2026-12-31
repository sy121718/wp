package feature

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	producthttp "go_wp/internal/module/product/http"
	"go_wp/pkg/auth"
	"go_wp/pkg/test/browser"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// TestProductSEORealBrowser 使用 Go/chromedp 验证真实 PostgreSQL、pkg/web、Jet 与静态资源下的
// 商品 SEO 独立页（/admin/products/seo）以及分类/品牌编辑页（/admin/product-categories/edit、/admin/product-brands/edit）
// 上的 SEO 只读评分交互、权限裁剪、错误隔离、CSRF 校验与未保存输入保留。
func TestProductSEORealBrowser(t *testing.T) {
	if os.Getenv("GOWP_HTML_UI_BROWSER") != "1" {
		t.Skip("设置 GOWP_HTML_UI_BROWSER=1 运行 SEO 三视口真实浏览器验收")
	}
	if err := auth.Init(auth.Config{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = auth.Close() })

	pageview.SetAdminPort(pageview.AdminPort{
		CSRFToken: func(c *web.Ctx) string {
			token, err := builtin.EnsureCSRFToken(c)
			if err != nil {
				t.Errorf("签发浏览器 CSRF 令牌失败：%v", err)
			}
			return token
		},
		CanAccess: func(c *web.Ctx, path, method string) bool {
			if method != "POST" {
				return false
			}
			switch path {
			case "/api/product/update", "/api/product/seo-score",
				"/api/product/category/seo-score", "/api/product/brand/seo-score":
				return true
			case "/api/product/category/update", "/api/product/brand/update":
				return c.QueryValue("readonly") != "1"
			}
			return false
		},
	})
	t.Cleanup(restoreDefaultProductAdminPort)

	engine, f := newCreateFlowEngine(t, func(c *web.Ctx) {
		c.Set("user_id", int64(1))
		c.Set("username", "product-seo-browser-fixture")
		c.Next()
	}, builtin.CSRFMiddleware(), func(c *web.Ctx) {
		if c.Request().Method == "POST" {
			time.Sleep(120 * time.Millisecond)
		}
		c.Next()
	})
	if engine == nil {
		t.Fatal("SEO 浏览器专项必须使用真实 PostgreSQL")
	}

	p, err := f.svc.Create(t.Context(), &productdto.CreateReq{ProjectID: f.projectID, Name: "浏览器 SEO 商品", Slug: "seo-browser-product"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := f.svc.CreateCategory(t.Context(), &productdto.CreateCategoryReq{ProjectID: f.projectID, Name: "浏览器 SEO 分类", Slug: "seo-browser-category"})
	if err != nil {
		t.Fatal(err)
	}
	brand, err := f.svc.CreateBrand(t.Context(), &productdto.CreateBrandReq{ProjectID: f.projectID, Name: "浏览器 SEO 品牌", Slug: "seo-browser-brand"})
	if err != nil {
		t.Fatal(err)
	}

	beforeProduct, err := f.svc.Get(t.Context(), &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	beforeCategory, err := f.svc.GetCategory(t.Context(), &productdto.GetCategoryReq{ProjectID: f.projectID, ID: category.ID})
	if err != nil {
		t.Fatal(err)
	}
	beforeBrand, err := f.svc.GetBrand(t.Context(), &productdto.GetBrandReq{ProjectID: f.projectID, ID: brand.ID})
	if err != nil {
		t.Fatal(err)
	}
	beforeWrites := map[string]int{}
	for _, table := range []string{"product_outbox_events", "presentation_instances", "presentation_artifacts", "document_snapshots"} {
		beforeWrites[table] = countRows(t, f.db, table, "")
	}

	handle := producthttp.NewProductHandle(producthttp.ProductHandleDeps{Service: f.svc})
	engine.Group("").GET("/admin/products/seo", handle.ProductSEOPage).Name("admin.product.seo")
	engine.Group("").GET("/admin/products/detail", handle.ProductDetailPage).Name("admin.product.detail")
	engine.Group("").GET("/admin/products/edit", handle.ProductEditPage).Name("admin.product.edit")
	engine.Group("").GET("/admin/product-categories", handle.ProductCategoriesPage).Name("admin.product.categories")
	engine.Group("").Page().GET("/admin/product-categories/edit", handle.ProductCategoryEditPage).Name("admin.product.categoriesEdit")
	engine.Group("").GET("/admin/product-brands", handle.ProductBrandsPage).Name("admin.product.brands")
	engine.Group("").Page().GET("/admin/product-brands/edit", handle.ProductBrandEditPage).Name("admin.product.brandsEdit")
	for _, prefix := range []string{"/admin/products", "/admin/product-categories", "/admin/product-brands"} {
		if err := engine.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	mountStaticAssets(engine)

	server := httptest.NewServer(engine)
	defer server.Close()
	assertStaticAssetsServed(t, server)

	cases := []struct {
		kind     string
		path     string
		editPath string
		pageURL  string
		id       string
		autoLoad bool
	}{
		{
			kind: "product", path: "/api/product/seo-score",
			pageURL: fmt.Sprintf("/admin/products/seo?project=%s&product=%s", f.projectID, p.ID),
			id:      p.ID, autoLoad: true,
		},
		{
			kind: "category", path: "/api/product/category/seo-score", editPath: "/api/product/category/update",
			pageURL: fmt.Sprintf("/admin/product-categories/edit?project=%s&id=%s", f.projectID, category.ID),
			id:      category.ID, autoLoad: false,
		},
		{
			kind: "brand", path: "/api/product/brand/seo-score", editPath: "/api/product/brand/update",
			pageURL: fmt.Sprintf("/admin/product-brands/edit?project=%s&id=%s", f.projectID, brand.ID),
			id:      brand.ID, autoLoad: false,
		},
	}

	for _, width := range []int64{375, 768, 1440} {
		t.Run(fmt.Sprintf("%dpx", width), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
			defer cancel()
			s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
			if err != nil {
				t.Fatalf("启动 chromedp 失败: %v", err)
			}
			defer s.Close()
			if err := s.Do(chromedp.EmulateViewport(width, 900)); err != nil {
				t.Fatalf("设置视口 %dpx 失败: %v", width, err)
			}

			for _, tc := range cases {
				t.Run(tc.kind, func(t *testing.T) {
					formSel := fmt.Sprintf(`form[method="post"][action=%q]`, tc.path)
					if tc.autoLoad {
						formSel += `[data-write-auto]`
					}
					btnSel := formSel + ` button[type="submit"]`
					panelSel := formSel + ` [data-product-seo-panel]`
					statusSel := formSel + ` [data-write-status]`
					editSel := fmt.Sprintf(`form[method="post"][action=%q]`, tc.editPath)

					if err := s.Navigate(server.URL + tc.pageURL); err != nil {
						t.Fatalf("导航 %s 失败: %v", tc.pageURL, err)
					}
					if err := s.WaitFor(fmt.Sprintf(`(() => { const b = document.querySelector(%q); return !!b && !b.hidden; })()`, btnSel), 10*time.Second); err != nil {
						t.Fatalf("等待 SEO 提交按钮失败: %v", err)
					}

					// 商品独立页自动评分，分类与品牌只有手动评分。
					if tc.autoLoad {
						if err := s.WaitFor(fmt.Sprintf(`(() => { const f = document.querySelector(%q); return !!f && !!document.querySelector(%q) && !f.hasAttribute('aria-busy') && !document.querySelector(%q).disabled; })()`, formSel, panelSel, btnSel), 12*time.Second); err != nil {
							t.Fatalf("商品独立 SEO 页应自动评分一次并恢复按钮: %v", err)
						}
					} else {
						hasPanel, err := browser.Eval[bool](s, fmt.Sprintf(`!!document.querySelector(%q)`, panelSel))
						if err != nil || hasPanel {
							t.Fatalf("分类/品牌编辑页不应在打开时自动评分: hasPanel=%v err=%v", hasPanel, err)
						}
						// 修改编辑表单未保存输入，后续断言评分不覆盖、不串错。
						if _, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { const el = document.querySelector(%q + ' [name="name"]'); el.value = ''; return true; })()`, editSel)); err != nil {
							t.Fatalf("修改未保存名称失败: %v", err)
						}
					}

					// 编辑页的富文本工具栏异步挂载，按钮解除 hidden 后仍可能移动。
					// 跨帧确认中心点可命中，再交给真实指针点击一次。
					clickScore := func(wantStatus int) {
						t.Helper()
						fail := func(err error) {
							t.Helper()
							state, diagErr := browser.Eval[string](s, fmt.Sprintf(`(() => {
								const b = document.querySelector(%q);
								if (!b) return "找不到评分按钮";
								const r = b.getBoundingClientRect();
								const hit = document.elementFromPoint(r.x+r.width/2, r.y+r.height/2);
								return JSON.stringify({rect:r, hit:hit?.tagName, className:hit?.className,
									disabled:b.disabled, busy:b.form.getAttribute("aria-busy"),
									toolbars:document.querySelectorAll(".sre-toolbar-row").length,
									responses:performance.getEntriesByName(b.form.action).map(e => e.responseStatus)});
							})()`, btnSel))
							t.Fatalf("评分请求期望 %d，错误 %v，按钮状态 %s，诊断错误 %v", wantStatus, err, state, diagErr)
						}
						if err := s.Do(chromedp.PollFunction[chromedp.Void](`async selector => {
							const b = document.querySelector(selector);
							if (!b || b.hidden || b.disabled || b.form.hasAttribute("aria-busy")) return false;
							const editor = document.querySelector("trix-editor");
							if (editor && (!editor.editor || !document.querySelector("trix-toolbar .sre-toolbar-row"))) return false;
							b.scrollIntoView({block:"center", behavior:"instant"});
							const r = b.getBoundingClientRect();
							await new Promise(requestAnimationFrame);
							const next = b.getBoundingClientRect();
							return r.x === next.x && r.y === next.y && r.width === next.width && r.height === next.height
								&& b.contains(document.elementFromPoint(r.x+r.width/2, r.y+r.height/2));
						}`, chromedp.WithPollingArgs(btnSel), chromedp.WithPollingTimeout(8*time.Second))); err != nil {
							fail(err)
						}
						// 必须收到本次点击的响应，避免旧面板或上一次错误提示造成误判。
						entries := fmt.Sprintf(`performance.getEntriesByName(document.querySelector(%q).action)`, formSel)
						n, err := browser.Eval[int](s, entries+".length")
						if err != nil {
							fail(err)
						}
						if err := s.Click(btnSel, 8*time.Second); err != nil {
							fail(err)
						}
						// 相同评分输入已成功时，按当前公共协议从可见核实面板开始新操作。
						// 不清理浏览器存储、不调用内部writeIntent，也不绕过真实CSRF拒绝。
						releaseSel := statusSel + ` button[type="button"]`
						if err := s.WaitFor(fmt.Sprintf(`%s.length > %d || !!document.querySelector(%q)`, entries, n, releaseSel), 8*time.Second); err != nil {
							fail(err)
						}
						release, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { const b = document.querySelector(%q); const label = document.getElementById('words-form')?.dataset.uiIntentNew || '已核实，开始新操作'; return !!b && b.textContent === label; })()`, releaseSel))
						if err != nil {
							fail(err)
						}
						if release {
							if err := s.Click(releaseSel, 8*time.Second); err != nil {
								fail(err)
							}
							if err := s.Click(btnSel, 8*time.Second); err != nil {
								fail(err)
							}
							t.Logf("%s %dpx：经可见核实入口开始新评分", tc.kind, width)
						}
						if err := s.WaitFor(fmt.Sprintf(`%s[%d]?.responseStatus === %d`, entries, n, wantStatus), 8*time.Second); err != nil {
							fail(err)
						}
					}
					clickScore(200)
					if err := s.WaitFor(fmt.Sprintf(`(() => { const f = document.querySelector(%q); const b = document.querySelector(%q); return !!f && !!document.querySelector(%q) && !f.hasAttribute('aria-busy') && !b.disabled; })()`, formSel, btnSel, panelSel), 12*time.Second); err != nil {
						t.Fatalf("等待手动评分结果失败: %v", err)
					}
					prevPanelHTML, err := browser.Eval[string](s, fmt.Sprintf(`document.querySelector(%q).outerHTML`, panelSel))
					if err != nil || !strings.Contains(prevPanelHTML, "data-product-seo-panel") {
						t.Fatalf("评分面板 HTML 异常: err=%v html=%s", err, prevPanelHTML)
					}

					// 校验未保存状态与错误隔离。
					assertPreserved := func() {
						t.Helper()
						if tc.editPath == "" {
							return
						}
						nameVal, err := browser.Eval[string](s, fmt.Sprintf(`document.querySelector(%q + ' [name="name"]').value`, editSel))
						if err != nil || nameVal != "" {
							t.Fatalf("评分操作不得覆盖编辑表单未保存名称: val=%q err=%v", nameVal, err)
						}
						editErrHidden, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { const st = document.querySelector(%q + ' [data-write-status]'); return !st || st.hidden; })()`, editSel))
						if err != nil || !editErrHidden {
							t.Fatalf("评分错误不得串入编辑表单错误区: hidden=%v err=%v", editErrHidden, err)
						}
					}
					assertPreserved()

					// 404 失败只进入自身错误区，保留旧评分面板。
					origID, err := browser.Eval[string](s, fmt.Sprintf(`document.querySelector(%q + ' [name="id"]').value`, formSel))
					if err != nil || origID != tc.id {
						t.Fatalf("隐藏 id 不符: got=%q want=%q err=%v", origID, tc.id, err)
					}
					if _, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { document.querySelector(%q + ' [name="id"]').value = '00000000-0000-4000-8000-000000000000'; return true; })()`, formSel)); err != nil {
						t.Fatal(err)
					}
					clickScore(404)
					if err := s.WaitFor(fmt.Sprintf(`(() => { const f = document.querySelector(%q); const st = document.querySelector(%q); return !!f && !f.hasAttribute('aria-busy') && !!st && !st.hidden && !!st.querySelector('[role="alert"]'); })()`, formSel, statusSel), 10*time.Second); err != nil {
						t.Fatalf("404 失败未进入评分错误区: %v", err)
					}
					after404PanelHTML, err := browser.Eval[string](s, fmt.Sprintf(`document.querySelector(%q).outerHTML`, panelSel))
					if err != nil || after404PanelHTML != prevPanelHTML {
						t.Fatalf("404 失败不得覆盖已有评分结果")
					}
					assertPreserved()

					// 403 CSRF 拒绝校验。
					origCSRF, err := browser.Eval[string](s, fmt.Sprintf(`document.querySelector(%q + ' [name="csrf_token"]').value`, formSel))
					if err != nil || origCSRF == "" {
						t.Fatalf("缺少 csrf_token: err=%v", err)
					}
					if _, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { document.querySelector(%q + ' [name="id"]').value = %q; document.querySelector(%q + ' [name="csrf_token"]').value = 'invalid-csrf'; return true; })()`, formSel, origID, formSel)); err != nil {
						t.Fatal(err)
					}
					clickScore(403)
					if err := s.WaitFor(fmt.Sprintf(`(() => { const f = document.querySelector(%q); const st = document.querySelector(%q); return !!f && !f.hasAttribute('aria-busy') && !!st && !st.hidden; })()`, formSel, statusSel), 10*time.Second); err != nil {
						t.Fatalf("CSRF 403 失败未展示错误反馈: %v", err)
					}
					assertPreserved()

					// 恢复合法 id + csrf_token 后键盘 Enter 提交恢复 200 并清除错误区。
					if _, err := browser.Eval[bool](s, fmt.Sprintf(`(() => { document.querySelector(%q + ' [name="csrf_token"]').value = %q; document.querySelector(%q).focus(); return true; })()`, formSel, origCSRF, btnSel)); err != nil {
						t.Fatal(err)
					}
					recoveryEntries := fmt.Sprintf(`performance.getEntriesByName(document.querySelector(%q).action)`, formSel)
					recoveryIndex, err := browser.Eval[int](s, recoveryEntries+".length")
					if err != nil {
						t.Fatal(err)
					}
					if err := s.Do(chromedp.SendKeys(chromedp.CSS(btnSel), "\r")); err != nil {
						t.Fatalf("键盘 Enter 提交失败: %v", err)
					}
					if err := s.WaitFor(fmt.Sprintf(`%s[%d]?.responseStatus === 200`, recoveryEntries, recoveryIndex), 8*time.Second); err != nil {
						t.Fatalf("键盘恢复必须实际收到200：%v", err)
					}
					if err := s.WaitFor(fmt.Sprintf(`(() => { const f = document.querySelector(%q); const st = document.querySelector(%q); return !!f && !f.hasAttribute('aria-busy') && !!st && st.hidden; })()`, formSel, statusSel), 12*time.Second); err != nil {
						t.Fatalf("恢复后评分提交应清错误区: %v", err)
					}

					// 视口横向溢出校验。
					noOverflow, err := browser.Eval[bool](s, `document.documentElement.scrollWidth <= window.innerWidth + 1`)
					if err != nil || !noOverflow {
						t.Fatalf("视口 %dpx 出现横向溢出: ok=%v err=%v", width, noOverflow, err)
					}

					// readonly=1：编辑保存按钮隐藏，SEO 评分仍可达且可用。
					if tc.editPath != "" {
						if err := s.Navigate(server.URL + tc.pageURL + "&readonly=1"); err != nil {
							t.Fatal(err)
						}
						if err := s.WaitFor(fmt.Sprintf(`(() => { const b = document.querySelector(%q); return !!b && !b.hidden; })()`, btnSel), 10*time.Second); err != nil {
							t.Fatalf("readonly=1 下 SEO 评分按钮仍应可用: %v", err)
						}
						saveCount, err := browser.Eval[int](s, fmt.Sprintf(`document.querySelectorAll(%q + ' button[type="submit"]').length`, editSel))
						if err != nil || saveCount != 0 {
							t.Fatalf("readonly=1 不应渲染保存按钮: count=%d err=%v", saveCount, err)
						}
						clickScore(200)
						if err := s.WaitFor(fmt.Sprintf(`!!document.querySelector(%q)`, panelSel), 10*time.Second); err != nil {
							t.Fatalf("readonly=1 下 SEO 评分提交应成功: %v", err)
						}
					}
				})
			}

			for _, iss := range s.Issues() {
				if iss.Kind == "exception" || iss.Kind == "console-error" {
					t.Errorf("浏览器运行时错误 [%s]: %s", iss.Kind, iss.Detail)
				}
			}
		})
	}

	afterProduct, err := f.svc.Get(t.Context(), &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if err != nil || !reflect.DeepEqual(beforeProduct, afterProduct) {
		t.Fatalf("浏览器 SEO 不得保存商品：%v", err)
	}
	afterCategory, err := f.svc.GetCategory(t.Context(), &productdto.GetCategoryReq{ProjectID: f.projectID, ID: category.ID})
	if err != nil || !reflect.DeepEqual(beforeCategory, afterCategory) {
		t.Fatalf("浏览器 SEO 不得保存分类：%v", err)
	}
	afterBrand, err := f.svc.GetBrand(t.Context(), &productdto.GetBrandReq{ProjectID: f.projectID, ID: brand.ID})
	if err != nil || !reflect.DeepEqual(beforeBrand, afterBrand) {
		t.Fatalf("浏览器 SEO 不得保存品牌：%v", err)
	}
	for table, before := range beforeWrites {
		if after := countRows(t, f.db, table, ""); after != before {
			t.Fatalf("浏览器 SEO 不得写入 %s：before=%d after=%d", table, before, after)
		}
	}
}
