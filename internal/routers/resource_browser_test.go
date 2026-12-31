package routers_test

import (
	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/http"
	adminservice "go_wp/internal/module/admin/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	skillhttp "go_wp/internal/module/skill/http"
	"go_wp/internal/routers"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	jet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestResourceNavigationHTTP(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if err := auth.Init(auth.Config{SessionSecret: "integration-resource-session-secret"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = auth.Close() })
	svc := adminservice.NewService(db)
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	for _, p := range [][]string{{"11", "/api/menu/tree", "GET", "menu:tree"}, {"11", "/admin/menus/create", "POST", "menu:create"}, {"12", "/api/menu/tree", "GET", "menu:tree"}} {
		if _, err := e.AddPolicy(p); err != nil {
			t.Fatal(err)
		}
	}
	r := web.New(nil)
	prior, strict := jet.RoutePort()
	t.Cleanup(func() { jet.SetRoutePort(prior, strict); view.SetAdminPort(view.AdminPort{}) })
	routers.WireResourceViewForTest(r, false)
	r.SetRenderer(templates.NewJetHTMLRender("../templates", true))
	view.InstallOnRouter(r)
	fs, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	r.StaticFS("/static", fs)
	r.Use(func(c *web.Ctx) {
		jet.AttachScope(c)
		uid := int64(11)
		if c.Request().Header.Get("X-Test-Reader") != "" {
			uid = 12
		}
		c.Set("user_id", uid)
		c.Next()
	})
	p := &platform.Platform{DB: db, Router: r, BaseAPI: r.Group("/api"), API: r.Group("/api", builtin.CSRFMiddleware(), mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}), AdminPages: r.Group("/admin", builtin.ActorContextMiddleware(), builtin.CSRFMiddleware(), adminctx.Navigation(svc)).Page()}
	adminhttp.SetupRoutes(p, svc, false)
	projects := projectservice.NewService(db)
	skillhttp.NewSkillModule(skillhttp.SkillDeps{Platform: p, Projects: projects}).Setup()
	if err := r.Group("/admin/ai/skills").BindViews(); err != nil {
		t.Fatal(err)
	}
	if err := r.Group("/admin/menus").BindViews(); err != nil {
		t.Fatal(err)
	}
	p.AdminPages.GET("/probe", mw.PageAuthz("/api/probe"), func(c *web.Ctx) { c.WriteHeader(204) })
	p.AdminPages.GET("/probe-label", mw.PageAuthz("/api/menu/tree"), func(c *web.Ctx) {
		lookup := view.PrepareFragment(c, nil)["resource"].(func(string, string) *view.Resource)
		item := lookup("/admin/menus/new?id=1", "GET")
		c.WriteHeader(http.StatusOK)
		if item != nil {
			c.Writer().Write([]byte(item.Title))
		}
	})
	svc.SetResourceRoutes(routers.ResourceRoutesForTest(r))
	for _, reader := range []bool{false, true} {
		probe := httptest.NewRequest("GET", "/admin/probe-label", nil)
		if reader {
			probe.Header.Set("X-Test-Reader", "1")
		}
		labels := httptest.NewRecorder()
		r.ServeHTTP(labels, probe)
		if labels.Code != 200 || (reader && labels.Body.Len() != 0) || (!reader && labels.Body.String() != "新建资源") {
			t.Fatalf("资源标签与路由授权不符 %v %d %q", reader, labels.Code, labels.Body.String())
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/menus", nil)
		if reader {
			req.Header.Set("X-Test-Reader", "1")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != 200 || strings.Contains(body, `data-drawer-src="/admin/menus/new"`) == reader {
			t.Fatalf("资源页授权异常 %v %d %s", reader, rec.Code, body[:min(len(body), 380)])
		}
		nav, _, ok := strings.Cut(body, "</nav>")
		if !ok || strings.Contains(nav, "/admin/roles") || strings.Contains(nav, "/admin/administrators") {
			t.Fatal("侧栏包含未授权资源")
		}
		_, commands, ok := strings.Cut(body, `id="admin-command-data">`)
		commands, _, _ = strings.Cut(commands, "</script>")
		if !ok || !strings.Contains(commands, "/admin/menus") || strings.Contains(commands, "/admin/roles") || strings.Contains(commands, "menu:tree") {
			t.Fatalf("命令搜索包含未授权资源或缺少可见资源 %s", commands)
		}
	}
	for _, path := range []string{"/admin/menus/new", "/admin/probe"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-Test-Reader", "1")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("无权用户直接请求 %s 得到 %d", path, rec.Code)
		}
	}
	t.Run("SkillsMenu", func(t *testing.T) {
		project, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "技能授权测试"})
		if err != nil {
			t.Fatal(err)
		}
		const skills = "/admin/ai/skills"
		check := func(allowed, canProject bool) {
			t.Helper()
			get := func(path string) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				return rec
			}
			menus := get("/admin/menus")
			_, commands, ok := strings.Cut(menus.Body.String(), `id="admin-command-data">`)
			commands, _, _ = strings.Cut(commands, "</script>")
			if !ok || strings.Contains(commands, skills) != allowed || strings.Contains(menus.Body.String(), `href="/admin/ai/skills"`) != allowed {
				t.Fatalf("技能菜单与授权不符，预期可见 %v", allowed)
			}
			rec := get(skills)
			explicit := get(skills + "?project=" + project.ID)
			if allowed && canProject {
				if explicit.Code != http.StatusOK || !strings.Contains(explicit.Body.String(), project.ID) {
					t.Fatalf("工程技能页错误 %d", explicit.Code)
				}
			} else if explicit.Code != http.StatusForbidden || strings.Contains(explicit.Body.String(), project.ID) {
				t.Fatalf("无权读取工程时技能页错误 %d", explicit.Code)
			}
			if !allowed {
				if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), project.ID) {
					t.Fatalf("技能或工程读取权限缺失时响应 %d", rec.Code)
				}
				return
			}
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), project.ID) != canProject || !strings.Contains(rec.Body.String(), "content_auditor") && !strings.Contains(rec.Body.String(), "内容审核") || strings.Contains(rec.Body.String(), `action="/admin/ai/skills/toggle"`) {
				t.Fatalf("技能页面授权异常 %d", rec.Code)
			}
		}
		change := func(grant bool, path, code string) {
			t.Helper()
			action := e.AddPolicy
			if !grant {
				action = e.RemovePolicy
			}
			if ok, err := action("11", path, "GET", code); err != nil || !ok {
				t.Fatalf("修改测试角色失败 %v", err)
			}
		}
		check(false, false)
		change(true, skills, "ai:skill_read")
		check(true, false)
		change(true, "/api/project/list", "project:list")
		check(true, true)
		change(false, skills, "ai:skill_read")
		check(false, true)
		change(false, "/api/project/list", "project:list")
	})
	if os.Getenv("GOWP_HTML_UI_BROWSER") == "1" {
		srv := httptest.NewServer(r)
		defer srv.Close()
		out, err := exec.Command("python3", "../templates/testdata/html-ui/admin-resources.py", srv.URL).CombinedOutput()
		t.Log(string(out))
		if err != nil {
			t.Fatal(err)
		}
		for _, title := range []string{"留空内部资源", "留空外链资源", "空目录测试", "资料入口", "无权入口"} {
			var count int64
			if err := db.Table("sys_resource").Where("title = ?", title).Count(&count).Error; err != nil || count != 1 {
				t.Fatalf("资源 %s 未正确落库，数量 %d，错误 %v", title, count, err)
			}
		}
	}
}
