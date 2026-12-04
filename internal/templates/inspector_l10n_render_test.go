package templates_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	jetpkg "go_wp/pkg/view/jet"
)

// 非主语言时检查器只渲染可本地化槽位，且复用翻译中心的槽位卡片片段。
func TestInspectorPanelRendersL10nSlots(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.HTMLRender = templates.NewJetHTMLRender(".", true)
	router.Use(func(c *gin.Context) { jetpkg.AttachScope(c); c.Next() })
	router.Use(templates.FailedRenderMiddleware(func(c *gin.Context, err error) { t.Logf("RENDER ERR: %v", err) }))
	router.POST("/inspector", pageview.HTMLFragment, func(c *gin.Context) {
		pageview.RenderBare(c, "fragments/inspector_panel", &workbenchdto.InspectorPanelResp{
			NodeID: "hd1", NodeType: "core.heading",
			L10nEnabled: true,
			ProjectID:   "p1", EntityType: "page", EntityID: "pg1", Lang: "en-US",
			Rows: []workbenchdto.L10nSlotView{
				{Path: "node/hd1/props/text", Kind: "plain", Source: "aboutUs", Approved: "About us", Version: 2, Synced: true},
			},
		})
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
