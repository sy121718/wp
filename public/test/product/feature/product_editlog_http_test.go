package feature

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	productdto "go_wp/internal/module/product/dto"
	producthttp "go_wp/internal/module/product/http"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

func TestProductEditHistoryHTTP(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	if err := casbin.InitCasbin(f.db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := casbin.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := actor.WithActor(t.Context(), actor.Actor{ID: 321, Name: "商品编辑"})
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(attrTemplateRoot(), true))
	admin := engine.Group("/admin", func(c *web.Ctx) {
		jet.AttachScope(c)
		c.Set("user_id", int64(321))
		c.Next()
	})
	projects := projectservice.NewService(f.db)
	module := producthttp.NewProductModule(producthttp.ProductDeps{
		Projects: projects, ModuleSettings: projects, MasterData: f.changes,
		Platform: &platform.Platform{DB: f.db, Router: engine, AdminPages: admin, API: engine.Group("/api")},
	})
	module.Setup()
	if err := admin.BindViews(); err != nil {
		t.Fatal(err)
	}
	p, err := module.Service.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "原始商品名", Slug: "history-http"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "权限隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	read := func(project, id string, page, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/admin/products/changes?projectId=%s&id=%s&page=%d", project, id, page), nil)
		engine.ServeHTTP(rec, req)
		if rec.Code != want || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("片段响应 %d，期望 %d，%.450s", rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}
	if _, err := casbin.GetEnforcer().AddPolicy("321", "/api/masterdata/change/list", "GET", "masterdata:list"); err != nil {
		t.Fatal(err)
	}
	read(f.projectID, p.ID, 1, 403)
	if _, err := casbin.GetEnforcer().AddPolicy("321", "/api/masterdata/change/entity", "GET", "masterdata:entity"); err != nil {
		t.Fatal(err)
	}
	read(f.projectID, "bad-id", 1, 400)
	read(f.projectID, p.ID, -1, 400)
	read(other.ID, p.ID, 1, 404)
	read(f.projectID, uuid.NewString(), 1, 404)
	for i := 1; i <= 6; i++ {
		name := fmt.Sprintf("临时改名-%d", i)
		if _, err := module.Service.Update(ctx, &productdto.UpdateReq{ID: p.ID, ProjectID: f.projectID, Name: &name}); err != nil {
			t.Fatal(err)
		}
	}
	first := read(f.projectID, p.ID, 1, 200)
	if !strings.Contains(first, "商品编辑") || !strings.Contains(first, "临时改名-6") || !strings.Contains(first, "临时改名-5") ||
		!strings.Contains(first, "/admin/products/changes?") || !strings.Contains(first, "page=2") || strings.Contains(first, p.Name) || !strings.Contains(first, "</ol>") {
		t.Fatalf("首页未展示近期记录与下页入口 %.850s", first)
	}
	last := read(f.projectID, p.ID, 999, 200)
	if !strings.Contains(last, p.Name) || strings.Contains(last, "临时改名-6") || !strings.Contains(last, "page=1") {
		t.Fatalf("末页未显示创建记录与上一页入口 %.850s", last)
	}
}
