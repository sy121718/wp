package feature

import (
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	contenthttp "go_wp/internal/module/content/inbound/http"
	"go_wp/internal/templates"
	pkgcasbin "go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// TestArticleImportPreviewRouteUsesGETListPolicy 是 /admin/articles/import-preview 的路由级鉴权回归。
//
// 转换预览是 POST 端点，但它只读已保存的文章 —— 权限对象必须是「内容列表」的
// GET 读策略（与 /api/content/list 同权），而不是按请求方法去猜一个 POST 写权限。
// 为了真正验证「生产注册处挂的是哪条中间件」，这里直接调用内容的真实装配入口
// contenthttp.NewContentModule(...).Setup(...) 注册整组后台页面路由（与生产同一段代码），
// 再从真实 HTTP 请求观察行为：
//
//  1. 只登记 POST /api/content/list 策略 → 403，handler 不执行（读不到文章）；
//  2. 登记 /api/content/list 的 GET 读策略 → 放行并进入 handler。
//
// 把 content_router.go 里这条 CasbinMiddlewareForPathAs 删掉或改成 POST 时，本用例会变红。
func TestArticleImportPreviewRouteUsesGETListPolicy(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	_ = pkgcasbin.Close()
	t.Cleanup(func() { _ = pkgcasbin.Close() })
	if err := pkgcasbin.InitCasbin(db); err != nil {
		t.Fatalf("初始化 Casbin 失败：%v", err)
	}

	projectID := seedContentProject(t, db)
	articleID := uuid.NewString()
	if err := db.Exec(
		`INSERT INTO contents (id, project_id, entity_type, slug, revision, data, create_time, update_time)
		 VALUES (?, ?, 'article', 'preview-authz', 1, ?::jsonb, now(), now())`,
		articleID, projectID, `{"title":"标题","body":"<h2>小节</h2><p>正文</p>"}`).Error; err != nil {
		t.Fatalf("准备文章失败：%v", err)
	}

	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	const subject = "987654323"
	adminPages := engine.Group("/admin", func(c *web.Ctx) {
		id, _ := strconv.ParseInt(c.GetHeader("X-Test-User"), 10, 64)
		c.Set("user_id", id)
		c.Next()
	})
	mod, err := contenthttp.NewContentModule(contenthttp.ContentDeps{
		Platform: &platform.Platform{DB: db, Router: engine, AdminPages: adminPages},
	})
	if err != nil {
		t.Fatalf("构造内容模块失败：%v", err)
	}
	mod.Setup()
	if err := engine.Group("/admin/articles/import-preview").BindViews(); err != nil {
		t.Fatal(err)
	}

	post := func() *httptest.ResponseRecorder {
		t.Helper()
		form := url.Values{"id": {articleID}, "projectId": {projectID}}
		req := httptest.NewRequest(http.MethodPost, "/admin/articles/import-preview", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Test-User", subject)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	// 情形一：只登记 POST 写策略 —— 预览只读文章，必须被挡在 handler 之前。
	if _, err := pkgcasbin.GetEnforcer().AddPolicy(subject, "/api/content/list", http.MethodPost, "content:list"); err != nil {
		t.Fatalf("写入 POST 策略失败：%v", err)
	}
	if rec := post(); rec.Code != http.StatusForbidden {
		t.Fatalf("只有 POST 策略时预览应 403，实际 %d：%s", rec.Code, rec.Body.String())
	}

	// 情形二：登记 GET 读策略 —— 放行并渲染预览片段。
	if _, err := pkgcasbin.GetEnforcer().AddPolicy(subject, "/api/content/list", http.MethodGet, "content:list"); err != nil {
		t.Fatalf("写入 GET 策略失败：%v", err)
	}
	rec := post()
	if rec.Code != http.StatusOK {
		t.Fatalf("有 GET 策略时预览应放行，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.TrimSpace(body) == "" {
		t.Fatal("预览片段响应体为空：handler 没有真正执行")
	}
	if !strings.Contains(body, "badge") && !strings.Contains(strings.ToLower(body), "node") {
		t.Logf("预览片段正文：%s", body)
	}
}
