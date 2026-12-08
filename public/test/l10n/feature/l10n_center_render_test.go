package feature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/module/l10n/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// 翻译中心列表页：完成度徽标与「去翻译」直达链接必须真实渲染。
func TestTranslationsListRendersCompletion(t *testing.T) {
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/translations",
		pageview.Slot("admin/l10n/translations", pageview.RenderPage),
		func(c *web.Ctx) {
			pageview.Render(c, l10ndto.ListPageView{
				ProjectID: "p1", EntityType: "page", Lang: "en-US",
				Projects:   []l10ndto.ProjectOption{{ID: "p1", Name: "siteA"}},
				Langs:      []string{"zh-CN", "en-US"},
				Types:      []string{"page", "product"},
				TypeLabels: map[string]string{"page": "页面", "product": "商品"},
				Rows: []l10ndto.EntityRowView{
					{ID: "pg1", Title: "/about", Path: "/about", Slots: 3, Missing: 1, Stale: 2, DraftReady: 1},
				},
				Total: 1, Page: 1, Limit: 20,
			})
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
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/translations/slots",
		pageview.Slot("admin/l10n/components/slot_list", pageview.RenderFragment),
		func(c *web.Ctx) {
			pageview.Render(c, l10ndto.EditorPageView{
				ProjectID: "p1", EntityType: "page", EntityID: "pg1", Lang: "en-US",
				Rows: []l10ndto.EditorRow{
					{Path: "settings/seo/title", Kind: "plain", Source: "pageTitle", Version: 1, Missing: true},
					{Path: "root/hd1/props/text", Kind: "text", Source: "aboutUs", Approved: "About us", Version: 2, Synced: true},
					{Path: "route/slug", Kind: "slug", Source: "about", Approved: "about-us", Version: 3, Synced: true},
					// html 槽位曾经因为 block 位置传参把整页打成 500，这里必须真实渲染一遍。
					{Path: "root/hd1/props/html", Kind: "html", Source: "<p>aboutUs</p>", Draft: "<p>About us</p>", Version: 4, Missing: true},
				},
			})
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
