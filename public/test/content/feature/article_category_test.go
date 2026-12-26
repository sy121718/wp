package feature

import (
	"context"
	"fmt"
	contentenums "go_wp/internal/module/content/enums"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestArticleCategorySurvivesSaveAndFiltersCollection(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	ctx := core.WithBuildProjectID(context.Background(), projectID)

	create := func(slug, title, category string) *contentdto.ContentResp {
		t.Helper()
		res, err := svc.Create(ctx, &contentdto.CreateReq{
			ProjectID: projectID, EntityType: "article", Slug: slug,
			Data: map[string]any{"title": title, "category": category, "body": "<p>正文</p>"},
		})
		if err != nil {
			t.Fatalf("创建文章失败: %v", err)
		}
		return res
	}
	review := create("category-review", "评测文章", "评测")
	create("category-guide", "教程文章", "教程")

	// 分类实体：文章表单以 categoryIds 提交，服务端据此回填 category / categories / categorySlugs。
	mkCat := func(slug, title string) string {
		t.Helper()
		res, err := svc.Create(ctx, &contentdto.CreateReq{
			ProjectID: projectID, EntityType: "article_category", Slug: slug,
			Data: map[string]any{"title": title, "parentId": "", "sortOrder": 0},
		})
		if err != nil {
			t.Fatalf("创建分类失败: %v", err)
		}
		return res.ID
	}
	catReview := mkCat("cat-review", "评测")
	catGuide := mkCat("cat-guide", "教程")
	for i := 0; i < 21; i++ {
		mkCat(fmt.Sprintf("later-%d", i), fmt.Sprintf("新分类%d", i))
	}

	items, err := svc.ResolveCollection(ctx, "content:article", map[string]string{"category": "评测"})
	if err != nil {
		t.Fatalf("按分类解析集合失败: %v", err)
	}
	if len(items) != 1 || items[0]["slug"] != "category-review" {
		t.Fatalf("按分类过滤应只命中评测文章: %+v", items)
	}

	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(e)
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	h := contenthttp.NewHandle(svc, nil)
	e.Group("").SuccessFragment().POST("/admin/articles/update", h.ArticleUpdate).OnSuccess(contentenums.OkSaved, "已保存。")
	e.GET("/admin/articles/edit", h.ArticleEditPage)
	e.Group("").Fragment().POST("/admin/articles/create", h.ArticleCreate)
	if err := e.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}

	// 新建：多分类选择器提交 categoryIds，服务端回填标题与 slug。
	postedNew := url.Values{
		"projectId": {projectID}, "slug": {"category-http"}, "title": {"评测文章"},
		"body": {"<p>正文</p>"}, "categoryIds": {catReview},
	}
	recNew := httptest.NewRecorder()
	reqNew := httptest.NewRequest(http.MethodPost, "/admin/articles/create", strings.NewReader(postedNew.Encode()))
	reqNew.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	e.ServeHTTP(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("新建文章失败: %d %s", recNew.Code, recNew.Body.String())
	}
	list, lerr := svc.List(ctx, &contentdto.ListReq{ProjectID: projectID, EntityType: "article", Keyword: "评测文章"})
	if lerr != nil || len(list) == 0 {
		t.Fatalf("读取新建文章失败: %v", lerr)
	}
	created := list[0]
	if created.Data["category"] != "评测" {
		t.Fatalf("分类标题应随 categoryIds 回填: %v", created.Data["category"])
	}

	edit := httptest.NewRecorder()
	e.ServeHTTP(edit, httptest.NewRequest(http.MethodGet, "/admin/articles/edit?id="+created.ID+"&projectId="+projectID, nil))
	if edit.Code != http.StatusOK {
		t.Fatalf("编辑页渲染失败: %d %s", edit.Code, edit.Body.String())
	}
	body := edit.Body.String()
	if !strings.Contains(body, `name="categoryIds" value="`+catReview+`" checked`) {
		t.Fatalf("编辑页应把已选分类勾上：%s", body)
	}

	// 改分类：把选中的分类换成另一个，标题、slug 与集合过滤一起跟着走。
	posted := url.Values{
		"id": {created.ID}, "projectId": {projectID}, "title": {"评测文章"}, "body": {"<p>正文</p>"},
		"categoryIds": {catGuide},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/update", strings.NewReader(posted.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", rec.Code, rec.Body.String())
	}
	saved, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: created.ID})
	if err != nil || saved.Data["category"] != "教程" {
		t.Fatalf("分类应随表单保存: item=%+v err=%v", saved, err)
	}

	moved, err := svc.ResolveCollection(ctx, "content:article", map[string]string{"category": "教程"})
	if err != nil {
		t.Fatalf("改分类后解析集合失败: %v", err)
	}
	if len(moved) != 2 {
		t.Fatalf("改分类后教程分类应命中 2 篇: %+v", moved)
	}
	_ = review
}
