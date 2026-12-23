package contenthttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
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
	articlePublishPort
	created *presentationdto.CreateInstanceReq
	queried *presentationdto.GetByEntityReq
}

func (s *wave3bPublishPortStub) CreateInstance(_ context.Context, req *presentationdto.CreateInstanceReq) (*presentationdto.InstanceResp, error) {
	s.created = req
	return &presentationdto.InstanceResp{ID: "inst-1", ProjectID: req.ProjectID}, nil
}
func (s *wave3bPublishPortStub) GetByEntity(_ context.Context, req *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error) {
	s.queried = req
	return &presentationdto.InstanceResp{ID: "inst-1", ProjectID: req.ProjectID}, nil
}
func (s *wave3bPublishPortStub) ReapplyPreset(_ context.Context, _ *presentationdto.ReapplyPresetReq) (*presentationdto.InstanceResp, error) {
	return &presentationdto.InstanceResp{ID: "inst-1"}, nil
}

func TestWave3BResolveSiteIDFallsBackToDefault(t *testing.T) {
	h := &Handle{sites: &wave3bDefaultSiteStub{site: &projectcontract.SiteResp{ID: "site-def", IsDefault: true}}}
	if got := h.resolveSiteID(context.Background(), "p1", ""); got != "site-def" {
		t.Fatalf("空 siteId 应回退默认站点，实际 %q", got)
	}
	if got := h.resolveSiteID(context.Background(), "p1", " site-explicit "); got != "site-explicit" {
		t.Fatalf("显式 siteId 不应被覆盖，实际 %q", got)
	}
}

func TestWave3BArticlePublishUsesDefaultSiteID(t *testing.T) {
	pub := &wave3bPublishPortStub{}
	h := &Handle{
		sites:            &wave3bDefaultSiteStub{site: &projectcontract.SiteResp{ID: "site-def", IsDefault: true}},
		publishInstances: pub,
	}
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.Group("").Fragment().POST("/admin/articles/publish", h.ArticlePublish)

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
	data := &contentdto.ArticleListPageResp{
		ProjectID: "proj-2",
		Rows: []contentdto.ArticleListRowResp{
			{ID: "art-9", ProjectID: "proj-2", Title: "第二工程文章", EditURL: "/admin/articles/edit?id=art-9&projectId=proj-2"},
		},
		Total: 1,
	}
	body := renderAdminTemplate(t, ArticlesPageTemplate, articleLayoutData(data))
	if !strings.Contains(body, "/admin/articles/detail?id=art-9&amp;projectId=proj-2") {
		t.Errorf("文章列表跳转详情页应携带 projectId：\n%s", body)
	}
}

func TestWave3BArticleEditImportFormsProjectID(t *testing.T) {
	data := articleEditPageData(context.Background(), &Handle{}, &contentdto.ContentResp{
		ID: "art-9", Slug: "test", Data: map[string]any{"title": "文章标题", "body": "<p>正文</p>"},
	}, "art-9", facing.Msg{}, "zh-CN", "proj-2", contentdto.ArticleEditPageResp{}.L10n)
	data.ImportAvailable = true
	data.ImportHasPublished = true
	data.ImportDefaultPath = "/article-test"
	data.ImportProjects = []contentdto.OptionResp{
		{ID: "proj-1", Name: "工程一"},
		{ID: "proj-2", Name: "工程二"},
	}
	base := articleLayoutData(data)
	base["jsVer"] = "1"
	base["canAccess"] = func(string, ...string) bool { return true }
	body := renderAdminTemplate(t, ArticleEditPageTemplate, base)
	previewIdx := strings.Index(body, `action="/admin/articles/import-preview"`)
	importIdx := strings.Index(body, `id="article-import-form"`)
	if previewIdx < 0 || importIdx < 0 {
		t.Fatalf("缺少导入预览或导入建页表单")
	}
	previewSeg := body[previewIdx:importIdx]
	if !strings.Contains(previewSeg, `name="projectId" value="proj-2"`) {
		t.Errorf("导入预览表单缺少隐藏 projectId：%s", previewSeg)
	}
	importSeg := body[importIdx : importIdx+1200]
	if strings.Contains(importSeg, `<input type="hidden" name="projectId"`) {
		t.Errorf("导入建页表单不应重复提交 hidden projectId：%s", importSeg)
	}
	if !strings.Contains(importSeg, `<option value="proj-2" selected>`) {
		t.Errorf("导入建页下拉应默认选中当前工程：%s", importSeg)
	}
}
