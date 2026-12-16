//go:build uitest

package builder

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/test/browser"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

type deepCollectionResolver struct {
	items []map[string]any
}

func (r deepCollectionResolver) ResolveCollection(_ context.Context, _ string, _ map[string]string) ([]map[string]any, error) {
	return r.items, nil
}

// TestBuilderDeepNestingTortureBrowser 在真实无头浏览器中验证 6 层深度嵌套、
// 吸顶页眉、抽屉巨型菜单、container-type: inline-size 防零宽坍缩与多端（320/375/768/1440）交互稳定性。
func TestBuilderDeepNestingTortureBrowser(t *testing.T) {
	items := func(pageNum, size int) []map[string]any {
		out := make([]map[string]any, 0, size)
		for i := range size {
			n := (pageNum-1)*size + i + 1
			out = append(out, map[string]any{
				"id":     "prod-" + strconv.Itoa(n),
				"name":   "Disposable Vape Series " + strconv.Itoa(n),
				"slug":   "prod-" + strconv.Itoa(n),
				"url":    "/products/prod-" + strconv.Itoa(n),
				"status": "published",
				"images": []string{"/media/p.jpg"},
				"priceRange": map[string]any{
					"minPrice": 1999 + i*100,
					"maxPrice": 2499 + i*100,
				},
			})
		}
		return out
	}

	var serverURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/media/p.jpg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320"><rect width="480" height="320" fill="#e6ecf5"/><circle cx="240" cy="160" r="88" fill="#1d4ed8"/></svg>`))
	})
	mux.HandleFunc("/api/site/product/catalog", func(w http.ResponseWriter, r *http.Request) {
		pageNum, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if pageNum < 1 {
			pageNum = 1
		}
		size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		if size < 1 {
			size = 4
		}
		enc, err := json.Marshal(map[string]any{
			"code": 200,
			"data": map[string]any{"items": items(pageNum, size), "total": 4, "page": pageNum, "pageSize": size},
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(enc)
	})

	server := httptest.NewServer(mux)
	defer server.Close()
	serverURL = server.URL

	mediaURL := serverURL + "/media/p.jpg"

	megaBlockNodes := []*core.Node{
		{
			ID: "mg-wrap", Type: "core.container",
			Props: json.RawMessage(`{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":1,"mobile":1},"columnGap":"16px","rowGap":"12px"}},"advanced":{"padding":{"desktop":{"top":"8px","right":"8px","bottom":"8px","left":"8px"}}}}`),
			Children: []*core.Node{
				{
					ID: "mg-links", Type: "core.nav",
					Props: json.RawMessage(`{"orientation":"vertical","mobileCollapse":true,"items":[{"label":"Pod Systems","url":"#nested-target"},{"label":"50K Disposables","url":"#nested-target"}]}`),
				},
				{
					ID: "mg-flex-box", Type: "core.container",
					Props: json.RawMessage(`{"tag":"div","layout":{"engine":"flex","flex":{"direction":{"desktop":"column"},"align":{"desktop":"start"},"gap":{"desktop":"8px"}}}}`),
					Children: []*core.Node{
						{
							ID: "mg-plist", Type: "core.productList",
							Props: json.RawMessage(`{"dataMode":"collection","collectionSource":"content:product","filterStatus":"published","layout":"pagedGrid","columns":"1","columnsTablet":"1","columnsMobile":"1","pageSize":1,"titleField":"item.name","imageField":"item.images","priceField":"item.priceRange","linkField":"item.url"}`),
						},
					},
				},
			},
		},
	}

	docMap := map[string]any{
		"schemaVersion": 1,
		"settings":      map[string]any{"layout": map[string]any{"mode": "full"}},
		"root": []any{
			// Level 1 Sticky Header
			map[string]any{
				"id": "nest-hdr", "type": "core.container",
				"props": map[string]any{
					"tag":    "header",
					"layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": map[string]any{"desktop": "row"}, "justify": map[string]any{"desktop": "between"}, "align": map[string]any{"desktop": "center"}, "gap": map[string]any{"desktop": "12px"}}},
					"visual": map[string]any{"bgColor": "#ffffff"},
					"advanced": map[string]any{
						"padding":     map[string]any{"desktop": map[string]any{"top": "12px", "right": "16px", "bottom": "12px", "left": "16px"}},
						"interaction": map[string]any{"sticky": true, "stickyTop": "0px"},
					},
				},
				"children": []any{
					map[string]any{"id": "nest-logo", "type": "core.heading", "props": map[string]any{"tag": "h2", "text": "UPD VAPE", "typography": map[string]any{"desktop": map[string]any{"fontSize": "20px"}}}},
					map[string]any{
						"id": "nest-nav", "type": "core.nav",
						"props": map[string]any{
							"orientation":    "horizontal",
							"mobileCollapse": true,
							"collapseAt":     "tablet",
							"mobileMode":     "drawer",
							"items": []any{
								map[string]any{"label": "Disposables", "url": "#nested-target", "panelBlockId": "mega-panel", "panelWidth": "full"},
								map[string]any{"label": "Deep Section", "url": "#nested-target"},
							},
						},
					},
				},
			},
			// Level 1 ScrollReveal Wrapper -> Level 2 Grid -> Level 3 Tabs -> Level 4 Accordion -> Level 5 Flex-Start containerQuery -> Level 6 Components
			map[string]any{
				"id": "nest-l1-reveal", "type": "core.container",
				"props": map[string]any{
					"tag": "main",
					"advanced": map[string]any{
						"padding":     map[string]any{"desktop": map[string]any{"top": "24px", "right": "20px", "bottom": "48px", "left": "20px"}, "mobile": map[string]any{"top": "16px", "right": "12px", "bottom": "32px", "left": "12px"}},
						"interaction": map[string]any{"scrollReveal": "reveal", "entrance": "fade-in-up"},
					},
				},
				"children": []any{
					map[string]any{
						"id": "nest-h1", "type": "core.heading",
						"props": map[string]any{
							"tag":        "h1",
							"anchorId":   "nested-target",
							"text":       "Ultra-Durable Disposable Vape Systems & Accessories",
							"typography": map[string]any{"desktop": map[string]any{"fontSize": "36px"}, "mobile": map[string]any{"fontSize": "26px"}},
						},
					},
					map[string]any{
						"id": "nest-l2-grid", "type": "core.container",
						"props": map[string]any{
							"tag":    "section",
							"layout": map[string]any{"engine": "grid", "grid": map[string]any{"columns": map[string]any{"desktop": 1}, "rowGap": "16px"}},
						},
						"children": []any{
							map[string]any{
								"id": "nest-l3-tabs", "type": "core.tabs",
								"props": map[string]any{
									"tabs": []any{
										map[string]any{"label": "深度规格"},
										map[string]any{"label": "次要面板"},
									},
								},
								"children": []any{
									map[string]any{
										"id": "nest-l4-acc", "type": "core.accordion",
										"props": map[string]any{
											"items": []any{
												map[string]any{"title": "展开六层嵌套压力箱", "open": true},
											},
										},
										"children": []any{
											map[string]any{
												"id": "nest-l5-flexstart", "type": "core.container",
												"props": map[string]any{
													"tag":            "div",
													"layout":         map[string]any{"engine": "flex", "flex": map[string]any{"direction": map[string]any{"desktop": "column"}, "align": map[string]any{"desktop": "start"}, "gap": map[string]any{"desktop": "16px"}}},
													"containerQuery": true,
													"advanced":       map[string]any{"padding": map[string]any{"desktop": map[string]any{"top": "12px", "right": "12px", "bottom": "12px", "left": "12px"}}},
												},
												"children": []any{
													map[string]any{
														"id": "nest-l6-plist", "type": "core.productList",
														"props": map[string]any{
															"dataMode": "collection", "collectionSource": "content:product", "filterStatus": "published",
															"layout": "pagedGrid", "columns": "2", "columnsTablet": "2", "columnsMobile": "1", "pageSize": 2,
															"titleField": "item.name", "imageField": "item.images", "priceField": "item.priceRange", "linkField": "item.url",
														},
													},
													map[string]any{
														"id": "nest-l6-datalist", "type": "core.datalist",
														"props": map[string]any{
															"title":  "电池与烟油参数",
															"layout": "horizontal",
															"items": []any{
																map[string]any{"label": "电池容量", "text": "850mAh Type-C 快充"},
																map[string]any{"label": "雾化芯", "text": "双网状陶瓷芯 0.8Ω"},
															},
														},
													},
													map[string]any{
														"id": "nest-l6-cmp", "type": "core.compareimage",
														"props": map[string]any{
															"beforeSrc": mediaURL, "afterSrc": mediaURL,
															"beforeLabel": "前代", "afterLabel": "新款",
														},
													},
													map[string]any{
														"id": "nest-l6-dlg", "type": "core.dialog",
														"props": map[string]any{
															"trigger": "打开深层弹窗", "title": "六层嵌套对话框",
															"content":   "位于 Container -> Grid -> Tabs -> Accordion -> Container(cq) 内",
															"closeText": "关闭", "overlay": true,
														},
													},
													map[string]any{
														"id": "nest-l6-bs", "type": "core.bottomsheet",
														"props": map[string]any{
															"trigger": "打开底抽屉", "title": "六层底抽屉",
															"content": "移动端触屏安全高度验证", "closeText": "收起", "overlay": true,
														},
													},
												},
											},
										},
									},
									map[string]any{
										"id": "nest-tab2-txt", "type": "core.text",
										"props": map[string]any{"text": "Tab 2 切换正常"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	rawDoc, err := json.Marshal(docMap)
	if err != nil {
		t.Fatal(err)
	}
	page, err := ParsePage(rawDoc)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := Compile(page,
		WithComponentSet(frontendComponentSet(t)),
		WithBlockResolver(blockResolverFunc(func(blockID string) ([]*core.Node, error) {
			if blockID == "mega-panel" {
				return megaBlockNodes, nil
			}
			return nil, errBlockUnavailable
		})),
		WithCollectionResolver(deepCollectionResolver{items: items(1, 4)}),
		WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()),
		WithEnhanceSource(crosscheckEnhanceSource(t)),
		WithCompileMode(CompileModePublish),
	)
	if err != nil {
		t.Fatalf("深度嵌套页编译失败: %v", err)
	}
	htmlDoc, err := RenderDocument(cp)
	if err != nil {
		t.Fatal(err)
	}
	mux.HandleFunc("/nested.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(htmlDoc))
	})

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: serverURL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for _, width := range []int64{320, 375, 768, 1440} {
		t.Run("w_"+strconv.FormatInt(width, 10), func(t *testing.T) {
			if err := s.Do(chromedp.EmulateViewport(width, 844)); err != nil {
				t.Fatal(err)
			}
			if err := s.Navigate(serverURL + "/nested.html"); err != nil {
				t.Fatal(err)
			}
			if err := s.WaitFor(`document.querySelectorAll('#nested-target').length === 1 && document.querySelectorAll('.sky-c-nest-l6-plist .sky-product-list-item').length >= 2`, 8*time.Second); err != nil {
				t.Fatalf("嵌套页面初始挂载失败: %v", err)
			}

			// 1. Scroll full page so ScrollReveal runs, then check overflow & opaque children
			if _, err := browser.Eval[bool](s, `(() => { window.scrollTo(0, document.body.scrollHeight); return true; })()`); err != nil {
				t.Fatal(err)
			}
			_ = s.Sleep(450 * time.Millisecond)

			check, err := browser.Eval[map[string]any](s, `(() => {
				const plist = document.querySelector('.sky-c-nest-l6-plist');
				const dlist = document.querySelector('.sky-c-nest-l6-datalist');
				const rev = document.querySelector('.sky-c-nest-l1-reveal');
				return {
					overflow: document.documentElement.scrollWidth > window.innerWidth + 1,
					scrollW: document.documentElement.scrollWidth,
					innerW: window.innerWidth,
					plistW: plist ? plist.getBoundingClientRect().width : 0,
					dlistW: dlist ? dlist.getBoundingClientRect().width : 0,
					revOpacity: rev ? getComputedStyle(rev).opacity : ''
				};
			})()`)
			if err != nil {
				t.Fatal(err)
			}
			if ov, _ := check["overflow"].(bool); ov {
				t.Errorf("width=%d 发生横向溢出: %+v", width, check)
			}
			if pw, _ := check["plistW"].(float64); pw < 140 {
				t.Errorf("width=%d flex-start 内嵌套 productList 宽度坍缩: %v", width, pw)
			}
			if dw, _ := check["dlistW"].(float64); dw < 140 {
				t.Errorf("width=%d flex-start 内嵌套 datalist 宽度坍缩: %v", width, dw)
			}
			if op, _ := check["revOpacity"].(string); op == "0" {
				t.Errorf("width=%d ScrollReveal 祖先未显现 (opacity=0)", width)
			}

			// 2. Test deeply nested Dialog opening above sticky/reveal ancestors
			if _, err := browser.Eval[bool](s, `(() => {
				const btn = document.querySelector('.sky-c-nest-l6-dlg .sky-dlg-trigger');
				if (!btn) return false;
				btn.scrollIntoView({block:'center'});
				btn.click();
				return true;
			})()`); err != nil {
				t.Fatal(err)
			}
			if err := s.WaitFor(`(() => {
				const d = document.querySelector('.sky-c-nest-l6-dlg dialog[open]');
				if (!d) return false;
				const r = d.getBoundingClientRect();
				const hit = document.elementFromPoint(r.left + r.width/2, r.top + r.height/2);
				return !!hit && (d === hit || d.contains(hit));
			})()`, 4*time.Second); err != nil {
				t.Fatalf("width=%d 深层嵌套 Dialog 打开或命中失败: %v", width, err)
			}
			_ = s.Do(chromedp.KeyEvent(kb.Escape))
			if err := s.WaitFor(`!document.querySelector('.sky-c-nest-l6-dlg dialog[open]')`, 4*time.Second); err != nil {
				t.Fatalf("width=%d 深层 Dialog Esc 关闭失败: %v", width, err)
			}

			// 3. Test drawer mega-menu & nested productList + sticky anchor offset on mobile/tablet
			if width <= 768 {
				if _, err := browser.Eval[bool](s, `(() => {
					window.scrollTo(0, 0);
					const b = document.querySelector('.sky-nav-burger');
					if (!b) return false;
					b.click();
					return true;
				})()`); err != nil {
					t.Fatal(err)
				}
				if err := s.WaitFor(`document.querySelector('.sky-nav-toggle')?.checked === true`, 3*time.Second); err != nil {
					t.Fatalf("width=%d 抽屉导航未打开: %v", width, err)
				}
				if _, err := browser.Eval[bool](s, `(() => {
					const c = document.querySelector('.sky-nav-panel-chevron');
					if (!c) return false;
					c.click();
					return true;
				})()`); err != nil {
					t.Fatal(err)
				}
				if err := s.WaitFor(`(() => {
					const p = document.querySelector('.sky-nav-panel');
					return !!p && getComputedStyle(p).display === 'block';
				})()`, 3*time.Second); err != nil {
					t.Fatalf("width=%d 抽屉内超级菜单未展开: %v", width, err)
				}

				navStats, err := browser.Eval[map[string]any](s, `(() => {
					const nestedBurger = document.querySelector('.sky-nav-panel .sky-nav-burger');
					const nestedPlist = document.querySelector('.sky-nav-panel [data-sky-product-list]');
					const clsBtn = document.querySelector('.sky-nav-drawer-close');
					const clsR = clsBtn ? clsBtn.getBoundingClientRect() : null;
					return {
						nestedBurgerVisible: nestedBurger ? getComputedStyle(nestedBurger).display !== 'none' : false,
						nestedPlistW: nestedPlist ? nestedPlist.getBoundingClientRect().width : 0,
						closeBtnOk: !!clsR && clsR.width >= 44 && clsR.height >= 44 && clsR.top >= 0,
						overflow: document.documentElement.scrollWidth > window.innerWidth + 1
					};
				})()`)
				if err != nil {
					t.Fatal(err)
				}
				if nb, _ := navStats["nestedBurgerVisible"].(bool); nb {
					t.Errorf("width=%d 超级菜单内竖向列表不应折叠成汉堡按钮", width)
				}
				if npw, _ := navStats["nestedPlistW"].(float64); npw < 120 {
					t.Errorf("width=%d 超级菜单内 productList 宽度坍缩: %v", width, npw)
				}
				if cb, _ := navStats["closeBtnOk"].(bool); !cb {
					t.Errorf("width=%d 抽屉关闭按钮不可见或小于 44x44: %+v", width, navStats)
				}
				if ov, _ := navStats["overflow"].(bool); ov {
					t.Errorf("width=%d 抽屉开启后发生横向溢出: %+v", width, navStats)
				}

				// Click anchor link inside drawer -> should auto-close drawer & scroll cleanly below sticky header
				if _, err := browser.Eval[bool](s, `(() => {
					window.scrollTo(0, document.body.scrollHeight);
					const a = document.querySelector('.sky-nav-list a[href="#nested-target"]');
					if (!a) return false;
					a.click();
					return true;
				})()`); err != nil {
					t.Fatal(err)
				}
				if err := s.WaitFor(`document.querySelector('.sky-nav-toggle')?.checked === false`, 3*time.Second); err != nil {
					t.Fatalf("width=%d 点击抽屉内锚点链接后抽屉未自动关闭: %v", width, err)
				}
				_ = s.Sleep(200 * time.Millisecond)
				anchorStats, err := browser.Eval[map[string]any](s, `(() => {
					const hdr = document.querySelector('.sky-c-nest-hdr').getBoundingClientRect();
					const tgt = document.querySelector('#nested-target').getBoundingClientRect();
					return {
						overlap: Math.max(0, hdr.bottom - tgt.top),
						hdrBottom: hdr.bottom,
						tgtTop: tgt.top,
						scrollY: window.scrollY,
						bodyOverflow: document.body.style.overflow,
						scrollPad: document.documentElement.style.scrollPaddingTop
					};
				})()`)
				if err != nil {
					t.Fatal(err)
				}
				if ov, _ := anchorStats["overlap"].(float64); ov > 2 {
					t.Errorf("width=%d 吸顶页眉遮挡锚点目标 %+v", width, anchorStats)
				}
			}

			// Verify Tabs switching inside deeply nested tree
			if _, err := browser.Eval[bool](s, `(() => {
				const labels = document.querySelectorAll('.sky-c-nest-l3-tabs > .sky-tabs-nav > label');
				if (labels.length < 2) return false;
				labels[1].click();
				return true;
			})()`); err != nil {
				t.Fatal(err)
			}
			if err := s.WaitFor(`(() => {
				const txt = document.querySelector('.sky-c-nest-tab2-txt');
				return !!txt && getComputedStyle(txt.parentElement).display !== 'none';
			})()`, 3*time.Second); err != nil {
				t.Fatalf("width=%d 深层嵌套 Tabs 页签切换失败: %v", width, err)
			}

			if strings.Contains(t.Name(), "w_") && s.Issues() != nil && len(s.Issues()) > 0 {
				t.Errorf("width=%d 出现浏览器运行时/控制台异常: %+v", width, s.Issues())
			}
		})
	}
}
