package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/http"
	contentservice "go_wp/internal/module/content/service"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestArticleCategoryArchiveReadAndWrite(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	ctx := t.Context()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "分类归档工程"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	main, err := sites.GetDefaultSite(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: project.ID, Code: "branch", Name: "副站", PrimaryDomain: "categories.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	contents := contentservice.NewService(db, nil, nil)
	registry := core.NewEntitySourceRegistry()
	if err := contents.RegisterEntityTypes(registry); err != nil {
		t.Fatal(err)
	}
	tpl := contenttemplateservice.NewService(db, projects, registry)
	instances := presentationservice.NewService(db, tpl, registry, projects, nil, pubservice.NewService(db), presentationservice.WithPerformanceAudit(support.MobileAudit))
	instances.Link(presentationservice.PresentationLinkDeps{Sites: sites})
	h := contenthttp.NewHandle(contents, nil, contenthttp.ArticlePagePorts{Projects: projects, Templates: tpl, Sites: sites, PublishInstances: instances})
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(e)
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, _, _ string) bool { return true }})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	e.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Next() })
	routes := e.Group("/admin/article-categories").Scene("content")
	routes.Stream().GET("/preview", web.NoStore, h.ArticleCategoryPreview)
	routes.GET("/list", h.ArticleCategoriesPage).Page("admin/content/article_categories.html")
	routes.GET("/detail", h.ArticleCategoryEditPage).Page("admin/content/article_category_edit.html")
	routes.Fragment().POST("/visual", h.ArticleCategoryVisualOpen)
	routes.Fragment().POST("/create", h.ArticleCategoryCreate)
	if err := routes.BindViews(); err != nil {
		t.Fatal(err)
	}
	request := func(action string, form url.Values, status int) string {
		t.Helper()
		path := "/admin/article-categories/" + action
		var req *http.Request
		if action == "preview" || action == "detail" || action == "list" {
			req = httptest.NewRequest(http.MethodGet, path+"?"+form.Encode(), nil)
		} else {
			req = httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s 状态 %d 期望 %d: %.500s", action, rec.Code, status, rec.Body.String())
		}
		if action == "preview" && rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("预览不得缓存")
		}
		return rec.Body.String()
	}
	body := request("create", url.Values{"mode": {"inline"}, "siteId": {second.ID}, "projectId": {project.ID}, "title": {"副站专栏"}, "slug": {"branch-news"}}, http.StatusOK)
	cats, err := contents.ListAllArticleCategories(ctx, project.ID)
	if err != nil || len(cats) != 1 {
		t.Fatalf("内联创建失败 %v %+v", err, cats)
	}
	cat := cats[0]
	if !strings.Contains(body, `name="categoryIds" value="`+cat.ID+`" checked`) || !strings.Contains(body, "副站专栏") {
		t.Fatalf("未选中新建分类: %s", body)
	}
	form := url.Values{"projectId": {project.ID}, "id": {cat.ID}, "siteId": {second.ID}}
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "独立工程"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := sites.GetDefaultSite(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"list", "detail", "preview"} {
		request(action, url.Values{"projectId": {project.ID}, "id": {cat.ID}, "siteId": {foreign.ID}}, http.StatusNotFound)
		request(action, url.Values{"projectId": {project.ID}, "id": {cat.ID}, "siteId": {"broken"}}, http.StatusBadRequest)
	}
	request("preview", url.Values{"projectId": {project.ID}, "id": {"broken"}}, http.StatusBadRequest)
	const preview = "/admin/article-categories/preview"
	if body := request("detail", form, http.StatusOK); strings.Contains(body, preview) || !strings.Contains(body, "/admin/article-categories/visual") {
		t.Fatal("缺少归档时应只提供可视化创建入口")
	}
	request("preview", form, http.StatusNotFound)
	read := func(site string) contentdto.ArticleCategoryRowResp {
		t.Helper()
		rows, err := contentservice.ArticleCategoryRows(ctx, contents, instances, project.ID, site, "副站")
		if err != nil || len(rows) != 1 || rows[0].ID != cat.ID {
			t.Fatalf("读取分类失败: %v %+v", err, rows)
		}
		return rows[0]
	}
	if row := read(second.ID); row.ArchivePath != "" || row.Published {
		t.Fatalf("只读查询不应创建归档: %+v", row)
	}
	body = request("visual", form, http.StatusOK)
	if !strings.Contains(body, "data-article-category-visual-link") || !strings.Contains(body, "/workbench?instance=") || !strings.Contains(body, cat.ID) {
		t.Fatalf("工作台地址错误 %s", body)
	}
	if row := read(main.ID); row.ArchivePath != "" || row.Published {
		t.Fatalf("默认站点误读副站归档 %+v", row)
	}
	row := read(second.ID)
	if row.ArchivePath != "/blog/branch-news" || !row.Published {
		t.Fatalf("副站归档未激活 %+v", row)
	}
	if body := request("list", form, http.StatusOK); !strings.Contains(body, row.ArchivePath) || !strings.Contains(body, "副站专栏") || !strings.Contains(body, "siteId="+second.ID) || !strings.Contains(body, `name="siteId" value="`+second.ID+`"`) || !strings.Contains(body, "artcat-filter-project") {
		t.Fatalf("副站列表失去路径或站点: %.300s", body)
	}
	if body := request("detail", form, http.StatusOK); strings.Count(body, preview) != 1 || !strings.Contains(body, second.ID) {
		t.Fatal("已有归档未提供本站预览")
	}
	if body := request("preview", form, http.StatusOK); !strings.Contains(body, "<html") {
		t.Fatalf("预览缺少独立文档: %.200s", body)
	}
	form.Del("siteId")
	request("preview", form, http.StatusNotFound)
	store, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), second.ID)
	if err != nil {
		t.Fatal(err)
	}
	states, err := instances.ArchiveStates(ctx, project.ID, second.ID, contentcontract.EntityTypeArticleCategory, []string{cat.ID})
	if err != nil {
		t.Fatal(err)
	}
	artifact, _, err := store.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, states[cat.ID].ActivePath)
	if err != nil || artifact == nil {
		t.Fatalf("读取副站已激活归档失败: %v", err)
	}
	if !strings.Contains(string(artifact.Entries["index.html"]), `rel="canonical" href="https://categories.example.org/blog/branch-news"`) {
		t.Fatal("副站分类归档未使用该站点的主域名")
	}
	if err := store.Deactivate(states[cat.ID].ActivePath); err != nil {
		t.Fatal(err)
	}
	if row := read(second.ID); row.Published || row.ArchivePath == "" {
		t.Fatalf("下线后仍应保留配置但不算发布 %+v", row)
	}
}
