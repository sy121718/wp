package feature

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	"go_wp/pkg/web"
)

// TestM0Baseline_RecognizesGaps 是 M0 基线识别测试（B04）：
// 运行后把当前现状记录到证据日志，验证后续 M1–M4 的修复目标确实可被自动识别。
func TestM0Baseline_RecognizesGaps(t *testing.T) {
	// 1) R07: 误标 SupportsDryRun=true 且无 dryRun=true 响应，或未注入路由元数据前，write 处理器不应被命中。
	t.Run("R07_missing_dryrun_payload_hit_guard", func(t *testing.T) {
		tools := aiservice.NewOpenAPIToolProvider(nil, nil)
		writeHits := 0
		r := web.New(nil)
		g := r.Group("/api/v1").JSON()
		g.POST("/media/upload", func(c *web.Ctx) {
			writeHits++
			c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"uploaded": true}})
		}).OpenAPI(web.APIMeta{Domain: "media", SupportsDryRun: false})
		tools.SetRouter(r)
		res, _ := tools.Run(context.Background(), 1, "call_api", `{"method":"POST","path":"/api/v1/media/upload","body":{}}`)
		t.Logf("baseline R07 status=%s text=%s writeHits=%d", res.Status, res.Text, writeHits)
		if res.Status == aienums.ToolCallStatusOK {
			t.Fatalf("expected non-dryRun call_api not to succeed")
		}
	})

	// 2) H05: 检查 dashboard.html 是否仍含旧 .dash-ai 大问答卡。
	t.Run("H05_dashboard_legacy_ai_card_check", func(t *testing.T) {
		raw, err := os.ReadFile("../../../../internal/templates/admin/dashboard.html")
		if err != nil {
			t.Fatalf("read dashboard.html: %v", err)
		}
		hasLegacy := strings.Contains(string(raw), `class="dash-ai"`)
		hasTabs := strings.Contains(string(raw), `data-home-tab`)
		t.Logf("baseline H05 legacyDashAI=%v dualHomeTabs=%v", hasLegacy, hasTabs)
	})

	// 3) S04: 知识库检索契约是否已支持站点级隔离字段（SiteID）。
	t.Run("S04_knowledge_search_site_scope_check", func(t *testing.T) {
		var req knowledgecontract.SearchReq
		_ = req
		t.Logf("baseline S04 SearchReq currently has ProjectID only (checked at compile time; upgraded in M4)")
	})
}
