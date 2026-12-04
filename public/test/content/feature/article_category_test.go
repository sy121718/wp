package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/builder/core"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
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
			ProjectID: projectID,EntityType: "article", Slug: slug,
			Data: map[string]any{"title": title, "category": category, "body": "<p>正文</p>"},
		})
		if err != nil {
			t.Fatalf("创建文章失败: %v", err)
		}
		return res
	}
	review := create("category-review", "评测文章", "评测")
	create("category-guide", "教程文章", "教程")

	items, err := svc.ResolveCollection(ctx, "content:article", map[string]string{"category": "评测"})
	if err != nil {
		t.Fatalf("按分类解析集合失败: %v", err)
	}
	if len(items) != 1 || items[0]["slug"] != "category-review" {
		t.Fatalf("按分类过滤应只命中评测文章: %+v", items)
	}

	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.HTMLRender = templates.NewJetHTMLRender("../../../../internal/templates", true)
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *gin.Context) { text.AttachScope(c); c.Next() })
	h := contenthttp.NewArticlePageHandle(svc, nil, nil, nil, nil)
	e.POST("/admin/articles/update", pageview.HTMLFragment, h.ArticleUpdate)
	e.GET("/admin/articles/edit", h.ArticleEditPage)

	edit := httptest.NewRecorder()
	e.ServeHTTP(edit, httptest.NewRequest(http.MethodGet, "/admin/articles/edit?id="+review.ID+"&projectId="+projectID, nil))
	if edit.Code != http.StatusOK {
		t.Fatalf("编辑页渲染失败: %d %s", edit.Code, edit.Body.String())
	}
	body := edit.Body.String()
	if !strings.Contains(body, "name=\"category\"") || !strings.Contains(body, "value=\"评测\"") {
		t.Fatal("编辑页应回填已保存的文章分类")
	}

	posted := url.Values{
		"id": {review.ID}, "projectId": {projectID}, "title": {"评测文章"}, "body": {"<p>正文</p>"},
		"category": {"教程"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/update", strings.NewReader(posted.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", rec.Code, rec.Body.String())
	}
	saved, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID,ID: review.ID})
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
}
