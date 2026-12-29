package contenthttp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/view/jet"
)

type existingVisualBody struct{ blockcontract.BlockService }

func TestArticleVisualBodyOpenUsesExistingBlock(t *testing.T) {
	svc := &articleUpdateContentStub{item: &contentdto.ContentResp{ID: "a1", EntityType: "article", Data: map[string]any{"bodyBlockId": "b1"}}}
	h := &Handle{editor: svc}
	e := articleTargetsTestEngine(h)
	const path = "/admin/articles/visual-body"
	e.Group("").Scene(articleErrScene).Fragment().POST(path, h.ArticleVisualBodyOpen)
	e.GET("/admin/articles/edit", h.ArticleEditPage).Name("admin.content.edit")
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
	if req := svc.updateReq; req == nil || !req.PatchArticle || req.ProjectID != "p1" || req.ID != "a1" || req.ArticleBodyMode != "visual" || req.Data != nil || svc.getCalls != 0 {
		t.Fatalf("未复用原正文区块：%+v", req)
	}
}

func TestArticleVisualBodyEntryRequiresBothGrants(t *testing.T) {
	item := &contentdto.ContentResp{ID: "a1", Slug: "article", Data: map[string]any{"title": "正文", "body": "<p>原正文</p>"}}
	svc := contentservice.NewService(nil, nil, nil)
	svc.Link(contentservice.ContentLinkDeps{Blocks: &existingVisualBody{}})
	data := articleEditFixture(t, &Handle{service: svc}, item, "p1")
	for _, tc := range []struct{ block, update bool }{{true, false}, {false, true}, {true, true}} {
		layout := articleLayoutData(data)
		layout["canAccess"] = func(path string, methods ...string) bool {
			return path == "/workbench" || path == "/api/block/update" || len(methods) == 1 && methods[0] == http.MethodPost && (path == "/api/block/create" && tc.block || path == "/api/content/update" && tc.update)
		}
		body := renderAdminTemplate(t, "admin/content/article_edit.html", layout)
		for _, entry := range []string{`form="article-visual-body-form"`, `id="article-visual-body-form"`, `action="/admin/articles/visual-body"`} {
			if strings.Contains(body, entry) != (tc.block && tc.update) {
				t.Errorf("区块创建 %v，文章更新 %v，入口 %s 渲染不符", tc.block, tc.update, entry)
			}
		}
	}
}

func TestArticleUpdateIgnoresForgedVisualBody(t *testing.T) {
	svc := &articleUpdateContentStub{}
	out := articleUpdatePost(articleUpdateTestEngine(svc), url.Values{"projectId": {"p1"}, "title": {"标题"}, "id": {"a1"}, "body": {"<p>正文</p>"}, "bodyMode": {"visual"}, "bodyBlockId": {"forged"}, "openVisual": {"1"}})
	req := svc.updateReq
	if out.Code != http.StatusOK || req == nil || !req.PatchArticle || req.ArticleBodyMode != "" || req.Data["bodyBlockId"] != nil || req.Data["bodyMode"] != nil {
		t.Fatalf("普通文章保存不应修改画布关联 %d %+v", out.Code, req)
	}
}

func TestArticleBodyModeRejectsBypassingVisualPermission(t *testing.T) {
	svc := &articleUpdateContentStub{}
	h := &Handle{editor: svc}
	e := articleTargetsTestEngine(h)
	const path = "/admin/articles/body-mode"
	e.Group("").SuccessFragment().POST(path, h.ArticleBodyModeSwitch)
	rec := postForm(e, path, url.Values{"projectId": {"p1"}, "id": {"a1"}, "bodyMode": {"visual"}})
	if rec.Code != http.StatusBadRequest || svc.updateReq != nil {
		t.Fatalf("普通正文切换不应绕过画布权限 %d %+v", rec.Code, svc.updateReq)
	}
}
