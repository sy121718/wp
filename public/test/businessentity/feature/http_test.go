package feature

import (
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"go_wp/internal/middleware/builtin"
	adminservice "go_wp/internal/module/admin/service"
	aiservice "go_wp/internal/module/ai/service"
	businessdto "go_wp/internal/module/businessentity/dto"
	businesshttp "go_wp/internal/module/businessentity/http"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"gorm.io/gorm"
)

type governanceCSRF struct{}

func (governanceCSRF) Get(*web.Ctx) string         { return "governance-test-token" }
func (governanceCSRF) Save(*web.Ctx, string) error { return nil }

type governanceHTTP struct {
	router *web.Router
	db     *gorm.DB
	id     int64
}

func newGovernanceHTTP(t *testing.T) *governanceHTTP {
	t.Helper()
	db := foundationDB(t)
	var dbname string
	if err := db.Raw("SELECT current_database()").Scan(&dbname).Error; err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(os.Getenv("PGPORT"))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Init(database.Config{Driver: "postgres", ServerMode: "test", DBName: dbname, Host: os.Getenv("PGHOST"), Port: port, User: os.Getenv("PGUSER"), Password: os.Getenv("PGPASSWORD")}); err != nil {
		t.Fatal(err)
	}
	if err := i18n.LoadCache(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := i18n.Close(); err != nil {
			t.Error(err)
		}
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := casbin.Close(); err != nil {
			t.Error(err)
		}
	})
	var id int64
	if err := db.Table("sys_admin").Where("status=1 AND is_admin=1").Order("id").Pluck("id", &id).Error; err != nil || id == 0 {
		t.Fatalf("缺真实隔离超管: %v", err)
	}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	r.Use(view.FailureMiddleware(view.RenderFailure), func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	pages := r.Group("/admin", func(c *web.Ctx) { c.Set("user_id", id); c.Set("username", "governance-fixture"); c.Next() }, builtin.ActorContextMiddleware(), builtin.CSRFMiddlewareWith(governanceCSRF{}))
	pages = pages.WithBeforeHandler(mw.AdminIdempotencyMiddleware(aiservice.NewOpenAPIIdempotencyStore(db)))
	view.SetAdminPort(view.AdminPort{Resource: func(c *web.Ctx, path, method string) *view.Resource {
		ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
		if err != nil || !ok {
			return nil
		}
		return &view.Resource{URL: path, Title: "治理操作"}
	}, CSRFToken: func(*web.Ctx) string { return "governance-test-token" }, CanAccess: func(c *web.Ctx, p, m string) bool {
		ok, err := mw.EnforceForUser(mw.GetUserID(c), p, m)
		return err == nil && ok
	}})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	mod, err := businesshttp.NewBusinessentityModule(businesshttp.Deps{Platform: &platform.Platform{DB: db, Router: r, AdminPages: pages}, Admin: adminservice.NewService(db), Projects: projectStub{}})
	if err != nil {
		t.Fatal(err)
	}
	mod.Setup()
	if err := pages.Group("/business-entities").BindViews(); err != nil {
		t.Fatal(err)
	}
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	r.StaticFS("/static", assets)
	return &governanceHTTP{r, db, id}
}
func (e *governanceHTTP) request(t *testing.T, path string, form url.Values, csrf bool) *httptest.ResponseRecorder {
	t.Helper()
	method := "GET"
	if form != nil {
		method = "POST"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if csrf {
			req.Header.Set("X-CSRF-Token", "governance-test-token")
		}
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}
func (e *governanceHTTP) allow(t *testing.T, path, method string) {
	t.Helper()
	if _, err := casbin.GetEnforcer().AddPolicy(strconv.FormatInt(e.id, 10), path, method, "businessentity:test"); err != nil {
		t.Fatal(err)
	}
}
func TestGovernanceHTTPAuthorizationCSRFAndRevision(t *testing.T) {
	e := newGovernanceHTTP(t)
	// 清空只作用于独占克隆库中的enforcer，不依赖出厂超管角色策略。
	casbin.GetEnforcer().ClearPolicy()
	if rec := e.request(t, "/admin/business-entities", nil, false); rec.Code != 403 {
		t.Fatalf("无权页面未拒绝: %d", rec.Code)
	}
	path := "/admin/business-entities/create"
	form := url.Values{"code": {"http-entity"}, "name": {"HTTP主体"}, "reason": {"HTTP创建"}}
	e.allow(t, "/admin/business-entities", "GET")
	if rec := e.request(t, path, form, true); rec.Code != 403 {
		t.Fatalf("GET权限放行POST: %d %.400s", rec.Code, rec.Body.String())
	}
	e.allow(t, path, "POST")
	if rec := e.request(t, path, form, false); rec.Code != 403 {
		t.Fatalf("无CSRF放行: %d %.400s", rec.Code, rec.Body.String())
	}
	rec := e.request(t, path, form, true)
	if rec.Code != 200 || rec.Header().Get("X-UI-Action") != "1" {
		t.Fatalf("非真实Action成功: %d %.500s", rec.Code, rec.Body.String())
	}
	var row struct {
		ID           string
		AuthRevision int64
		Name         string
	}
	if err := e.db.Table("business_entities").Select("id,auth_revision,name").Where("code=?", "http-entity").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Name != "HTTP主体" || row.AuthRevision != 1 {
		t.Fatalf("DB回读错误: %+v", row)
	}
	e.allow(t, "/admin/business-entities/status", "POST")
	rec = e.request(t, "/admin/business-entities/status", url.Values{"subjectId": {row.ID}, "expectedAuthRevision": {"9"}, "reason": {"保留失败输入"}, "enabled": {"false"}}, true)
	if rec.Code != 409 || rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Body.String(), `"code":409`) {
		t.Fatalf("revision失败协议错误: %d %.500s", rec.Code, rec.Body.String())
	}
	var revision int64
	if err := e.db.Table("business_entities").Where("id=?", row.ID).Pluck("auth_revision", &revision).Error; err != nil || revision != 1 {
		t.Fatalf("409仍然写库: %d %v", revision, err)
	}
	e.allow(t, "/admin/business-entities/detail", "GET")
	for _, path := range []string{"/admin/business-entities", "/admin/business-entities/detail?subjectId=" + row.ID} {
		rec = e.request(t, path, nil, false)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "</table>") {
			t.Fatalf("页面渲染失败 %s: %d %.900s", path, rec.Code, rec.Body.String())
		}
	}
	if err := e.db.Table("sys_admin").Where("id=?", e.id).Update("is_admin", 0).Error; err != nil {
		t.Fatal(err)
	}
	rec = e.request(t, "/admin/business-entities/detail?subjectId="+row.ID, nil, false)
	if rec.Code != 403 {
		t.Fatalf("普通管理员仍能治理: %d %.400s", rec.Code, rec.Body.String())
	}
	t.Logf("POST create=200; missing CSRF=403; GET-only POST=403; stale=409; DB entity=%s revision=%d", row.ID, revision)
}

func TestGovernanceEnumLabelsRenderInBothLanguages(t *testing.T) {
	e := newGovernanceHTTP(t)
	var status, capability string
	e.router.GET("/enum/detail", func(*web.Ctx) (any, error) {
		return &businessdto.GovernanceDetail{
			Subject: businessdto.SubjectResp{ID: "test", Code: "test", Name: "测试主体", Status: status},
			Members: []businessdto.MemberResp{{AdminID: 1, Status: status}},
			Sites:   []businessdto.SiteGrantResp{{AdminID: 1, Status: status, Capability: businessdto.Capability(capability)}},
		}, nil
	}).Page("admin/businessentity/detail.html")
	e.router.GET("/enum/index", func(*web.Ctx) (any, error) {
		return &businessdto.SubjectPage{Items: []businessdto.SubjectResp{{ID: "test", Code: "test", Name: "测试主体", Status: status}}}, nil
	}).Page("admin/businessentity/index.html")
	if err := e.router.Group("/enum").BindViews(); err != nil {
		t.Fatal(err)
	}
	states := []string{"active", "disabled", "revoked", "unexpected"}
	caps := []string{"view", "edit", "launch", "stock", "unexpected"}
	for _, language := range []string{"zh-CN", "en-US"} {
		labels := []string{"已启用", "已停用", "已撤销", "未知"}
		capLabels := []string{"查看", "编辑", "投放", "仓储", "未知"}
		if language == "en-US" {
			labels = []string{"Active", "Disabled", "Revoked", "Unknown"}
			capLabels = []string{"View", "Edit", "Launch", "Stock", "Unknown"}
		}
		for i, state := range states {
			for j, cap := range caps {
				status, capability = state, cap
				for _, path := range []string{"/enum/index", "/enum/detail"} {
					req := httptest.NewRequest("GET", path, nil)
					req.Header.Set("Accept-Language", language)
					rec := httptest.NewRecorder()
					e.router.ServeHTTP(rec, req)
					body := rec.Body.String()
					if rec.Code != 200 || !strings.Contains(body, "<span>"+labels[i]+"</span>") {
						t.Fatalf("状态未取词 %s %s %s: %d", path, language, state, rec.Code)
					}
					if path == "/enum/detail" && !strings.Contains(body, "<span>"+capLabels[j]+"</span>") {
						t.Fatalf("能力未取词 %s %s", language, cap)
					}
					if strings.Contains(body, ">"+state+"<") || strings.Contains(body, ">"+cap+"<") {
						t.Fatalf("内部枚举泄露 %s %s %s", language, state, cap)
					}
				}
			}
		}
	}
}
