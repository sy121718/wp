package feature

import (
	"context"
	"encoding/csv"
	blockservice "go_wp/internal/module/block/service"
	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/http"
	contentservice "go_wp/internal/module/content/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestArticleExportAllPagesAndSelection(t *testing.T) {
	engine, db, svc, pid := newArticlePagingEnv(t)
	seedArticles(t, db, pid, 200)
	h := contenthttp.NewHandle(svc, nil)
	pageview.InstallOnRouter(engine)
	engine.Group("").Stream().GET("/admin/articles/export", h.ArticlesExport)
	read := func(query string, status int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles/export?projectId="+pid+"&"+query, nil))
		if rec.Code != status {
			t.Fatalf("%s 状态 %d，响应 %.200s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	raw := read("format=csv&fields=slug", 200)
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 201 || rows[200][0] != "art-0199" {
		t.Fatalf("CSV %v, 条数 %d，内容 %.80s", err, len(rows), raw)
	}
	var ids []string
	if err := db.Table("contents").Where("project_id=? AND slug IN ?", pid, []string{"art-0198", "art-0199"}).Pluck("id", &ids).Error; err != nil || len(ids) != 2 {
		t.Fatalf("末页 %v", err)
	}
	var data []map[string]any
	for _, sep := range []string{",", "&ids="} {
		raw = read("format=json&fields=slug&ids="+strings.Join(ids, sep), 200)
		if err := json.Unmarshal([]byte(raw), &data); err != nil || len(data) != 2 || data[1]["slug"] != "art-0199" {
			t.Fatalf("JSON %v %.200s", err, raw)
		}
	}
	for _, bad := range []string{"ids=", "ids=bad", "ids=" + ids[0] + ",bad", "page=no"} {
		read("format=json&"+bad, 400)
	}
}
func TestArticleCreateRequiresSeparateVisualGrant(t *testing.T) {
	engine, db, svc, pid := newArticlePagingEnv(t)
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = casbin.Close() })
	grant := func(path, code string) {
		if _, err := casbin.GetEnforcer().AddPolicy([]string{"812", path, "POST", code}); err != nil {
			t.Fatal(err)
		}
	}
	grant("/api/content/create", "content:create")
	svc.Link(contentservice.ContentLinkDeps{Blocks: blockservice.NewService(db, projectservice.NewService(db), nil)})
	h := contenthttp.NewHandle(svc, nil)
	pageview.InstallOnRouter(engine)
	engine.Group("", func(c *web.Ctx) { c.Set("user_id", int64(812)); c.Next() }).Fragment().POST("/admin/articles/create", mw.PageAuthzAs("/api/content/create", http.MethodPost), h.ArticleCreate)
	if err := engine.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}
	post := func(visual, slug string, status int) {
		t.Helper()
		rec := httptest.NewRecorder()
		form := url.Values{"projectId": {pid}, "slug": {slug}, "title": {"文章"}, "body": {"<p>原始正文</p>"}, "openVisual": {visual}}
		req := httptest.NewRequest("POST", "/admin/articles/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("状态 %d %.400s", rec.Code, rec.Body.String())
		}
	}
	post(" 1 ", "visual", 403)
	list, err := svc.List(context.Background(), &contentdto.ListReq{ProjectID: pid, EntityType: "article"})
	if err != nil || len(list) != 0 {
		t.Fatalf("拒绝后不应有文章 %v %v", list, err)
	}
	post("", "plain", 200)
	grant("/api/block/create", "block:create")
	post("1", "visual", 200)
	list, err = svc.List(context.Background(), &contentdto.ListReq{ProjectID: pid, EntityType: "article"})
	if err != nil || len(list) != 2 || list[0].Data["bodyMode"] != "visual" || list[0].Data["bodyBlockId"] == nil {
		t.Fatalf("授权后应创建区块 %v %v", list, err)
	}
}
