package feature

import (
	contentenums "go_wp/internal/module/content/enums"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go_wp/pkg/web"

	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/http"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
	"go_wp/public/test/support/htmltest"
)

func TestArticleEditSaveFailureKeepsPostValues(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	id := uuid.NewString()
	if err := db.Exec(`INSERT INTO contents (id, project_id, entity_type, slug, revision, data, create_time, update_time) VALUES (?, ?, 'article', 'old-slug', 1, ?::jsonb, now(), now())`, id, projectID, `{"title":"旧标题","body":"<p>旧正文</p>","seoTitle":"旧 SEO"}`).Error; err != nil {
		t.Fatalf("插入旧文章失败: %v", err)
	}
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	h := contenthttp.NewHandle(svc, nil)
	e.SuccessFragment().POST("/admin/articles/update", h.ArticleUpdate).OnSuccess(contentenums.OkSaved, "已保存。")
	e.GET("/admin/articles/edit", h.ArticleEditPage)
	if err := e.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}

	posted := url.Values{
		"id": {id}, "projectId": {projectID}, "title": {"草稿 & <特别> \"引号\""},
		"body":    {"<h2>新正文 &amp; 内容</h2><p>第二段</p>"},
		"excerpt": {"第一行\n第二行"}, "featuredImage": {"https://img.example/cover?a=1&b=2"},
		"focusKeyword": {"新关键词"},
	}

	if err := db.Exec(`ALTER TABLE contents ADD CONSTRAINT article_save_failure_test CHECK (revision < 2)`).Error; err != nil {
		t.Fatalf("安装测试写入约束失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/update", strings.NewReader(posted.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("数据库拒绝应回 500，实际 status=%d body=%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("失败不该发 302，得到 Location=%q", loc)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") || rec.Header().Get("X-UI-Action") != "" {
		t.Errorf("文章保存失败应返回 HTML 错误片段，实际响应头 %v", rec.Header())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "系统内部错误") || !strings.Contains(body, `data-ui-error`) || !strings.Contains(body, `role="alert"`) {
		t.Errorf("响应应含归口文案：%s", body)
	}

	if strings.Contains(body, "</html>") || strings.Contains(body, `action="/admin/articles/update"`) {
		t.Errorf("失败响应不该含页壳：%s", body)
	}

	if strings.Contains(body, "article_save_failure_test") || strings.Contains(body, "SQLSTATE") {
		t.Error("数据库内部错误泄漏")
	}
	old, err := svc.Get(req.Context(), &contentdto.GetReq{ProjectID: projectID, ID: id})
	if err != nil || old.Data["title"] != "旧标题" || old.Data["body"] != "<p>旧正文</p>" || old.Data["seoTitle"] != "旧 SEO" {
		t.Fatalf("失败后旧文章应保持不变: item=%+v err=%v", old, err)
	}
}

func articleFormRouter(t *testing.T, svc *contentservice.Service) *web.Router {
	t.Helper()
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	// 与生产路由一致：统一失败/成功出口由装配方注册，路由声明 `.Fragment()`。
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	h := contenthttp.NewHandle(svc, nil)
	e.GET("/admin/articles/new", h.ArticleNewPage)
	e.Group("").Fragment().POST("/admin/articles/create", h.ArticleCreate)
	e.SuccessFragment().POST("/admin/articles/update", h.ArticleUpdate).OnSuccess(contentenums.OkSaved, "已保存。")
	e.GET("/admin/articles/edit", h.ArticleEditPage)
	if err := e.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestArticleFeaturedImageAltSurvivesSaveAndReopen(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	id := uuid.NewString()
	if err := db.Exec(`INSERT INTO contents (id, project_id, entity_type, slug, revision, data, create_time, update_time) VALUES (?, ?, 'article', 'alt-post', 1, ?::jsonb, now(), now())`, id, projectID, `{"title":"原标题"}`).Error; err != nil {
		t.Fatalf("插入文章失败: %v", err)
	}
	e := articleFormRouter(t, svc)

	posted := url.Values{
		"id": {id}, "projectId": {projectID}, "title": {"原标题"}, "body": {"<p>正文</p>"},
		"featuredImage":    {"/storage/image/cover.webp"},
		"featuredImageAlt": {"访客看到的图注"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/update", strings.NewReader(posted.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", rec.Code, rec.Body.String())
	}
	saved, err := svc.Get(req.Context(), &contentdto.GetReq{ProjectID: projectID, ID: id})
	if err != nil || saved.Data["featuredImageAlt"] != "访客看到的图注" {
		t.Fatalf("封面替代文字应随文章保存: item=%+v err=%v", saved, err)
	}

	edit := httptest.NewRecorder()
	e.ServeHTTP(edit, httptest.NewRequest(http.MethodGet, "/admin/articles/edit?id="+id+"&projectId="+projectID, nil))
	if edit.Code != http.StatusOK {
		t.Fatalf("重开编辑页失败: %d", edit.Code)
	}
	if body := edit.Body.String(); !strings.Contains(body, `name="featuredImageAlt"`) || !strings.Contains(body, `value="访客看到的图注"`) {
		t.Fatalf("重开编辑页应回填已保存的替代文字")
	}
}

func TestArticlePublicMetadataForm(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	e := articleFormRouter(t, svc)
	request := func(path string, form url.Values, status int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/admin/articles/"+path, nil)
		if form != nil {
			req = httptest.NewRequest(http.MethodPost, "/admin/articles/"+path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s 状态 %d，期望 %d，响应 %s", path, rec.Code, status, rec.Body.String())
		}
		return rec.Body.String()
	}
	newForm := htmltest.PostForm(t, request("new?projectId="+projectID, nil, 200), "/admin/articles/create")
	for _, key := range []string{"author", "publishedAt", "updatedAt"} {
		if !strings.Contains(newForm, `name="`+key+`"`) {
			t.Fatalf("新建表单缺少 %s", key)
		}
	}
	const timestamp = "2025-02-02T12:00:00.123400+08:00"
	form := url.Values{
		"projectId": {projectID}, "slug": {"metadata-post"}, "title": {"署名测试"},
		"author": {"  编辑 & 作者  "}, "publishedAt": {"2025-02-29"}, "updatedAt": {timestamp},
	}
	request("create", form, 400)
	form.Set("publishedAt", "2025-02-01")
	request("create", form, 200)
	items, err := svc.List(t.Context(), &contentdto.ListReq{ProjectID: projectID, EntityType: "article", Keyword: "署名测试"})
	if err != nil || len(items) != 1 {
		t.Fatalf("新建结果不唯一 %v, %v", items, err)
	}
	id := items[0].ID
	read := func() *contentdto.ContentResp {
		t.Helper()
		item, err := svc.Get(t.Context(), &contentdto.GetReq{ProjectID: projectID, ID: id})
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	edit := func() string {
		return htmltest.PostForm(t, request("edit?id="+id+"&projectId="+projectID, nil, 200), "/admin/articles/update")
	}
	body := edit()
	for _, want := range []string{`value="编辑 &amp; 作者"`, `value="2025-02-01"`, `value="` + timestamp + `"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("编辑表单回显缺少 %s", want)
		}
	}
	old := url.Values{"projectId": {projectID}, "id": {id}, "title": {"旧表单修改"}, "slug": {"changed-post"}}
	request("update", old, 200)
	saved := read()
	if saved.Slug != "changed-post" || saved.Data["author"] != "编辑 & 作者" || saved.Data["publishedAt"] != "2025-02-01" || saved.Data["updatedAt"] != timestamp {
		t.Fatalf("旧表单修改路径时丢失公开信息：%+v", saved)
	}
	old.Set("author", "不可保存")
	old.Set("publishedAt", "2025-02-02T05:00:00Z") // 晚于已存的修改时间。
	request("update", old, 400)
	old.Set("publishedAt", "2025-02-02T04:00:00")
	request("update", old, 400)
	if after := read(); after.Revision != saved.Revision || after.Data["author"] != "编辑 & 作者" {
		t.Fatalf("日期无效时仍写入了内容：%+v", after)
	}
	old.Set("author", "更新署名")
	old.Set("publishedAt", "2025-02-02T04:00:00Z")
	request("update", old, 200)
	if after := read(); after.Data["author"] != "更新署名" || after.Data["publishedAt"] != "2025-02-02T04:00:00Z" || after.Data["updatedAt"] != timestamp {
		t.Fatalf("部分更新未保留原始精度：%+v", after)
	}
	for _, key := range []string{"author", "publishedAt", "updatedAt"} {
		old.Set(key, "")
	}
	request("update", old, 200)
	after := read()
	for _, key := range []string{"author", "publishedAt", "updatedAt"} {
		if after.Data[key] != "" {
			t.Fatalf("未清空 %s：%+v", key, after)
		}
	}
	if body := edit(); strings.Contains(body, timestamp) || strings.Contains(body, "更新署名") {
		t.Fatal("重新打开仍显示旧的署名或日期")
	}
}
