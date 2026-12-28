package contenthttp

import (
	contentdto "go_wp/internal/module/content/dto"
	"go_wp/internal/templates"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support/htmltest"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func articleNewPageData() map[string]any {
	return map[string]any{
		"menu":       "articles",
		"Categories": []string{"教程", "公告"},
		"Form": map[string]any{
			"ProjectID": "p1", "ID": "", "Slug": "", "Title": "", "Category": "", "Body": "",
			"Excerpt": "", "FeaturedImage": "", "FeaturedImageAlt": "",
			"Revision": int64(0), "UpdatedAt": "",
		},
	}
}

func TestArticleNewTemplateRenders(t *testing.T) {
	body := renderAdminTemplate(t, "admin/content/article_new.html", articleLayoutData(articleNewPageData()))

	assertArticleFieldOrder(t, body)

	for _, want := range []string{
		"新建文章",

		`method="post" action="/admin/articles/create"`, `name="title"`, `name="slug"`,
		`name="excerpt"`, `name="featuredImage"`, `name="featuredImageAlt"`,

		`data-rich-editor="body"`, "trix-editor", `name="body"`,
		"/static/js/ui/admin-ui.bundle.min.js",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("新建页渲染结果缺少 %q", want)
		}
	}
}

func TestArticlesListHasNoCreateDrawer(t *testing.T) {
	list := []*contentdto.ContentResp{}
	data := articleListFixture(list, map[string]string{})
	body := renderAdminTemplate(t, "admin/content/articles.html", articleLayoutData(data))

	if !strings.Contains(body, "/admin/articles/new") {
		t.Errorf("列表页缺少新建整页入口 /admin/articles/new")
	}
	for _, leftover := range []string{"tpl-article-create", "data-drawer-open"} {
		if strings.Contains(body, leftover) {
			t.Errorf("列表页仍残留抽屉痕迹 %q", leftover)
		}
	}
}

func TestArticleEditLinksToDetailInsteadOfEmbeddingPreview(t *testing.T) {
	item := &contentdto.ContentResp{ID: "a1", Slug: "hello-world", Revision: 1,
		Data: map[string]any{"title": "第一篇", "body": "<p>正文</p>"}}
	data := articleEditFixture(t, &Handle{}, item, "")
	body := renderAdminTemplate(t, "admin/content/article_edit.html", articleLayoutData(data))
	htmltest.PostForm(t, body, "/admin/articles/update")

	for _, want := range []string{
		"/admin/articles/detail", `name="body"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("编辑页渲染结果缺少 %q", want)
		}
	}
	for _, gone := range []string{"article-preview-frame", "/admin/articles/preview-frame"} {
		if strings.Contains(body, gone) {
			t.Errorf("编辑页不应再内嵌预览 %q（已移到详情页）", gone)
		}
	}
}

func TestArticleNewPageHandler(t *testing.T) {
	h := &Handle{}
	newEngine := func() *web.Router {
		e := web.New(nil)
		pageview.InstallOnRouter(e)

		e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
		e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
		return e
	}

	engine := newEngine()
	engine.GET("/admin/articles/new", h.ArticleNewPage)
	if err := engine.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles/new", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("新建页 handler 状态 %d，期望 200", rec.Code)
	}

	for _, want := range []string{`method="post" action="/admin/articles/create"`, `name="body"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("新建页缺少 %q", want)
		}
	}

	guarded := newEngine()
	guarded.GET("/admin/articles/new", mw.CasbinMiddlewareForPathAs("/api/content/create", http.MethodPost), h.ArticleNewPage).Page("admin/content/article_new.html")
	if err := guarded.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec2 := httptest.NewRecorder()
	guarded.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/admin/articles/new", nil))
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("未登录请求应被 Casbin 中间件 401 挡下，实际 %d", rec2.Code)
	}
}

func TestArticleNewPageCasbinForPathAsValidatesAction(t *testing.T) {
	assertPanics := func(t *testing.T, name, act string) {
		t.Helper()
		defer func() {
			if r := recover(); r == nil {
				t.Errorf("%s：非法动词 %q 应 panic，实际没有", name, act)
			}
		}()
		mw.CasbinMiddlewareForPathAs("/api/content/create", act)
	}

	assertPanics(t, "小写 post", "post")
	assertPanics(t, "空字符串以外的未知动词", "FETCH")

	for _, act := range []string{"", http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("合法动词 %q 不应 panic，实际 %v", act, r)
				}
			}()
			mw.CasbinMiddlewareForPathAs("/api/content/create", act)
		}()
	}
}

func assertArticleFieldOrder(t *testing.T, body string) {
	t.Helper()
	order := []string{`id="article-title"`, `id="article-slug"`, `id="article-category"`, "封面图", `id="article-excerpt"`, `data-rich-editor="body"`}
	last := -1
	for _, marker := range order {
		at := strings.Index(body, marker)
		if at < 0 {
			t.Fatalf("文章表单缺少顺序标记 %q", marker)
		}
		if at <= last {
			t.Fatalf("文章表单顺序错误：%q 不在上一字段之后", marker)
		}
		last = at
	}
}

func TestArticleDefaultSlugFromTitle(t *testing.T) {
	cases := []struct {
		title string
		want  string
	}{
		{"测试文章-1", "测试文章-1"},
		{"  Hello World / Guide  ", "hello-world-guide"},
		{"///", "article"},
	}
	for _, tc := range cases {
		req := contentdto.ArticleFormReq{Title: tc.title, Slug: ""}
		req.Normalize()
		if req.Slug != tc.want {
			t.Errorf("DefaultSlugFromTitle(%q) = %q, want %q", tc.title, req.Slug, tc.want)
		}
	}
}
