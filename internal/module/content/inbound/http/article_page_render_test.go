package contenthttp

import (
	"context"
	"fmt"
	contentservice "go_wp/internal/module/content/service"
	pageview "go_wp/pkg/view"
	"go_wp/public/test/support/htmltest"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func articleLayoutData(anyView any) map[string]any {
	lang := "zh-CN"
	base := pageview.ViewMap(anyView)
	base["csrf_token"] = "test-token"
	base["lang"] = lang
	base["t"] = templates.TranslateFunc(lang)
	base["langs"] = templates.LanguageOptions(lang)
	base["lang_redirect"] = "/admin/articles"

	base["canAccess"] = func(path string, method ...string) bool {
		m := "GET"
		if len(method) > 0 && method[0] != "" {
			m = method[0]
		}
		switch m + " " + path {
		case "GET /api/content/list", "POST /api/content/create", "POST /api/content/update", "POST /api/content/delete",
			"POST /api/presentation/create", "POST /api/presentation/rebuild", "POST /api/presentation/update-url":
			return true
		}
		return false
	}
	return base
}

func renderAdminTemplate(t *testing.T, name string, data map[string]any) string {
	t.Helper()
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)

	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	// 生产装配在基础层挂请求取词作用域：模板的 t 依赖它（T9 后分页/徽标片段用执行期 t）。
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if method == http.MethodGet {
				switch path {
				case "/api/content/list", "/admin/article-categories/new", "/admin/articles/stale/drawer", "/admin/articles/seo/drawer":
					return true
				}
				return false
			}
			if method != http.MethodPost {
				return false
			}
			switch path {
			case "/api/content/create", "/api/content/update", "/api/content/delete",
				"/api/presentation/create", "/api/presentation/rebuild", "/api/presentation/update-url",
				"/admin/articles/rebuild", "/admin/articles/import-preview",
				"/admin/articles/delete",
				"/admin/article-categories/create", "/admin/article-categories/update", "/admin/article-categories/delete":
				return true
			}
			return false
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	engine.GET("/page", func(c *web.Ctx) { c.HTML(http.StatusOK, name, data) })
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s 渲染失败，状态 %d", name, rec.Code)
	}
	return rec.Body.String()
}

func TestArticlesListTemplateRenders(t *testing.T) {
	list := []*contentdto.ContentResp{
		{ID: "a1", Slug: "hello-world", Revision: 3, UpdatedAt: "2026-09-13 10:00",
			Data: map[string]any{"title": "第一篇", "excerpt": "摘要一"}},
		{ID: "a2", Slug: "second-post", Revision: 1, UpdatedAt: "2026-09-12 09:00",
			Data: map[string]any{"title": "第二篇"}},
	}
	data := articleListFixture(list, map[string]string{"a1": "/blog/hello-world"})
	body := renderAdminTemplate(t, "admin/content/articles.html", articleLayoutData(data))

	for _, want := range []string{
		"第一篇", "hello-world", "第二篇", "second-post",
		"已发布", "未发布", "/blog/hello-world", "/admin/articles/edit?id=a1",

		"/admin/articles/new", "删除",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("列表页渲染结果缺少 %q", want)
		}
	}
}

type articleSearchContentStub struct {
	contentcontract.ContentService
	listPageReq contentdto.ListPageReq
	total       int64
}

// CountPage 供发布态 Tab 角标使用；桩只知道总数，未发布按 0 计。
// GetContentSettings 未配置文章设置时按默认 20 条/页。
func (s *articleSearchContentStub) GetContentSettings(_ context.Context, _ string) (*contentdto.ContentSettingsResp, error) {
	return &contentdto.ContentSettingsResp{ArticlePageSize: 20}, nil
}

func (s *articleSearchContentStub) CountPage(_ context.Context, req *contentdto.ListPageReq) (int64, error) {
	if req != nil && req.Status == contentdto.ArticleStatusPublished {
		return 0, nil
	}
	return s.total, nil
}

func (s *articleSearchContentStub) ListPage(_ context.Context, req *contentdto.ListPageReq) (*contentdto.ListPageResp, error) {
	s.listPageReq = *req
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	page := pagination.ClampPage(req.Page, limit, s.total)
	if s.total == 0 {
		return &contentdto.ListPageResp{Pagination: pagination.NewPage(0, 1, limit), Items: []*contentdto.ContentResp{}, Total: 0, Page: 1, Limit: limit}, nil
	}
	return &contentdto.ListPageResp{Pagination: pagination.NewPage(s.total, page, limit),
		Items: []*contentdto.ContentResp{{ID: "a2", Slug: "needle-two", Data: map[string]any{"title": "第二篇匹配"}}},
		Total: s.total,
		Page:  page,
		Limit: limit,
	}, nil
}

func TestArticlesPageKeywordFiltersBeforePagination(t *testing.T) {
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	// 生产装配在基础层挂请求取词作用域：模板的 t 依赖它（T9 后分页/徽标片段用执行期 t）。
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if method != http.MethodPost {
				return false
			}
			switch path {
			case "/api/content/create", "/api/content/update", "/api/content/delete",
				"/admin/articles/delete",
				"/api/presentation/create", "/api/presentation/rebuild", "/api/presentation/update-url":
				return true
			}
			return false
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	contents := &articleSearchContentStub{total: 2}
	h := &Handle{svc: contents}
	engine.GET("/admin/articles", h.ArticlesPage)
	if err := engine.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles?keyword=+needle+&page=99&limit=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("搜索列表响应状态 %d: %s", rec.Code, rec.Body.String())
	}
	if contents.listPageReq.EntityType != "article" || contents.listPageReq.Keyword != "needle" ||
		contents.listPageReq.Page != 99 || contents.listPageReq.Limit != 1 {
		t.Errorf("分页请求参数错误: %+v", contents.listPageReq)
	}
	body := rec.Body.String()
	htmltest.PostForm(t, body, "/admin/articles/bulk-delete?keyword=needle&limit=1")
	htmltest.PostForm(t, body, "/admin/articles/delete?keyword=needle&limit=1")
	for _, want := range []string{`name="keyword" value="needle"`, `name="limit" value="1"`, `href="/admin/articles?keyword=needle&amp;page=1&amp;limit=1"`, `href="/admin/articles?limit=1"`, "第二篇匹配"} {
		if !strings.Contains(body, want) {
			t.Errorf("搜索列表缺少 %q", want)
		}
	}
	if strings.Contains(body, `data-filter-input`) {
		t.Error("旧的当前页 DOM 过滤入口仍然存在")
	}
}

func TestArticlesPageKeywordNoMatches(t *testing.T) {
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if method != http.MethodPost {
				return false
			}
			switch path {
			case "/api/content/create", "/api/content/update", "/api/content/delete",
				"/admin/articles/delete",
				"/api/presentation/create", "/api/presentation/rebuild", "/api/presentation/update-url":
				return true
			}
			return false
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	contents := &articleSearchContentStub{total: 0}
	engine.GET("/admin/articles", (&Handle{svc: contents}).ArticlesPage).Page("admin/content/articles.html")
	if err := engine.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles?keyword=missing&page=8", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("无匹配搜索响应状态 %d: %s", rec.Code, rec.Body.String())
	}
	if contents.listPageReq.Keyword != "missing" || contents.listPageReq.EntityType != "article" {
		t.Errorf("无匹配应按筛选条件请求分页: %+v", contents.listPageReq)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "没有匹配的文章") || !strings.Contains(body, `href="/admin/articles?limit=20"`) {
		t.Error("无匹配空态应提供清除筛选入口")
	}
	if strings.Contains(body, "还没有文章") || strings.Contains(body, `class="pagination"`) {
		t.Error("无匹配不应显示首次创建空态或分页条")
	}
}

func TestArticleEditTemplateRendersAutoSEOResultEntry(t *testing.T) {
	item := &contentdto.ContentResp{ID: "a1", Slug: "hello-world", Revision: 4, UpdatedAt: "2026-09-13 10:00",
		Data: map[string]any{
			"title": "第一篇", "body": "<p>正文</p>", "excerpt": "摘要一",
			"seoTitle": "SEO 标题", "seoDescription": "SEO 描述",
			"featuredImage": "/storage/image/cover.webp",
		}}
	data := articleEditFixture(t, &Handle{}, item, "")
	data.ImportAvailable = true
	layout := articleLayoutData(data)
	layout["canAccess"] = func(path string, methods ...string) bool { return path == "/api/content/update" }
	denied := renderAdminTemplate(t, "admin/content/article_edit.html", layout)
	if strings.Contains(denied, `id="article-score-form"`) || strings.Contains(denied, "/admin/articles/seo/drawer") {
		t.Fatal("没有 GET /api/content/list 权限时不应渲染评分入口或表单")
	}
	layout["canAccess"] = func(path string, methods ...string) bool {
		return (path == "/api/content/list" || path == "/admin/articles/seo/drawer") && (len(methods) == 0 || methods[0] == http.MethodGet) ||
			path == "/api/content/update" && len(methods) == 1 && methods[0] == http.MethodPost
	}
	body := renderAdminTemplate(t, "admin/content/article_edit.html", layout)
	assertArticleFieldOrder(t, body)

	for _, want := range []string{
		"第一篇", "hello-world", "摘要一",
		"/storage/image/cover.webp",

		"trix-editor", `rich-body-article`, `data-rich-editor="body"`, `name="body"`,
		"/static/js/rich-editor/index.js", "/static/css/rich-editor.css",
		"/admin/articles/update",

		"SEO 评测", "保存",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("编辑页渲染结果缺少 %q", want)
		}
	}

	// SEO 三字段是可手填项：留空由服务端按标题/摘要/正文自动兜底（brief 1.2）。
	for _, want := range []string{`name="seoTitle"`, `name="seoDescription"`, `name="focusKeyword"`} {
		if !strings.Contains(body, want) {
			t.Errorf("编辑页缺少可手填的 SEO 字段 %q", want)
		}
	}

	head := articleSection(t, body, `class="page-actions"`, "</header>")
	if n := strings.Count(head, `form="article-form"`); n != 1 {
		t.Errorf(".page-actions 里 form=\"article-form\" 的按钮应为 1 个，实际 %d", n)
	}
	if n := strings.Count(body, `form="article-form"`); n < 1 {
		t.Errorf("全页缺少 form=\"article-form\" 的保存按钮，实际 %d", n)
	}

	if strings.Contains(body, "article-save-card") {
		t.Error("保存卡应已移除（保存按钮进页头），实际仍渲染出 article-save-card")
	}

	score := articleSection(t, body, `id="article-score-form"`, "</form>")
	for _, want := range []string{`method="post" action="/admin/articles/score"`, `data-write-include="article-form"`, `data-write-target="#article-seo-score"`, `data-write-swap="innerHTML"`} {
		if !strings.Contains(score, want) {
			t.Errorf("独立评分表单缺少 %q", want)
		}
	}
	if strings.Contains(articleSection(t, body, `id="article-form"`, "</form>"), `id="article-score-form"`) {
		t.Fatal("评分表单不能嵌套在保存表单内")
	}
	for _, gone := range []string{`formaction="/admin/articles/score"`, `<div id="article-seo-score">`, "article-preview-frame"} {
		if strings.Contains(body, gone) {
			t.Errorf("编辑页不该内嵌评测片段或预览 %q（按需抽屉）", gone)
		}
	}
}

func TestArticleEditPublishStates(t *testing.T) {
	item := &contentdto.ContentResp{ID: "a1", Slug: "hello-world", Revision: 1, Data: map[string]any{"title": "第一篇"}}

	cases := []struct {
		name string

		view    contentdto.ArticlePublishBlockResp
		want    []string
		notWant []string
	}{
		{
			name: "已发布",
			view: contentdto.ArticlePublishBlockResp{PublishConfigured: true, InstanceExists: true, Published: true,
				URLPath: "/blog/hello-world", Stale: true,
				Publications: []contentdto.ArticlePublicPath{{Lang: "zh-CN", Path: "/blog/hello-world"}}},
			want: []string{"/blog/hello-world", "内容有更新，产物待重建", "/admin/articles/rebuild",
				`action="/admin/articles/rebuild"`},

			notWant: []string{"/admin/articles/publish", `form="article-publish-form"`},
		},
		{
			name: "可发布（有模板）",
			view: contentdto.ArticlePublishBlockResp{PublishConfigured: true, ProjectID: "p1", Published: false, HasTemplates: true,
				DefaultURLPath: "/blog/hello-world",
				Projects:       []contentdto.OptionResp{{ID: "p1", Name: "官网"}},
				Templates:      []contentdto.TemplateOptionResp{{ID: "t1", Name: "文章详情", Version: 2}}},
			want: []string{"/admin/articles/publish", "官网", "文章详情", "/blog/hello-world",
				`id="article-publish-form"`},
			notWant: []string{"/admin/articles/rebuild"},
		},
		{
			name: "无模板",
			view: contentdto.ArticlePublishBlockResp{PublishConfigured: true, ProjectID: "p1", Published: false, HasTemplates: false,
				Projects: []contentdto.OptionResp{{ID: "p1", Name: "官网"}}},
			want: []string{"还没有可用的文章详情模板"},

			notWant: []string{"/admin/articles/publish", `form="article-publish-form"`},
		},
		{
			name: "能力未装配",

			view:    articlePublishUnavailable(facing.Msg{Key: contentenums.PublishErrDepsMissing, Fallback: "发布能力未装配（装配缺陷），本页只显示文章内容。"}),
			want:    []string{"发布能力未装配"},
			notWant: []string{"/admin/articles/publish", "/admin/articles/rebuild", `form="article-publish-form"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := &contentdto.ArticleDetailPageResp{Form: contentservice.ArticleForm(item, "", nil)}

			data.ArticlePublishBlockResp = tc.view
			data.SelectedSiteID = "site-b"
			body := renderAdminTemplate(t, "admin/content/article_detail.html", articleLayoutData(data))
			if tc.view.InstanceExists {
				for _, action := range []string{"/admin/articles/rebuild", "/admin/articles/url"} {
					form := articleSection(t, body, `method="post" action="`+action+`"`, "</form>")
					if !strings.Contains(form, `name="siteId" value="site-b"`) {
						t.Errorf("%s 缺少当前站点", action)
					}
				}
			}
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("缺少 %q", want)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(body, notWant) {
					t.Errorf("不应出现 %q", notWant)
				}
			}
		})
	}
}

func TestArticleScoreFragmentRenders(t *testing.T) {
	score := contentservice.ArticleScore(map[string]any{
		"title": "一篇有标题的文章", "body": "<h2>小标题</h2><p>正文内容</p>",
		"excerpt": "摘要", "focusKeyword": "文章",
	}, "/blog/x", "zh-CN")

	body := renderAdminTemplate(t, "admin/partials/seo_score",
		map[string]any{"Score": score, "t": func(_, fallback string) string { return fallback }})
	if !strings.Contains(body, "SEO 评分（0-100）") {
		t.Errorf("评分片段未渲染出总分块：%s", body[:min(len(body), 200)])
	}
}

func articleSection(t *testing.T, body, start, end string) string {
	t.Helper()
	i := strings.Index(body, start)
	if i < 0 {
		t.Fatalf("渲染结果里找不到锚点 %q", start)
	}
	rest := body[i:]
	j := strings.Index(rest, end)
	if j < 0 {
		t.Fatalf("锚点 %q 之后找不到结束标记 %q（整页可能被模板中断截断）", start, end)
	}
	return rest[:j]
}

func firstArticleBody(data *contentdto.ArticleEditPageResp) string {
	sv, ok := data.Score.(scoreView)
	if !ok {
		return "Score 数据缺失"
	}
	return fmt.Sprintf("Score.OK=%v Total=%d", sv.OK, sv.Total)
}

func TestArticleScorePanelRendersFragment(t *testing.T) {
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if method != http.MethodPost {
				return false
			}
			switch path {
			case "/api/content/create", "/api/content/update", "/api/content/delete",
				"/admin/articles/delete",
				"/api/presentation/create", "/api/presentation/rebuild", "/api/presentation/update-url":
				return true
			}
			return false
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})

	h := &Handle{}
	engine.POST("/admin/articles/score", h.ArticleScorePanel).Fragment()
	if err := engine.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}

	form := url.Values{
		"title":        {"一篇有标题的文章"},
		"body":         {"<h2>小标题</h2><p>正文内容写长一些，够评分器判断内容长度与结构。</p>"},
		"excerpt":      {"摘要"},
		"focusKeyword": {"文章"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/score", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("评分片段渲染失败，状态 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.TrimSpace(body) == "" {
		t.Fatal("评分片段响应体为空 —— handler 里的模板名很可能与模板文件对不上")
	}
	if !strings.Contains(body, "SEO 评分（0-100）") {
		t.Errorf("评分片段缺少总分块：%s", body[:min(len(body), 200)])
	}
}

func TestArticleSeoDrawerFragmentRenders(t *testing.T) {
	score := scoreView{OK: true, Total: 56, Grade: "D",
		SerpTitle: "标题", SerpURL: "/blog/hello-world", SerpDesc: "描述"}
	body := renderAdminTemplate(t, "admin/content/drawers/article_seo_drawer.html", map[string]any{
		"Score": score, "IsNew": false,
		"t":         func(_, fallback string) string { return fallback },
		"canAccess": func(...string) bool { return true },
	})
	for _, want := range []string{

		"data-drawer-fragment", "data-drawer-readonly",

		`type="submit" form="article-score-form"`,
		`<div id="article-seo-score">`,
		"重新评分",

		"data-drawer-close",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("抽屉片段缺少 %q", want)
		}
	}

	for _, bad := range []string{"<script", "<iframe", "<template", "formaction=", "<form "} {
		if strings.Contains(body, bad) {
			t.Errorf("抽屉片段出现 %q：drawer.js 会判非法", bad)
		}
	}
}

// TestArticleEditRendersCopyListBlock 验证编辑页的「由本文创建的独立页面」区块：
// 副本行给出工作台入口、草稿路径与已激活公开地址（多语言逐条）；未发布的副本明确标「未发布」。
func TestArticleEditRendersCopyListBlock(t *testing.T) {
	item := &contentdto.ContentResp{ID: "a1", Slug: "hello-world", Revision: 1,
		Data: map[string]any{"title": "第一篇", "body": "<p>正文</p>"}}
	data := articleEditFixture(t, &Handle{}, item, "")
	data.ArticleCopyListBlockResp = contentdto.ArticleCopyListBlockResp{
		Visible: true,
		Rows: []contentdto.ArticleCopyRowResp{
			{
				PageID: "p-copy-1", ProjectID: "p1", ProjectName: "官网", DraftPath: "/copy-one",
				Published: true,
				Publications: []contentdto.ArticleCopyPublicPath{
					{Lang: "zh-CN", Path: "/copy-one"},
					{Lang: "en-US", Path: "/en/copy-one"},
				},
			},
			{
				PageID: "p-copy-2", ProjectID: "p1", ProjectName: "官网", DraftPath: "/copy-two",
				Published: false,
			},
		},
	}
	body := renderAdminTemplate(t, "admin/content/article_edit.html", articleLayoutData(data))

	for _, want := range []string{
		`id="tpl-article-visual"`,
		"data-article-copy=\"p-copy-1\"", "data-article-copy=\"p-copy-2\"",
		"/workbench?id=p-copy-1", "/copy-one", "/en/copy-one", "zh-CN", "en-US",
		"未发布",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("副本区块缺少 %q", want)
		}
	}

	// 未保存的文章不渲染该区块。
	newData := articleEditFixture(t, &Handle{}, nil, "")
	bodyNew := renderAdminTemplate(t, "admin/content/article_edit.html", articleLayoutData(newData))
	if strings.Contains(bodyNew, `data-article-copies`) || strings.Contains(bodyNew, `tpl-article-visual`) {
		t.Error("新建文章时不该渲染「转为可视化」入口")
	}

	// 详情页只保留查看与预览，不再承载转换表单。
	detail := &contentdto.ArticleDetailPageResp{ArticlePublishBlockResp: articlePublishUnavailable(facing.Msg{Key: contentenums.PublishErrDepsMissing}), Form: contentservice.ArticleForm(item, "", nil)}
	bodyDetail := renderAdminTemplate(t, "admin/content/article_detail.html", articleLayoutData(detail))
	for _, gone := range []string{"article-visual", `tpl-article-visual`, `data-article-copies`} {
		if strings.Contains(bodyDetail, gone) {
			t.Errorf("详情页不应出现转换区块 %q", gone)
		}
	}
}

// TestArticlesPageStatusFilterInForm：验证筛选栏升级后的行内分段状态、分类多选、独立搜索框、自动筛选标记与多分类 query 透传。
func TestArticlesPageStatusFilterInForm(t *testing.T) {
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if method != http.MethodPost {
				return false
			}
			switch path {
			case "/api/content/create", "/api/content/update", "/api/content/delete",
				"/admin/articles/delete",
				"/api/presentation/create", "/api/presentation/rebuild", "/api/presentation/update-url":
				return true
			}
			return false
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	contents := &articleStatusFilterStub{
		published: 45,
		categories: []*contentdto.ContentResp{
			{ID: "cat-1", Data: map[string]any{"title": "产品指南"}},
			{ID: "cat-2", Data: map[string]any{"title": "故障排查"}},
		},
	}
	engine.GET("/admin/articles", (&Handle{svc: contents}).ArticlesPage).Page("admin/content/articles.html")
	if err := engine.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles?projectId=11111111-1111-4111-8111-111111111111&status=published&categoryId=cat-1&categoryId=cat-2&dateFrom=2026-12-01&dateTo=2026-12-14", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("列表响应状态 %d: %s", rec.Code, rec.Body.String())
	}
	if contents.countCalls != 0 {
		t.Fatalf("移除独立状态标签后不应额外调用 CountPage，实际调用 %d 次", contents.countCalls)
	}
	if contents.lastListReq == nil || len(contents.lastListReq.CategoryIDs) != 2 ||
		contents.lastListReq.CategoryIDs[0] != "cat-1" || contents.lastListReq.CategoryIDs[1] != "cat-2" {
		t.Fatalf("多选分类参数未正确透传到 ListPage：%#v", contents.lastListReq)
	}
	body := rec.Body.String()
	for _, gone := range []string{`aria-label="发布状态筛选"`, `aria-current="page"`} {
		if strings.Contains(body, gone) {
			t.Errorf("列表页不应出现 %q", gone)
		}
	}
	if !strings.Contains(body, `<noscript><button type="submit"`) {
		t.Errorf("列表页应保留 <noscript> 降级查询按钮")
	}
	bodyNoNoscript := body
	for {
		start := strings.Index(bodyNoNoscript, "<noscript>")
		if start < 0 {
			break
		}
		end := strings.Index(bodyNoNoscript[start:], "</noscript>")
		if end < 0 {
			break
		}
		bodyNoNoscript = bodyNoNoscript[:start] + bodyNoNoscript[start+end+len("</noscript>"):]
	}
	if strings.Contains(bodyNoNoscript, ">查询</button>") {
		t.Errorf("列表页在 <noscript> 外不应出现独立查询按钮")
	}
	for _, want := range []string{
		`data-auto-filter`,
		`data-wb-search`,
		`id="article-filter-category"`,
		`name="categoryId" value="cat-1" checked`,
		`name="categoryId" value="cat-2" checked`,
		`class="wb-seg"`,
		`name="status" value="published" checked`,
		`data-wb-daterange`,
		`data-preset="today"`,
		`data-preset="week"`,
		`name="dateFrom"`,
		`value="2026-12-01"`,
		`name="dateTo"`,
		`value="2026-12-14"`,
		`categoryId=cat-1&amp;categoryId=cat-2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("组合筛选表单缺少 %q", want)
		}
	}
}

type articleStatusFilterStub struct {
	contentcontract.ContentService
	published   int64
	countCalls  int
	categories  []*contentdto.ContentResp
	lastListReq *contentdto.ListPageReq
}

func (s *articleStatusFilterStub) GetContentSettings(_ context.Context, _ string) (*contentdto.ContentSettingsResp, error) {
	return &contentdto.ContentSettingsResp{ArticlePageSize: 20}, nil
}

func (s *articleStatusFilterStub) ListAllArticleCategories(_ context.Context, _ string) ([]*contentdto.ContentResp, error) {
	return s.categories, nil
}

func (s *articleStatusFilterStub) CountPage(_ context.Context, _ *contentdto.ListPageReq) (int64, error) {
	s.countCalls++
	return s.published, nil
}

func (s *articleStatusFilterStub) ListPage(_ context.Context, req *contentdto.ListPageReq) (*contentdto.ListPageResp, error) {
	s.lastListReq = req
	return &contentdto.ListPageResp{Pagination: pagination.NewPage(s.published, 1, 20), Items: []*contentdto.ContentResp{}, Total: s.published, Page: 1, Limit: 20}, nil
}

func articleEditFixture(t *testing.T, h *Handle, item *contentdto.ContentResp, projectID string) *contentdto.ArticleEditPageResp {
	t.Helper()
	data, err := h.articleEditData(context.Background(), item, projectID, nil, "", "zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func articleListFixture(rows []*contentdto.ContentResp, paths map[string]string) *contentdto.ArticleListPageResp {
	facts := contentservice.ArticleListResult(&contentdto.ListPageResp{Items: rows, Pagination: pagination.NewPage(int64(len(rows)), 1, 20)}, &contentdto.ListPageReq{}, paths, nil)
	return &contentdto.ArticleListPageResp{ArticleListResult: *facts}
}
