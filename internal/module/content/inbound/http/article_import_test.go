package contenthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type stubProjectService struct {
	projectcontract.ProjectService
	list []projectcontract.ProjectResp
}

func (s stubProjectService) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return s.list, nil
}

type stubPageService struct {
	pagecontract.PageService
}

type failingContentService struct {
	contentcontract.ContentService
}

func (failingContentService) Get(context.Context, *contentdto.GetReq) (*contentdto.ContentResp, error) {
	return nil, errors.New("boom")
}

func TestArticleImportDocumentCompiles(t *testing.T) {
	data := map[string]any{
		"title":        "文章标题（正文里的）",
		"body":         `<h2>小节</h2><p>正文 <strong>加粗</strong></p><ul><li>列表项</li></ul><blockquote>引用</blockquote><hr><img src="https://assets.example.test/storage/image/a.webp" alt="图">`,
		"excerpt":      "摘要",
		"focusKeyword": "主关键词",

		"seoTitle":       "SEO 标题优先于文章标题",
		"seoDescription": "SEO 描述",
	}
	draft, err := contentservice.ArticlePageDraft(context.Background(), importSites{}, &contentdto.ContentResp{ID: importArticleID, Data: data}, &contentdto.ArticleImportReq{ProjectID: importProjectID, SiteID: importSiteID})
	if err != nil {
		t.Fatal(err)
	}
	doc := draft.DraftDocument

	page, err := builder.ParsePage(doc)
	if err != nil {
		t.Fatalf("生成的文档不是合法 Page 文档：%v\n%s", err, doc)
	}
	if page.Settings.SEO.Title != "文章标题（正文里的）" {
		t.Errorf("SEO 标题应取文章标题，实际 %q", page.Settings.SEO.Title)
	}
	if page.Settings.SEO.Description != "摘要" {
		t.Errorf("SEO 描述应取摘要，实际 %q", page.Settings.SEO.Description)
	}
	if page.Settings.SEO.FocusKeyword != "主关键词" {
		t.Errorf("主关键词未带过去：%q", page.Settings.SEO.FocusKeyword)
	}
	if page.Settings.SEO.SchemaType != "article" {
		t.Errorf("结构化数据类型应为 article，实际 %q", page.Settings.SEO.SchemaType)
	}
	if page.Settings.Layout.Mode == "" {
		t.Error("版心模式为空 —— 编译期会直接拒掉这份文档")
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("模板集加载失败：%v", err)
	}
	compiled, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithProjectID("proj-test"))
	if err != nil {
		t.Fatalf("导入出来的页面编译失败：%v", err)
	}
	for _, want := range []string{"小节", "正文", "列表项", "引用", `src="https://assets.example.test/storage/image/a.webp"`} {
		if !strings.Contains(compiled.HTML, want) {
			t.Errorf("编译产物缺少内容 %q", want)
		}
	}
}

func TestArticleImportDocumentFallsBackToArticleFields(t *testing.T) {

	data := map[string]any{"title": "标题", "body": "<p>正文</p>", "excerpt": "摘要"}
	draft, err := contentservice.ArticlePageDraft(context.Background(), importSites{}, &contentdto.ContentResp{ID: importArticleID, Data: data}, &contentdto.ArticleImportReq{ProjectID: importProjectID, SiteID: importSiteID})
	if err != nil {
		t.Fatal(err)
	}
	doc := draft.DraftDocument
	page, err := builder.ParsePage(doc)
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if page.Settings.SEO.Title != "标题" || page.Settings.SEO.Description != "摘要" {
		t.Errorf("回落到文章字段失败：title=%q description=%q", page.Settings.SEO.Title, page.Settings.SEO.Description)
	}
	if page.Settings.SEO.FocusKeyword != "" {
		t.Errorf("没填主关键词时不该凭空造一个：%q", page.Settings.SEO.FocusKeyword)
	}
}

const (
	importProjectID = "00000000-0000-4000-8000-000000000001"
	importSiteID    = "00000000-0000-4000-8000-000000000002"
	importArticleID = "00000000-0000-4000-8000-000000000003"
	importOtherID   = "00000000-0000-4000-8000-000000000004"
)

type importSites struct{ projectcontract.SiteReader }

func (importSites) GetSite(_ context.Context, projectID, siteID string) (*projectcontract.SiteResp, error) {
	if projectID != importProjectID {
		return nil, facing.WithStatus(errors.New("other project"), 404)
	}
	if siteID != importSiteID {
		return &projectcontract.SiteResp{ID: siteID, ProjectID: importOtherID}, nil
	}
	return &projectcontract.SiteResp{ID: siteID, ProjectID: projectID}, nil
}

func TestArticleImportPreviewView(t *testing.T) {
	view, err := contentservice.ArticleImportPreview(map[string]any{"body": "<h2>一</h2><h2>二</h2><p>段落</p><div>壳里的字</div>"})
	if err != nil {
		t.Fatal(err)
	}
	if view.NodeCount != 4 {
		t.Errorf("节点数应为 4（两个标题 + 段落 + 剥壳后的文字），实际 %d", view.NodeCount)
	}
	if view.Lossless {
		t.Error("含被剥壳的 div 时必须标为有损")
	}
	if len(view.Types) != 2 {
		t.Fatalf("应出现两种组件，实际 %d 种", len(view.Types))
	}
	if view.Types[0].Type != "core.heading" || view.Types[0].Count != 2 {
		t.Errorf("标题计数错误：%+v", view.Types[0])
	}
	if len(view.Warnings) != 1 || view.Warnings[0].Action != "unwrap" {
		t.Errorf("降级动作应保留去壳事实：%+v", view.Warnings)
	}

	clean, err := contentservice.ArticleImportPreview(map[string]any{"body": "<h2>标题</h2><p>段落</p>"})
	if err != nil {
		t.Fatalf("转换失败：%v", err)
	}
	if v := clean; !v.Lossless {
		t.Errorf("无损输入被标成有损：%+v", v.Warnings)
	}
}

func TestArticleImportBlockViewStates(t *testing.T) {
	h := &Handle{pages: stubPageService{}}
	item := &contentdto.ContentResp{ID: "a1", Slug: "hello", Data: map[string]any{"title": "标题", "body": "<p>x</p>"}}
	sites := []projectcontract.SiteResp{{ID: "p1", Name: "官网"}}

	v := contentservice.ArticleImportBlock(h.pages, item, "a1", sites)
	if !v.ImportAvailable {
		t.Errorf("具备全部前置时应可用：%+v", v)
	} else if v.ImportDefaultPath != "/article-hello" {
		t.Errorf("默认路径应为 /article-<slug>，实际 %q", v.ImportDefaultPath)
	}
	if v := contentservice.ArticleImportBlock(h.pages, item, "", sites); v.ImportAvailable {
		t.Error("新建中（无 id）时不应给导入入口")
	}
	if v := contentservice.ArticleImportBlock(h.pages, item, "a1", nil); v.ImportAvailable {
		t.Error("没有站点工程时不应给导入入口")
	}
	if v := contentservice.ArticleImportBlock(nil, item, "a1", sites); v.ImportAvailable {
		t.Error("页面能力未装配时不应给导入入口")
	}
}

func importTestRouter(h *Handle) *web.Router {
	engine := web.New(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	g := engine.Group("/admin/articles")
	g.POST("/import-preview", h.ArticleImportPreview).Fragment("admin/content/components/article_import.html")
	g.Fragment().POST("/import-page", h.ArticleImportCreate)
	g.POST("/score", h.ArticleScorePanel).Fragment("admin/partials/seo_score.html")
	g.Fragment().GET("/seo/drawer", web.NoStore, h.ArticleSeoDrawer)
	engine.Group("/admin/articles").Stream().GET("/preview-frame", web.NoStore, h.ArticlePreviewFrame)
	if err := g.BindViews(); err != nil {
		panic(err)
	}
	return engine
}

func postImport(h *Handle, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/"+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	importTestRouter(h).ServeHTTP(rec, req)
	return rec
}

func TestArticleImportPreviewFragmentRenders(t *testing.T) {
	form := url.Values{"id": {importArticleID}, "projectId": {importProjectID}}
	h := &Handle{svc: importCreateContentService{item: &contentdto.ContentResp{ID: importArticleID, EntityType: "article", Data: map[string]any{"body": "<h2>标题</h2><div>内容</div>"}}}}
	rec := postImport(h, "import-preview", form)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, "转换结果：2 个组件") || !strings.Contains(body, "去壳保留内容") || !strings.Contains(body, "标题") {
		t.Fatalf("预览片段 %d %s", rec.Code, body)
	}
	h.svc = failingContentService{}
	rec = postImport(h, "import-preview", form)
	body = rec.Body.String()
	if rec.Code != 500 || !strings.Contains(body, "role=\"alert\"") || strings.Contains(body, "boom") || strings.Contains(body, "<html") {
		t.Fatalf("错误片段 %d %s", rec.Code, body)
	}
}

type importCreatePageService struct {
	pagecontract.PageService
	created *pagedto.CreateReq
}

func (s *importCreatePageService) Create(_ context.Context, req *pagedto.CreateReq) (*pagedto.PageResp, error) {
	s.created = req
	return &pagedto.PageResp{ID: "page-1"}, nil
}

type importCreateContentService struct {
	contentcontract.ContentService
	item *contentdto.ContentResp
}

func (s importCreateContentService) Get(_ context.Context, req *contentdto.GetReq) (*contentdto.ContentResp, error) {
	if req.ProjectID != importProjectID {
		return nil, facing.WithStatus(errors.New("other project"), 404)
	}
	return s.item, nil
}

// 导入创建成功必须返回带导航链接的 HTML 结论片段，不再由后端发 302：
// 界面导航只由发起模板的 data-write-nav 声明。
func TestArticleImportCreateRendersResultFragmentInsteadOfRedirect(t *testing.T) {
	pages := &importCreatePageService{}
	h := &Handle{
		svc: importCreateContentService{item: &contentdto.ContentResp{ID: importArticleID, EntityType: "article", Data: map[string]any{
			"title": "标题", "body": "<p>正文段落</p>",
		}}},
		pages: pages, sites: importSites{},
	}

	form := url.Values{"id": {importArticleID}, "projectId": {importProjectID}, "siteId": {importSiteID}, "draftPath": {"/from-article"}}
	rec := postImport(h, "import-page", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("成功应回 200 片段，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("成功不得发 302（导航归 data-write-nav），得到 Location=%q", loc)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("成功应回 HTML 片段，得到 %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-article-imported-link`) {
		t.Errorf("片段应含下一步导航锚点：%s", body)
	}
	if !strings.Contains(body, "page-1") {
		t.Errorf("链接应指向新建页面的 id：%s", body)
	}
	if pages.created == nil {
		t.Fatal("未调用页面创建")
	}
	if pages.created.SourceArticleID == nil || *pages.created.SourceArticleID != importArticleID || pages.created.ProjectID != importProjectID || pages.created.SiteID != importSiteID {
		t.Fatalf("导入创建必须带上只读出处（来源文章 id）: %+v", pages.created.SourceArticleID)
	}

	for _, tc := range []struct {
		field, value string
		status       int
	}{{"siteId", "", 400}, {"siteId", importOtherID, 404}, {"projectId", importOtherID, 404}, {"draftPath", " ", 400}, {"id", importOtherID, 404}} {
		old := form.Get(tc.field)
		form.Set(tc.field, tc.value)
		pages.created = nil
		rec = postImport(h, "import-page", form)
		if rec.Code != tc.status || pages.created != nil || strings.Contains(rec.Body.String(), "data-article-imported-link") {
			t.Errorf("错误归属 %s=%q %d %s", tc.field, tc.value, rec.Code, rec.Body.String())
		}
		form.Set(tc.field, old)
	}
}

type framePreviewStub struct {
	ArticleInstances
	html string
	err  error
	req  *presentationdto.PreviewInstanceReq
}

func (s *framePreviewStub) PreviewInstance(_ context.Context, req *presentationdto.PreviewInstanceReq) (*presentationdto.PreviewInstanceResp, error) {
	s.req = req
	return &presentationdto.PreviewInstanceResp{HTML: s.html}, s.err
}

func TestArticlePreviewFrameDocuments(t *testing.T) {
	query := "?projectId=" + importProjectID + "&id=" + importArticleID
	for _, tc := range []struct {
		name, query string
		svc         *framePreviewStub
		want        string
	}{
		{"未保存", "", nil, "保存这篇文章后"},
		{"未装配", query, nil, "预览不可用"},
		{"编译异常", query, &framePreviewStub{err: errors.New("private error")}, "预览渲染失败"},
		{"无内容", query, &framePreviewStub{}, "还没有可渲染的详情页"},
		{"独立文档", query, &framePreviewStub{html: "<html><body>文章<script>private error</script></body></html>"}, "<html><body>文章</body></html>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &Handle{}
			if tc.svc != nil {
				h.publishInstances = tc.svc
			}
			rec := httptest.NewRecorder()
			importTestRouter(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles/preview-frame"+tc.query, nil))
			body := rec.Body.String()
			if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, tc.want) || strings.Contains(body, "private error") {
				t.Fatalf("预览文档 %d %s", rec.Code, body)
			}
			if tc.svc != nil && (tc.svc.req == nil || tc.svc.req.ProjectID != importProjectID || tc.svc.req.EntityID != importArticleID || tc.svc.req.EntityType != "article") {
				t.Fatalf("预览请求工程或来源错误 %+v", tc.svc.req)
			}
		})
	}
}

func TestArticleSeoFragments(t *testing.T) {
	h := &Handle{svc: importCreateContentService{item: &contentdto.ContentResp{ID: importArticleID, EntityType: "article", Slug: "post", Data: map[string]any{"title": "已保存标题", "body": "<p>已保存内容</p>"}}}}
	rec := httptest.NewRecorder()
	importTestRouter(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles/seo/drawer?projectId="+importProjectID+"&id="+importArticleID, nil))
	body := rec.Body.String()
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, "data-drawer-fragment") || !strings.Contains(body, "已保存标题") {
		t.Fatalf("评分抽屉 %d %s", rec.Code, body)
	}
	rec = postImport(h, "score", url.Values{"title": {"未保存标题"}, "body": {"<p>新内容</p>"}})
	body = rec.Body.String()
	if rec.Code != 200 || strings.Contains(body, "data-drawer-fragment") || !strings.Contains(body, "未保存标题") {
		t.Fatalf("实时评分 %d %s", rec.Code, body)
	}
}
