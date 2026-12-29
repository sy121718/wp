package contenthttp

import (
	"context"
	contentenums "go_wp/internal/module/content/enums"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type wave3bDefaultSiteStub struct {
	site *projectcontract.SiteResp
}

func (s *wave3bDefaultSiteStub) GetSite(context.Context, string, string) (*projectcontract.SiteResp, error) {
	return nil, nil
}
func (s *wave3bDefaultSiteStub) GetDefaultSite(context.Context, string) (*projectcontract.SiteResp, error) {
	return s.site, nil
}
func (s *wave3bDefaultSiteStub) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	if s.site == nil {
		return nil, nil
	}
	return []projectcontract.SiteResp{*s.site}, nil
}
func (s *wave3bDefaultSiteStub) ListSiteDomains(context.Context, string, string) ([]projectcontract.SiteDomainResp, error) {
	return nil, nil
}

type wave3bPublishPortStub struct {
	ArticleInstances
	created *presentationdto.CreateInstanceReq
	queried *presentationdto.GetByEntityReq
}

func (s *wave3bPublishPortStub) CreateInstance(_ context.Context, req *presentationdto.CreateInstanceReq) (*presentationdto.InstanceResp, error) {
	s.created = req
	return &presentationdto.InstanceResp{ID: "inst-1", ProjectID: req.ProjectID}, nil
}
func (s *wave3bPublishPortStub) GetByEntity(_ context.Context, req *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error) {
	s.queried = req
	return &presentationdto.InstanceResp{ID: "inst-1", ProjectID: req.ProjectID, SiteID: req.SiteID, EntityType: req.EntityType, EntityID: req.EntityID}, nil
}
func (s *wave3bPublishPortStub) ReapplyPreset(_ context.Context, _ *presentationdto.ReapplyPresetReq) (*presentationdto.InstanceResp, error) {
	return &presentationdto.InstanceResp{ID: "inst-1"}, nil
}

func TestWave3BArticlePublishUsesDefaultSiteID(t *testing.T) {
	pub := &wave3bPublishPortStub{}
	h := &Handle{
		sites:            &wave3bDefaultSiteStub{site: &projectcontract.SiteResp{ID: "site-def", ProjectID: "p1", IsDefault: true}},
		publishInstances: pub,
	}
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.Group("").SuccessFragment().POST("/admin/articles/publish", h.ArticlePublish).OnSuccess(contentenums.PublishOkPublished, "已发布。")

	form := url.Values{"id": {"a1"}, "projectId": {"p1"}, "urlPath": {"/blog/hello"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/publish", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if pub.created == nil {
		t.Fatalf("应调用 CreateInstance，status=%d body=%s", rec.Code, rec.Body.String())
	}
	if pub.created.SiteID != "site-def" {
		t.Fatalf("CreateInstance.SiteID = %q, want site-def", pub.created.SiteID)
	}
}

func TestWave3BArticleListLinksIncludeProjectID(t *testing.T) {
	data := &contentdto.ArticleListPageResp{ArticleListResult: contentdto.ArticleListResult{
		ProjectID: "proj-2",
		Rows: []contentdto.ArticleListRowResp{
			{ID: "art-9", ProjectID: "proj-2", Title: "第二工程文章"},
		},
		Total: 1,
	}}
	body := renderAdminTemplate(t, "admin/content/articles.html", articleLayoutData(data))
	if !strings.Contains(body, "/admin/articles/detail?id=art-9&amp;projectId=proj-2") {
		t.Errorf("文章列表跳转详情页应携带 projectId：\n%s", body)
	}
}

func TestWave3BArticleEditImportFormsProjectID(t *testing.T) {
	data := articleEditFixture(t, &Handle{}, &contentdto.ContentResp{
		ID: "art-9", Slug: "test", Data: map[string]any{"title": "文章标题", "body": "<p>正文</p>"},
	}, "proj-2")
	data.ImportAvailable = true
	data.ImportHasPublished = true
	data.ImportDefaultPath = "/article-test"
	data.Sites = []projectcontract.SiteResp{{ID: "site1", ProjectID: "proj-2", Name: "主站", IsDefault: true}, {ID: "site2", ProjectID: "proj-2", Name: "分站"}}
	base := articleLayoutData(data)
	base["jsVer"] = "1"
	base["canAccess"] = func(string, ...string) bool { return true }
	body := renderAdminTemplate(t, "admin/content/article_edit.html", base)
	previewIdx := strings.Index(body, `action="/admin/articles/import-preview"`)
	importIdx := strings.Index(body, `id="article-import-form"`)
	if previewIdx < 0 || importIdx < 0 {
		t.Fatalf("缺少导入预览或导入建页表单")
	}
	previewSeg := body[previewIdx:importIdx]
	if !strings.Contains(previewSeg, `name="projectId" value="proj-2"`) {
		t.Errorf("导入预览表单缺少隐藏 projectId：%s", previewSeg)
	}
	importSeg := strings.SplitN(body[importIdx:], "</form>", 2)[0]
	if strings.Count(importSeg, `name="projectId"`) != 1 || !strings.Contains(importSeg, `name="projectId" value="proj-2"`) {
		t.Errorf("建页仅能提交当前文章工程 %s", importSeg)
	}
	if !strings.Contains(importSeg, `name="siteId"`) || !strings.Contains(importSeg, `<option value="site1" selected>`) || !strings.Contains(importSeg, `<option value="site2">`) {
		t.Errorf("用户应能在当前工程内选择站点 %s", importSeg)
	}
}

type articleDetailSites struct {
	importSites
	calls int
	site  *projectcontract.SiteResp
}

func (s *articleDetailSites) GetDefaultSite(context.Context, string) (*projectcontract.SiteResp, error) {
	s.calls++
	return s.site, nil
}

func (s *articleDetailSites) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	return []projectcontract.SiteResp{*s.site, {ID: importSiteID, ProjectID: importProjectID, Name: "分站"}}, nil
}

func TestArticleDetailReadsOnlySelectedSite(t *testing.T) {
	const defaultID = "00000000-0000-4000-8000-000000000005"
	for _, tc := range []struct {
		name, siteID, want string
		code, defaults     int
	}{
		{"默认站点", "", defaultID, 200, 1},
		{"指定站点", importSiteID, importSiteID, 200, 0},
		{"跨工程", importOtherID, "", 404, 0},
		{"非法参数", "broken", "", 400, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sites := &articleDetailSites{site: &projectcontract.SiteResp{ID: defaultID, ProjectID: importProjectID}}
			pub := &wave3bPublishPortStub{}
			h := &Handle{editor: importCreateContentService{item: &contentdto.ContentResp{ID: importArticleID, EntityType: "article", Data: map[string]any{"title": "站点测试"}}}, sites: sites, publishInstances: pub}
			r := web.New(nil)
			r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
			pageview.InstallOnRouter(r)
			r.GET("/admin/articles/detail", h.ArticleDetailPage)
			if err := r.Group("/admin/articles").BindViews(); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/articles/detail?projectId="+importProjectID+"&id="+importArticleID+"&siteId="+tc.siteID, nil))
			if rec.Code != tc.code || sites.calls != tc.defaults {
				t.Fatalf("详情状态=%d 默认站点读取=%d", rec.Code, sites.calls)
			}
			if tc.want == "" {
				if pub.queried != nil {
					t.Fatalf("非法站点不得查询发布实例：%+v", pub.queried)
				}
			} else if pub.queried == nil || pub.queried.SiteID != tc.want || pub.queried.ProjectID != importProjectID || !strings.Contains(rec.Body.String(), "站点测试") {
				t.Fatalf("详情站点错误：%+v", pub.queried)
			}
		})
	}
}

func TestArticleBulkPublishRequiresOneDefaultSite(t *testing.T) {
	for _, tc := range []struct {
		name string
		site *projectcontract.SiteResp
		code int
	}{
		{"缺失", nil, 404},
		{"跨工程", &projectcontract.SiteResp{ID: importSiteID, ProjectID: importOtherID}, 404},
		{"默认", &projectcontract.SiteResp{ID: importSiteID, ProjectID: importProjectID}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sites := &articleDetailSites{site: tc.site}
			pub := &articleBulkPublishStub{}
			h := &Handle{articlePublishInputs: (&articleBulkDeleteStub{}).ArticlePublishInputs, sites: sites, publishInstances: pub}
			r := web.New(nil)
			r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
			pageview.InstallOnRouter(r)
			r.SuccessFragment().POST("/admin/articles/bulk-publish", h.ArticlesBulkPublish).OnSuccess(contentenums.PublishOkPublished, "已发布。")
			rec := articleBulkPostPath(r, "/admin/articles/bulk-publish", url.Values{"projectId": {importProjectID}, "ids": {"a1", "a2"}})
			if rec.Code != tc.code || sites.calls != 1 {
				t.Fatalf("批量发布状态=%d 默认站点读取=%d", rec.Code, sites.calls)
			}
			if tc.code != 200 && len(pub.batches) != 0 {
				t.Fatalf("无合法默认站点不得触发发布：%+v", pub.batches)
			}
			if tc.code == 200 && (len(pub.batches) != 1 || len(pub.batches[0]) != 2 || pub.batches[0][0].SiteID != importSiteID || pub.batches[0][1].SiteID != importSiteID) {
				t.Fatalf("发布批次应使用同一默认站点：%+v", pub.batches)
			}
		})
	}
}

type mismatchedArticlePort struct{ wave3bPublishPortStub }

func (p *mismatchedArticlePort) GetByEntity(ctx context.Context, req *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error) {
	item, err := p.wave3bPublishPortStub.GetByEntity(ctx, req)
	if err != nil {
		return nil, err
	}
	item.SiteID = "other-site"
	return item, nil
}

func TestArticleSelectedSitePreview(t *testing.T) {
	sites := &articleDetailSites{}
	port := &wave3bPublishPortStub{}
	q := &contentdto.ArticleIDQuery{ProjectID: importProjectID, ID: importArticleID, SiteID: importSiteID, Lang: "en-US"}
	req, err := contentservice.ArticlePreviewRequest(t.Context(), sites, port, q)
	if err != nil || req.InstanceID != "inst-1" || req.Lang != q.Lang || port.queried.SiteID != q.SiteID || port.queried.EntityID != q.ID || port.queried.ProjectID != q.ProjectID {
		t.Fatalf("预览未命中本站文章实例 %+v %v", req, err)
	}
	if _, err := contentservice.ArticlePreviewRequest(t.Context(), sites, &mismatchedArticlePort{}, q); err == nil {
		t.Fatal("不应预览同工程其他站点实例")
	}
	q.SiteID = importOtherID
	port.queried = nil
	if _, err := contentservice.ArticlePreviewRequest(t.Context(), sites, port, q); err == nil || port.queried != nil {
		t.Fatal("跨工程站点不得查询实例")
	}
}
