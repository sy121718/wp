package contenthttp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/view/jet"
)

type existingVisualBody struct{ blockcontract.BlockService }

func TestArticleVisualBodyOpenUsesExistingBlock(t *testing.T) {
	svc := &articleUpdateContentStub{item: &contentdto.ContentResp{ID: "a1", EntityType: "article", Data: map[string]any{"bodyBlockId": "b1"}}}
	h := &Handle{svc: svc, blocks: &existingVisualBody{}}
	e := articleTargetsTestEngine(h)
	const path = "/admin/articles/visual-body"
	e.Group("").Scene(articleErrScene).Fragment().POST(path, h.ArticleVisualBodyOpen)
	e.GET("/admin/articles/edit", h.ArticleEditPage).Page(ArticleEditPageTemplate).Name("admin.content.edit")
	if err := e.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}
	old, strict := jet.RoutePort()
	jet.SetRoutePort(e.URL, false)
	t.Cleanup(func() { jet.SetRoutePort(old, strict) })
	if rec := postForm(e, path, url.Values{"projectId": {"p1"}}); rec.Code != http.StatusBadRequest || svc.getCalls != 0 || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("缺少文章 ID 时应在绑定阶段失败：%d", rec.Code)
	}
	rec := postForm(e, path, url.Values{"projectId": {"p1"}, "id": {"a1"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "data-article-visual-body-link") || !strings.Contains(rec.Body.String(), "/workbench?block=b1") || !strings.Contains(rec.Body.String(), "entityId=a1") || strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("返回的工作台片段错误：%d %.400s", rec.Code, rec.Body.String())
	}
	if req := svc.updateReq; req == nil || !req.PatchArticle || req.ProjectID != "p1" || req.ID != "a1" || req.Data["bodyMode"] != "visual" || req.Data["bodyBlockId"] != "b1" {
		t.Fatalf("未复用原正文区块：%+v", req)
	}
}

func TestArticleVisualBodyEntryRequiresBothGrants(t *testing.T) {
	item := &contentdto.ContentResp{ID: "a1", Slug: "article", Data: map[string]any{"title": "正文", "body": "<p>原正文</p>"}}
	data := articleEditFixture(t, &Handle{blocks: &existingVisualBody{}}, item, "p1")
	for _, tc := range []struct{ block, update bool }{{true, false}, {false, true}, {true, true}} {
		layout := articleLayoutData(data)
		layout["canAccess"] = func(path string, methods ...string) bool {
			return len(methods) == 1 && methods[0] == http.MethodPost && (path == "/api/block/create" && tc.block || path == "/api/content/update" && tc.update)
		}
		body := renderAdminTemplate(t, "admin/content/article_edit.html", layout)
		for _, entry := range []string{`form="article-visual-body-form"`, `id="article-visual-body-form"`, `action="/admin/articles/visual-body"`} {
			if strings.Contains(body, entry) != (tc.block && tc.update) {
				t.Errorf("区块创建 %v，文章更新 %v，入口 %s 渲染不符", tc.block, tc.update, entry)
			}
		}
	}
}
