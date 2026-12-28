package feature

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"gorm.io/gorm"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

const contentTemplateAdminDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"结构"}}]}`

type contentTemplateAdminEnv struct {
	engine    *web.Router
	db        *gorm.DB
	projectID string
	templates *contenttemplateservice.Service
}

func newContentTemplateAdminEnv(t *testing.T) *contentTemplateAdminEnv {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "结构模板后台页测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败：%v", err)
	}
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), nil)
	templatesSvc := contenttemplateservice.NewService(db, projects, nil)

	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	// 与生产装配一致：失败出口、成功出口与请求级取词都在场。
	pageview.InstallOnRouter(engine)
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	handle := contenttemplatehttp.NewHandle(templatesSvc, contenttemplatehttp.ContentTemplatePagePorts{Projects: projects, SampleProductID: products.SampleProductID})
	engine.GET("/admin/content-templates",
		handle.ContentTemplatesPage)
	if err := engine.Group("/admin/content-templates").BindViews(); err != nil {
		t.Fatal(err)
	}
	// 与生产路由一致：启用是 Action 写入口，表单编码。
	engine.POST("/api/contenttemplate/activate", contenttemplatehttp.NewHandle(templatesSvc).Activate)
	return &contentTemplateAdminEnv{engine: engine, db: db, projectID: project.ID, templates: templatesSvc}
}

func (e *contentTemplateAdminEnv) create(t *testing.T, name, entityType string) *contenttemplatedto.TemplateResp {
	t.Helper()
	res, err := e.templates.Create(context.Background(), &contenttemplatedto.CreateReq{
		EntityType: entityType, Name: name,
		DraftDocument: []byte(contentTemplateAdminDoc), ProjectID: e.projectID,
	})
	if err != nil {
		t.Fatalf("创建模板 %s 失败：%v", name, err)
	}
	return res
}

func (e *contentTemplateAdminEnv) getPage(t *testing.T) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/admin/content-templates?project="+e.projectID, nil)
	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("列表页应 200，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	assertNoContentTemplateInternalLeak(t, "内容模板列表页 HTML", body)
	if !strings.Contains(body, "</html>") {
		t.Fatalf("页面未渲染完整（缺 </html>）：%s", body)
	}
	return body
}

func TestContentTemplatesPageShowsStructureStateAndActivate(t *testing.T) {
	canActivate, canWorkbench := true, true
	allowed := func(_ *web.Ctx, path, method string) bool {
		if method == http.MethodGet && path == "/workbench" {
			return canWorkbench
		}
		return method == http.MethodPost && (path == "/api/contenttemplate/update" || (canActivate && path == "/api/contenttemplate/activate"))
	}
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: allowed,
		Resource: func(c *web.Ctx, path, method string) *pageview.Resource {
			if !allowed(c, path, method) {
				return nil
			}
			return &pageview.Resource{URL: path}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	env := newContentTemplateAdminEnv(t)
	if env == nil {
		return
	}
	ctx := context.Background()
	first := env.create(t, "站点页眉", contenttemplatemodel.EntityTypeHeader)
	second := env.create(t, "备用页眉", contenttemplatemodel.EntityTypeHeader)
	env.create(t, "页脚", contenttemplatemodel.EntityTypeFooter)

	if _, err := env.templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: second.ID}); err != nil {
		t.Fatalf("切换生效失败：%v", err)
	}

	body := env.getPage(t)
	for _, want := range []string{
		"当前生效",
		"设为生效",
		"页眉（结构模板）",
		"页脚（结构模板）",
		"/api/contenttemplate/activate",
		"引用未知",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("列表页缺少 %q", want)
		}
	}
	found := map[string]bool{}
	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			if tokens.Err() != io.EOF {
				t.Fatal(tokens.Err())
			}
		case html.StartTagToken:
			tag := tokens.Token()
			if tag.Data != "a" {
				continue
			}
			for _, attr := range tag.Attr {
				if attr.Key != "href" {
					continue
				}
				u, err := url.Parse(attr.Val)
				if err != nil {
					t.Fatal(err)
				}
				if u.Path != "/workbench" {
					continue
				}
				q := u.Query()
				if q.Get("entityType") != "header" {
					continue
				}
				if q.Get("projectId") != env.projectID || q.Has("entityId") {
					t.Fatalf("结构模板工程或实体参数错误 %s", u)
				}
				found[q.Get("template")] = true
			}
			continue
		default:
			continue
		}
		break
	}
	if !found[first.ID] || !found[second.ID] {
		t.Fatalf("页眉工作台入口缺失 %v", found)
	}
	if strings.Contains(body, "无引用") {
		t.Error("引用能力未装配时不得显示「无引用」（那是「查不出来」而不是「没有引用」）")
	}

	if strings.Contains(body, "无可视化编辑入口") {
		t.Error("结构模板应已打通可视化编辑入口")
	}
	if strings.Contains(body, "entityId=") {
		t.Error("结构模板的编辑入口不该带样例实体参数（无实体模式）")
	}

	canWorkbench = false
	if restricted := env.getPage(t); strings.Contains(restricted, `href="/workbench?`) || !strings.Contains(restricted, "/api/contenttemplate/activate") {
		t.Fatal("缺少工作台读取权限时应隐藏可视化入口，保留独立激活操作")
	}
	canActivate = false
	if restricted := env.getPage(t); strings.Contains(restricted, "/api/contenttemplate/activate") || strings.Contains(restricted, "设为生效") || !strings.Contains(restricted, "当前生效") {
		t.Fatal("仅有更新权限时应显示当前状态并隐藏激活操作")
	}
	canActivate = true
	form := url.Values{"id": {first.ID}}
	req := httptest.NewRequest(http.MethodPost,
		"/api/contenttemplate/activate",
		strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	env.engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("切换生效应返回成功片段（200），实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	assertNoContentTemplateInternalLeak(t, "启用成功片段", rec.Body.String())
	if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("启用成功应走 Action JSON，实际 hdr=%q ct=%q", rec.Header().Get("X-UI-Action"), rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "操作成功") {
		t.Fatalf("启用成功应走公共成功出口：%s", rec.Body.String())
	}

	gotFirst, err := env.templates.Get(ctx, &contenttemplatedto.GetReq{ID: first.ID})
	if err != nil {
		t.Fatalf("读取第一套模板失败：%v", err)
	}
	gotSecond, err := env.templates.Get(ctx, &contenttemplatedto.GetReq{ID: second.ID})
	if err != nil {
		t.Fatalf("读取第二套模板失败：%v", err)
	}
	if !gotFirst.IsDefault || gotSecond.IsDefault {
		t.Fatalf("切换后应第一套生效、第二套失效，实际 first=%v second=%v",
			gotFirst.IsDefault, gotSecond.IsDefault)
	}
}

func TestContentTemplatesActivateRejectsMissingID(t *testing.T) {
	env := newContentTemplateAdminEnv(t)
	if env == nil {
		return
	}
	req := httptest.NewRequest(http.MethodPost,
		"/api/contenttemplate/activate",
		strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	env.engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing id status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertNoContentTemplateInternalLeak(t, "缺 id 失败片段", rec.Body.String())
	if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Body.String(), `"code":400`) {
		t.Fatalf("失败应返回 Action JSON 400：hdr=%q %s", rec.Header().Get("X-UI-Action"), rec.Body.String())
	}
}
