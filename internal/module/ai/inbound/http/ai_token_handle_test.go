package aihttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
)

func TestTokenHandleIsSuperAdminRejectsNonZeroWithoutAdminSession(t *testing.T) {

	// 未登录：uid=0 必为 false。
	anonReq := httptest.NewRequest(http.MethodPost, "/api/ai/token/purge-revoked", nil)
	anonCtx := webtest.Context(anonReq, nil)
	if isTokenSuperAdmin(anonCtx) {
		t.Fatal("anonymous user must not be treated as super admin")
	}

	// 普通已登录管理员（非超管会话）：即使 user_id 非零也绝不能被当成超管放行全站权限。
	userReq := httptest.NewRequest(http.MethodPost, "/api/ai/token/purge-revoked", nil)
	userCtx := webtest.Context(userReq, nil)
	userCtx.Set("user_id", int64(42))
	if isTokenSuperAdmin(userCtx) {
		t.Fatal("logged-in non-super-admin user must not be treated as super admin")
	}
}

func TestAITemplateContractsWave5A(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("读取 %s 失败：%v", rel, err)
		}
		return string(b)
	}

	// BUG-372/376: mcp.html 复用 mcpTokensPanel()（由上下文直读 HasRevoked/HideRevoked/PanelURL），且 mcp_tokens.html 带 panel=1。
	mcp := read("../../../../templates/admin/ai/mcp.html")
	for _, want := range []string{`{{yield mcpTokensPanel()}}`, `maxlength="80"`} {
		if !strings.Contains(mcp, want) {
			t.Fatalf("mcp.html 缺少 %q", want)
		}
	}
	tokens := read("../../../../templates/admin/ai/components/mcp_tokens.html")
	for _, want := range []string{`.HasRevoked`, `.HideRevoked`, `.PanelURL`, `?panel=1&hideRevoked=`} {
		if !strings.Contains(tokens, want) {
			t.Fatalf("mcp_tokens.html 缺少 %q", want)
		}
	}
	// BUG-377: 追加模型片段必须 OOB 刷新保存与启停表单的 version。
	card := read("../../../../templates/admin/ai/components/provider_card.html")
	appended := read("../../../../templates/admin/ai/components/ai_models_appended.html")
	for _, id := range []string{`id="ai-provider-version-{{p.ID}}"`, `id="ai-toggle-version-{{p.ID}}"`} {
		if !strings.Contains(card, id) || !strings.Contains(appended, id) {
			t.Fatalf("provider_card.html 或 ai_models_appended.html 缺少 OOB 目标 %s", id)
		}
	}

	// BUG-471: 新建供应商抽屉必须使用 innerHTML，避免连续创建丢失 #ai-create-result。
	create := read("../../../../templates/admin/ai/components/provider_create.html")
	if strings.Contains(create, `data-write-target="#ai-create-result" data-write-swap="outerHTML"`) {
		t.Fatal("provider_create.html 不得使用 outerHTML 替换 #ai-create-result")
	}
	if strings.Count(create, `data-write-target="#ai-create-result" data-write-swap="innerHTML"`) != 2 {
		t.Fatal("provider_create.html 两张新建表单均须使用 innerHTML")
	}

	// 用真实 Jet 引擎渲染修改后的 mcp_tokens.html 与 ai_models_appended.html，确保零语法错误。
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	r.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	allowAll := func(string, ...string) bool { return true }
	r.GET("/_test/mcp-tokens", func(c *web.Ctx) {
		c.HTML(http.StatusOK, "admin/ai/components/mcp_tokens.html", map[string]any{
			"Tokens":      []aidto.TokenRow{},
			"HasRevoked":  c.QueryValue("empty") != "1",
			"HideRevoked": true,
			"MineOnly":    true,
			"PanelURL":    "/admin/my/ai-tokens",
			"csrf_token":  "tok",
			"canAccess":   allowAll,
		})
	})
	r.GET("/_test/models-appended", func(c *web.Ctx) {
		p := aidto.Provider{ID: 7, Version: 3}
		c.HTML(http.StatusOK, "admin/ai/components/ai_models_appended.html", map[string]any{
			"Models": map[string]any{
				"Provider":        p,
				"Rows":            []aidto.ModelRowResp{},
				"ProtocolOptions": aienums.ProtocolOptions,
				"DefaultBaseURL":  "",
				"csrf_token":      "tok",
				"canAccess":       allowAll,
			},
			"Provider":  p,
			"canAccess": allowAll,
		})
	})
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/_test/mcp-tokens", nil))
	b1 := rec1.Body.String()
	if cnt := strings.Count(b1, `id="mcp-token-panel"`); cnt != 1 {
		t.Fatalf("mcp_tokens.html 应只渲染一次面板，实际 %d 次：body=%s", cnt, b1)
	}
	if rec1.Code != http.StatusOK || !strings.Contains(b1, `/admin/my/ai-tokens?panel=1&amp;hideRevoked=0`) && !strings.Contains(b1, `/admin/my/ai-tokens?panel=1&hideRevoked=0`) {
		t.Fatalf("mcp_tokens.html 隐藏状态渲染异常：code=%d body=%s", rec1.Code, b1)
	}
	if !strings.Contains(b1, "显示已撤销") {
		t.Fatalf("mcp_tokens.html 隐藏状态下应保留显示已撤销按钮：body=%s", b1)
	}

	empty := httptest.NewRecorder()
	r.ServeHTTP(empty, httptest.NewRequest(http.MethodGet, "/_test/mcp-tokens?empty=1", nil))
	if !strings.Contains(empty.Body.String(), "显示已撤销") || strings.Contains(empty.Body.String(), "/api/ai/token/purge-revoked") {
		t.Fatal("最后一条已撤销令牌被清除后，隐藏视图仍应可切回全部，不应提供清理入口")
	}

	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/_test/models-appended", nil))
	b2 := rec2.Body.String()
	if rec2.Code != http.StatusOK ||
		!strings.Contains(b2, `id="ai-provider-version-7"`) ||
		!strings.Contains(b2, `id="ai-toggle-version-7"`) ||
		!strings.Contains(b2, `value="3"`) ||
		strings.Count(b2, `data-write-oob="outerHTML"`) != 2 || !strings.Contains(b2, `id="ai-picker-host" data-write-oob="innerHTML"`) {
		t.Fatalf("ai_models_appended.html 渲染异常：code=%d body=%s", rec2.Code, b2)
	}
}
