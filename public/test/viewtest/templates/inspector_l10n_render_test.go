package templates_test

import (
	l10ncontract "go_wp/internal/module/l10n/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	jetpkg "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 非主语言时检查器只渲染可本地化槽位，且复用翻译中心的槽位卡片片段。
func TestInspectorPanelRendersL10nSlots(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodPost &&
				(path == "/api/translations/save" || path == "/api/translations/save-batch" || path == "/api/translations/ai")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender(".", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { jetpkg.AttachScope(c); c.Next() })
	router.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) { t.Logf("RENDER ERR: %v", err) }))
	router.Group("").Fragment().POST("/inspector", func(c *web.Ctx) (web.Result, error) {
		return c.BareView("fragments/inspector_panel", &workbenchdto.InspectorPanelResp{
			NodeID: "hd1", NodeType: "core.heading",
			L10nEnabled: true,
			ProjectID:   "p1", EntityType: "page", EntityID: "pg1", Lang: "en-US",
			Slots: l10ncontract.EditorSlots{Synced: 1, Rows: []l10ncontract.EditorSlot{
				{Path: "node/hd1/props/text", Kind: "plain", Source: "aboutUs", Approved: "About us", Version: 2, Synced: true},
			}},
		}), nil
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/inspector", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || body == "" {
		t.Fatalf("检查器渲染失败：%d %q", rec.Code, body)
	}
	for _, want := range []string{"id=\"l10n-slots\"", "node/hd1/props/text", "aboutUs", "About us", "/api/translations/save"} {
		if !strings.Contains(body, want) {
			t.Fatalf("检查器缺少 %q", want)
		}
	}
}
