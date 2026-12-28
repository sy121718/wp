package feature

import (
	"golang.org/x/net/html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/internal/module/l10n/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// 翻译中心列表页：完成度徽标与「去翻译」直达链接必须真实渲染。
func TestTranslationsListRendersCompletion(t *testing.T) {
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/translations",
		func(c *web.Ctx) (web.Result, error) {
			return c.View("admin/l10n/translations", l10ndto.ListPageView{
				ProjectID: "p1", EntityType: "page", Lang: "en-US",
				Projects:   []l10ndto.ProjectOption{{ID: "p1", Name: "siteA"}},
				Langs:      []string{"zh-CN", "en-US"},
				Types:      []string{"page", "product"},
				TypeLabels: map[string]string{"page": "页面", "product": "商品"},
				Rows: []l10ndto.EntityRowView{
					{ID: "pg1", Title: "/about", Path: "/about", Slots: 3, Missing: 1, Stale: 2, DraftReady: 1},
				},
				Total: 1, Page: 1, Limit: 20,
			}), nil
		})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/translations", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || body == "" {
		t.Fatalf("列表页渲染失败：%d %q", rec.Code, body)
	}
	for _, want := range []string{"/about", "/admin/translations/edit?entityId=pg1&amp;lang=en-US&amp;projectId=p1&amp;type=page"} {
		if !strings.Contains(body, want) {
			t.Fatalf("列表页缺少 %q；实际链接片段 %q", want, linkSnippet(body))
		}
	}
}

// linkSnippet 截取「去翻译」链接附近的原文，断言失配时能直接看到真实形态。
func linkSnippet(body string) string {
	idx := strings.Index(body, "translations/edit")
	if idx < 0 {
		return ""
	}
	start := max(0, idx-40)
	end := min(len(body), idx+160)
	return body[start:end]
}

// 槽位片段：左原文右译文，不同 FieldKind 走不同控件，保存动作齐全。
func TestTranslationSlotsRenderByFieldKind(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return path == "/api/translations/save" && method == http.MethodPost
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/translations/slots",
		func(c *web.Ctx) (web.Result, error) {
			return c.Fragment("admin/l10n/components/slot_list", l10ndto.EditorFacts{
				ProjectID: "p1", EntityType: "page", EntityID: "pg1", Lang: "en-US",
				Slots: l10ndto.EditorSlots{Rows: []l10ndto.EditorRow{
					{Path: "settings/seo/title", Kind: "plain", Source: "pageTitle", Version: 1, Missing: true},
					{Path: "root/hd1/props/text", Kind: "text", Source: "aboutUs", Approved: "About us", Version: 2, Synced: true},
					{Path: "route/slug", Kind: "slug", Source: "about", Approved: "about-us", Version: 3, Synced: true},
					// html 槽位曾经因为 block 位置传参把整页打成 500，这里必须真实渲染一遍。
					{Path: "root/hd1/props/html", Kind: "html", Source: "<p>aboutUs</p>", Draft: "<p>About us</p>", Version: 4, Missing: true},
				}, Synced: 2, Todo: 2},
			}), nil
		})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/translations/slots", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || body == "" {
		t.Fatalf("槽位片段渲染失败：%d %q", rec.Code, body)
	}
	for _, want := range []string{
		"pageTitle", "aboutUs", "About us", "about-us", "<textarea", "/api/translations/save",
		// html 槽位走 Trix：隐藏输入带 data-l10n-target，复制原文 / 套用记忆才找得到目标。
		`id="rich-texts-slot-3"`, `data-l10n-target="3"`, `trix-editor input="rich-texts-slot-3"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("槽位片段缺少 %q", want)
		}
	}
}

// BUG-027: 槽位同时有 Approved 与 Draft 时，编辑表必须优先回显最新 Draft。
func TestSlotListPrefersDraftOverApproved(t *testing.T) {
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/translations/slots",
		func(c *web.Ctx) (web.Result, error) {
			return c.Fragment("admin/l10n/components/slot_list", l10ndto.EditorFacts{
				ProjectID: "p1", EntityType: "page", EntityID: "pg1", Lang: "en-US",
				Slots: l10ndto.EditorSlots{Rows: []l10ndto.EditorRow{
					{Path: "title", Kind: "plain", Source: "标题", Approved: "OLD_APPROVED", Draft: "NEW_DRAFT", Version: 2},
				}, Todo: 1},
			}), nil
		})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/translations/slots", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("渲染失败：%d %s", rec.Code, body)
	}
	if !strings.Contains(body, `value="NEW_DRAFT"`) || strings.Contains(body, `value="OLD_APPROVED"`) {
		t.Fatalf("槽位输入应优先回显 NEW_DRAFT 而非 OLD_APPROVED：%s", body)
	}
}

// BUG-245: 翻译中心列表页超过一页时渲染分页控件并保留筛选参数。
func TestTranslationsListRendersPagination(t *testing.T) {
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/translations",
		func(c *web.Ctx) (web.Result, error) {
			return c.View("admin/l10n/translations", l10ndto.ListPageView{
				ProjectID: "p1", EntityType: "page", Lang: "en-US", Keyword: "hero",
				Projects: []l10ndto.ProjectOption{{ID: "p1", Name: "siteA"}},
				Langs:    []string{"zh-CN", "en-US"},
				Types:    []string{"page"},
				Rows:     []l10ndto.EntityRowView{{ID: "pg1", Title: "Hero", Path: "/hero", Slots: 1, Missing: 1}},
				Total:    45, Page: 2, Limit: 20,
				Pagination: pagination.NewPage(45, 2, 20),
				ReqPath:    "/admin/translations?projectId=p1&type=page&lang=en-US&q=hero&page=2",
			}), nil
		})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/translations", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("渲染失败：%d %s", rec.Code, body)
	}
	for _, want := range []string{`class="pagination"`, "page=1", "page=3", "q=hero"} {
		if !strings.Contains(body, want) {
			t.Fatalf("列表页分页缺少 %q", want)
		}
	}
}

// BUG-243: 导航实体的翻译工作台「返回编辑」链接必须带上 kind 参数。
func TestTranslationEditorNavigationBackLinkIncludesKind(t *testing.T) {
	router := web.New(nil)
	const edit = "/admin/navigations/edit"
	router.GET(edit, func(*web.Ctx) {}).Name("admin.navigation.navigationsEdit")
	router.GET("/admin/translations", func(*web.Ctx) {}).Name("admin.l10n.translations")
	resolver, strict := text.RoutePort()
	text.SetRoutePort(router.URL, false)
	allow := true
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return allow && method == http.MethodGet && path == edit
	}})
	t.Cleanup(func() { text.SetRoutePort(resolver, strict); pageview.SetAdminPort(pageview.AdminPort{}) })
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/translations/edit",
		func(c *web.Ctx) (web.Result, error) {
			return c.View("admin/l10n/translation_editor", l10ndto.EditorFacts{
				ProjectID: "p1", EntityType: "navigation", EntityID: "nav-1", EntityKind: "footer",
				DefaultLang: "zh-CN", Lang: "en-US", TargetLangs: []string{"en-US"},
				Title: "About",
			}), nil
		})
	for _, allow = range []bool{true, false} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/translations/edit", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("渲染失败 %d", rec.Code)
		}
		doc, err := html.Parse(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for el := range doc.Descendants() {
			if el.Data != "a" {
				continue
			}
			for _, attr := range el.Attr {
				if attr.Key != "href" {
					continue
				}
				u, err := url.Parse(attr.Val)
				if err != nil {
					t.Fatal(err)
				}
				if u.Path != edit {
					continue
				}
				found = true
				if q := u.Query(); q.Get("kind") != "footer" || q.Get("project") != "p1" || q.Get("id") != "nav-1" {
					t.Fatalf("编辑地址缺少导航范围 %s", u)
				}
			}
		}
		if found != allow {
			t.Fatalf("导航编辑权限 %t，返回链接存在 %t", allow, found)
		}
	}
}
