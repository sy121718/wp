package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentservice "go_wp/internal/module/content/service"
	pagemodel "go_wp/internal/module/page/model"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestArticleImportCopiesIntoSelectedSiteOnly(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	ctx := t.Context()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "文章导入工程"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "独立工程"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	target, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: project.ID, Code: "copy", Name: "副站", PrimaryDomain: "copy.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := sites.GetDefaultSite(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	contents := contentservice.NewService(db, nil, nil)
	article, err := contents.Create(ctx, &contentdto.CreateReq{ProjectID: project.ID, EntityType: "article", Slug: "copy-article", Data: map[string]any{"title": "来源标题", "body": "<p>复制时的正文</p>"}})
	if err != nil {
		t.Fatal(err)
	}
	pages := pageservice.NewService(db, nil, pubservice.NewService(db), projects, nil, nil, nil, nil)
	pages.Link(pageservice.PageLinkDeps{Sites: sites})
	h := contenthttp.NewHandle(contents, nil, contenthttp.ArticlePagePorts{Projects: projects, Sites: sites, Pages: pages})
	router := web.New(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Group("/admin/articles").Fragment().POST("/import-page", h.ArticleImportCreate)
	if err := router.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}
	post := func(projectID, siteID string, status int) string {
		t.Helper()
		form := url.Values{"id": {article.ID}, "projectId": {projectID}, "siteId": {siteID}, "draftPath": {"/copied"}}
		req := httptest.NewRequest(http.MethodPost, "/admin/articles/import-page", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("导入工程 %s 站点 %s，预期 %d，得到 %d %s", projectID, siteID, status, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	copies := func() []pagemodel.PageEntity {
		t.Helper()
		var rows []pagemodel.PageEntity
		if err := db.Where("source_article_id = ?", article.ID).Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		return rows
	}
	post(project.ID, foreign.ID, 404)
	post(other.ID, foreign.ID, 404)
	if rows := copies(); len(rows) != 0 {
		t.Fatalf("非法归属生成副本 %+v", rows)
	}
	body := post(project.ID, target.ID, 200)
	rows := copies()
	if len(rows) != 1 {
		t.Fatalf("预期一个副本，得到 %d", len(rows))
	}
	row := rows[0]
	if row.ProjectID != project.ID || row.SiteID != target.ID || row.SourceArticleID == nil || *row.SourceArticleID != article.ID || row.DraftPath != "/copied" || row.ContentTargetType != "none" || !strings.Contains(string(row.DraftDocument), "复制时的正文") || !strings.Contains(body, "data-article-imported-link") || !strings.Contains(body, row.ID) {
		t.Fatalf("副本或导航错误 %+v %s", row, body)
	}
	if _, err := contents.Update(ctx, &contentdto.UpdateReq{ProjectID: project.ID, ID: article.ID, Data: map[string]any{"title": "修改之后", "body": "<p>新正文</p>"}}); err != nil {
		t.Fatal(err)
	}
	if after := copies(); len(after) != 1 || after[0].ID != row.ID || string(after[0].DraftDocument) != string(row.DraftDocument) {
		t.Fatal("原文更新后独立副本发生变化")
	}
}
