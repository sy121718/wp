package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	blockservice "go_wp/internal/module/block/service"
	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/http"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestArticleVisualBodyNeedsBlockAndUpdateGrants(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	_ = casbin.Close()
	t.Cleanup(func() { _ = casbin.Close() })
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "正文权限"})
	if err != nil {
		t.Fatal(err)
	}
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	var user int64
	admin := e.Group("/admin", func(c *web.Ctx) { jet.AttachScope(c); c.Set("user_id", user); c.Next() })
	mod, err := contenthttp.NewContentModule(contenthttp.ContentDeps{Projects: projects, Platform: &platform.Platform{DB: db, Router: e, AdminPages: admin}})
	if err != nil {
		t.Fatal(err)
	}
	mod.Link(contenthttp.ContentDeps{Blocks: blockservice.NewService(db, projects, nil)})
	mod.Setup()
	if err := admin.BindViews(); err != nil {
		t.Fatal(err)
	}
	article, err := mod.Service.Create(ctx, &contentdto.CreateReq{ProjectID: project.ID, EntityType: "article", Slug: "visual", Data: map[string]any{"title": "授权测试", "body": "<p>正文</p>"}})
	if err != nil {
		t.Fatal(err)
	}
	read := func() *contentdto.ContentResp {
		t.Helper()
		item, err := mod.Service.Get(ctx, &contentdto.GetReq{ProjectID: project.ID, ID: article.ID})
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	post := func(action string, expected int) string {
		t.Helper()
		data := url.Values{"projectId": {project.ID}, "id": {article.ID}}
		if action == "body-mode" {
			data.Set("bodyMode", "rich")
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/articles/"+action, strings.NewReader(data.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != expected || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("用户 %d 请求 %s 得到 %d，预期 %d: %.300s", user, action, rec.Code, expected, rec.Body.String())
		}
		return rec.Body.String()
	}
	grant := func(path string) {
		t.Helper()
		if _, err := casbin.GetEnforcer().AddPolicy(strconv.FormatInt(user, 10), path, http.MethodPost, ""); err != nil {
			t.Fatal(err)
		}
	}
	user = 987654325
	grant("/api/block/create")
	post("visual-body", http.StatusForbidden)
	if got := read(); got.Revision != article.Revision || got.Data["bodyBlockId"] != article.Data["bodyBlockId"] {
		t.Fatal("只有区块创建权限时修改了文章")
	}
	user++
	grant("/api/content/update")
	post("visual-body", http.StatusForbidden)
	if read().Revision != article.Revision {
		t.Fatal("只有文章更新权限时修改了文章")
	}
	grant("/api/block/create")
	body := post("visual-body", http.StatusOK)
	visual := read()
	blockID, _ := visual.Data["bodyBlockId"].(string)
	if blockID == "" || visual.Data["bodyMode"] != "visual" || !strings.Contains(body, "/workbench?block="+blockID) {
		t.Fatalf("双授权未创建并关联正文区块：%+v %.300s", visual.Data, body)
	}
	checkRef := func() {
		t.Helper()
		refs, err := mod.Service.ListBlockSourceRefs(ctx, blockID)
		if err != nil || len(refs) != 1 || refs[0].Kind != blockcontract.UsageKindArticleBody || refs[0].EntityID != article.ID || refs[0].ProjectID != project.ID || refs[0].Label != "授权测试" {
			t.Fatalf("文章正文区块反查错误 %+v %v", refs, err)
		}
	}
	checkRef()
	post("body-mode", http.StatusOK)
	checkRef()
	if rich := read(); rich.Data["bodyMode"] != "rich" || rich.Data["bodyBlockId"] != blockID || rich.Data["body"] != article.Data["body"] {
		t.Fatalf("切换模式后丢失正文或区块：%+v", rich.Data)
	}
}
