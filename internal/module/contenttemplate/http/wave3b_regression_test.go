package contenttemplatehttp

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type wave3bUpdateConflictStub struct {
	contenttemplatecontract.ContentTemplateService
	gotGet *contenttemplatedto.GetReq
}

func (s *wave3bUpdateConflictStub) Update(context.Context, *contenttemplatedto.UpdateReq) (*contenttemplatedto.TemplateResp, error) {
	return nil, contenttemplateenums.DraftVersionConflict()
}
func (s *wave3bUpdateConflictStub) Get(_ context.Context, req *contenttemplatedto.GetReq) (*contenttemplatedto.TemplateResp, error) {
	s.gotGet = req
	return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
}

func TestWave3BHandleUpdatePreserves409Conflict(t *testing.T) {
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	pageview.InstallOnRouter(r)
	r.Group("/api").POST("/contenttemplate/update", (&Handle{update: (&wave3bUpdateConflictStub{}).Update}).Update).JSON().OnSuccess(contenttemplateenums.MsgUpdateSuccess)

	body := bytes.NewBufferString(`{"id":"tpl-1","draftDocument":{"root":[]},"expectedVersion":2}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contenttemplate/update", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("草稿版本冲突应返回 409，实际 %d：%s", rec.Code, rec.Body.String())
	}
}

func TestWave3BAssignAndConditionsPassProjectIDToGet(t *testing.T) {
	stub := &wave3bUpdateConflictStub{}
	h := (&Handle{get: stub.Get, update: stub.Update})
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	pageview.InstallOnRouter(r)
	r.GET("/admin/content-templates/assign-form", h.ContentTemplateAssignForm).Fragment()
	r.POST("/admin/content-templates/assign", h.ContentTemplateAssignSave)
	r.GET("/admin/content-templates/conditions-form", h.ContentTemplateConditionsForm).Fragment()
	if err := r.Group("/admin/content-templates").BindViews(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/content-templates/assign-form?projectId=proj-A&recordId=tpl-B", nil)
	r.ServeHTTP(httptest.NewRecorder(), req)
	if stub.gotGet == nil || stub.gotGet.ProjectID != "proj-A" || stub.gotGet.ID != "tpl-B" {
		t.Fatalf("AssignForm 必须把 projectId 传入 svc.Get，实际 %+v", stub.gotGet)
	}

	stub.gotGet = nil
	req = httptest.NewRequest(http.MethodGet, "/admin/content-templates/conditions-form?projectId=proj-C&id=tpl-D", nil)
	r.ServeHTTP(httptest.NewRecorder(), req)
	if stub.gotGet == nil || stub.gotGet.ProjectID != "proj-C" || stub.gotGet.ID != "tpl-D" {
		t.Fatalf("ConditionsForm 必须把 projectId 传入 svc.Get，实际 %+v", stub.gotGet)
	}
}

func TestWave3BContentTemplatesHTMLFixes(t *testing.T) {
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/test-list", func(c *web.Ctx) {
		c.HTML(http.StatusOK, "admin/contenttemplate/content_templates.html", map[string]any{
			"csrf_token":    "tok",
			"lang":          "zh-CN",
			"t":             templates.TranslateFunc("zh-CN"),
			"langs":         templates.LanguageOptions("zh-CN"),
			"lang_redirect": "/admin/content-templates",
			"canAccess":     func(string, ...string) bool { return true },
			"resource": func(u, m string) *pageview.Resource {
				if m == "GET" || m == "POST" {
					return &pageview.Resource{URL: u, Title: u}
				}
				return nil
			},
			"Ready":           true,
			"EntityType":      "",
			"Category":        "",
			"BasePath":        "/admin/content-templates",
			"ImpactAvailable": false,
			"SelectedProject": "p2",
			"Projects": []projectcontract.ProjectResp{
				{ID: "p1", Name: "工程一"},
				{ID: "p2", Name: "工程二"},
			},
			"TemplateCount": 1,
			"Templates": []contenttemplatedto.TemplateListRowResp{
				{ID: "t1", Name: "无样例模板", EntityType: "product"},
			},
		})
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/test-list", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("渲染列表页失败：status=%d body=%s", rec.Code, rec.Body.String())
	}
	html := rec.Body.String()
	if strings.Contains(html, `<input type="hidden" name="project"`) {
		t.Errorf("多工程下筛选表单不应同时渲染 hidden project")
	}
	for _, want := range []string{`value="product_category"`, `value="product_brand"`, `value="product_tag"`, `value="article_category"`} {
		if !strings.Contains(html, want) {
			t.Errorf("筛选框缺少合法实体类型 %s", want)
		}
	}
	for _, bad := range []string{`value="category"`, `value="brand"`, `value="tag"`} {
		if strings.Contains(html, bad) {
			t.Errorf("筛选框不应包含无效实体类型 %s", bad)
		}
	}
	if !strings.Contains(html, `/admin/content-templates/assign-form?projectId=p2&amp;recordId=t1`) {
		t.Errorf("无预览样例的模板也必须渲染分配按钮")
	}
}
