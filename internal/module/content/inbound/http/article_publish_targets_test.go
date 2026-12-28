package contenthttp

import (
	"context"
	"errors"
	contentenums "go_wp/internal/module/content/enums"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type articleSitesStub struct {
	sites []projectcontract.SiteResp
	err   error
}

func (s *articleSitesStub) GetSite(_ context.Context, _, _ string) (*projectcontract.SiteResp, error) {
	return nil, nil
}
func (s *articleSitesStub) GetDefaultSite(_ context.Context, _ string) (*projectcontract.SiteResp, error) {
	return nil, nil
}
func (s *articleSitesStub) ListSites(_ context.Context, _ string) ([]projectcontract.SiteResp, error) {
	return s.sites, s.err
}
func (s *articleSitesStub) ListSiteDomains(_ context.Context, _, _ string) ([]projectcontract.SiteDomainResp, error) {
	return nil, nil
}

type articleTargetsStub struct {
	listed       []string
	listErr      error
	replaceErr   error
	replaceCalls int
	lastProject  string
	lastType     string
	lastEntity   string
	lastSiteIDs  []string
}

func (s *articleTargetsStub) ListTargetSiteIDs(_ context.Context, _, _, _ string) ([]string, error) {
	return s.listed, s.listErr
}

func (s *articleTargetsStub) ReplaceTargets(_ context.Context, projectID, entityType, entityID string, siteIDs []string) ([]string, error) {
	s.replaceCalls++
	s.lastProject = projectID
	s.lastType = entityType
	s.lastEntity = entityID
	s.lastSiteIDs = append([]string(nil), siteIDs...)
	if s.replaceErr != nil {
		return nil, s.replaceErr
	}
	return s.lastSiteIDs, nil
}

type articleCreateUpdateStub struct {
	contentcontract.ContentService
	item       *contentdto.ContentResp
	err        error
	lastCreate *contentdto.CreateReq
	lastUpdate *contentdto.UpdateReq
}

func (s *articleCreateUpdateStub) Create(_ context.Context, req *contentdto.CreateReq) (*contentdto.ContentResp, error) {
	s.lastCreate = req
	if s.err != nil {
		return nil, s.err
	}
	return s.item, nil
}
func (s *articleCreateUpdateStub) Update(_ context.Context, req *contentdto.UpdateReq) (*contentdto.ContentResp, error) {
	s.lastUpdate = req
	if s.err != nil {
		return nil, s.err
	}
	return s.item, nil
}
func (s *articleCreateUpdateStub) ListAllArticleCategories(_ context.Context, _ string) ([]*contentdto.ContentResp, error) {
	return nil, nil
}

func articleTargetsTestEngine(h *Handle) *web.Router {
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	g := e.Group("").Fragment()
	g.POST("/admin/articles/create", h.ArticleCreate)
	g.SuccessFragment().POST("/admin/articles/update", h.ArticleUpdate).OnSuccess(contentenums.OkSaved, "已保存。")
	if err := e.Group("/admin/articles").BindViews(); err != nil {
		panic(err)
	}
	return e
}

func TestArticleEditPageEchoesPublishTargetsAndDefaultSite(t *testing.T) {
	sites := []projectcontract.SiteResp{
		{ID: "site-1", Code: "main", Name: "主站", IsDefault: true},
		{ID: "site-2", Code: "eu", Name: "欧洲站", IsDefault: false},
	}

	t.Run("编辑已有文章回显已投放站点与隐藏标记", func(t *testing.T) {
		h := &Handle{
			svc:     &articleCreateUpdateStub{},
			sites:   &articleSitesStub{sites: sites},
			targets: &articleTargetsStub{listed: []string{"site-2"}},
		}
		item := &contentdto.ContentResp{ID: "a1", Slug: "hello", Data: map[string]any{"title": "测试文章"}}
		data := articleEditFixture(t, h, item, "p1")

		if !data.TargetSites["site-2"] || data.TargetSites["site-1"] {
			t.Fatalf("TargetSites = %v, want only site-2 true", data.TargetSites)
		}
		body := renderAdminTemplate(t, "admin/content/article_edit.html", articleLayoutData(data))
		if !strings.Contains(body, `name="targetSitesPresent" value="1"`) {
			t.Errorf("缺少 targetSitesPresent 隐藏字段：\n%s", body)
		}
		if !strings.Contains(body, `name="targetSiteIds" value="site-2" checked`) {
			t.Errorf("site-2 应回显 checked：\n%s", body)
		}
		if strings.Contains(body, `name="targetSiteIds" value="site-1" checked`) {
			t.Errorf("site-1 不应被勾选：\n%s", body)
		}
	})

	t.Run("新建文章默认勾选 IsDefault 站点", func(t *testing.T) {
		h := &Handle{
			svc:     &articleCreateUpdateStub{},
			sites:   &articleSitesStub{sites: sites},
			targets: &articleTargetsStub{listed: []string{"site-2"}},
		}
		data := articleEditFixture(t, h, nil, "p1")

		body := renderAdminTemplate(t, "admin/content/article_edit.html", articleLayoutData(data))
		if !strings.Contains(body, `name="targetSiteIds" value="site-1" checked`) {
			t.Errorf("默认站点 site-1 应勾选：\n%s", body)
		}
		if strings.Contains(body, `name="targetSiteIds" value="site-2" checked`) {
			t.Errorf("非默认站点 site-2 不应默认勾选：\n%s", body)
		}
	})
}

func TestArticleSavePublishTargetsDistinguishesPresentVsOmitted(t *testing.T) {
	t.Run("更新带 targetSitesPresent=1 且勾选多站时透传给 service 同事务提交", func(t *testing.T) {
		svc := &articleCreateUpdateStub{item: &contentdto.ContentResp{ID: "a1"}}
		h := &Handle{svc: svc, targets: &articleTargetsStub{}}
		form := url.Values{
			"projectId":          {"p1"},
			"id":                 {"a1"},
			"title":              {"标题"},
			"targetSitesPresent": {"1"},
			"targetSiteIds":      {"site-2", " site-1 ", "site-2"},
		}
		rec := postForm(articleTargetsTestEngine(h), "/admin/articles/update", form)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastUpdate == nil || svc.lastUpdate.TargetSitesPresent != "1" || !reflect.DeepEqual(svc.lastUpdate.TargetSiteIDs, []string{"site-2", "site-1"}) {
			t.Fatalf("unexpected UpdateReq: %+v", svc.lastUpdate)
		}
	})

	t.Run("更新带 targetSitesPresent=1 且全部取消勾选时显式透传空切片", func(t *testing.T) {
		svc := &articleCreateUpdateStub{item: &contentdto.ContentResp{ID: "a1"}}
		h := &Handle{svc: svc, targets: &articleTargetsStub{}}
		form := url.Values{
			"projectId":          {"p1"},
			"id":                 {"a1"},
			"title":              {"标题"},
			"targetSitesPresent": {"1"},
		}
		rec := postForm(articleTargetsTestEngine(h), "/admin/articles/update", form)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastUpdate == nil || svc.lastUpdate.TargetSitesPresent != "1" || len(svc.lastUpdate.TargetSiteIDs) != 0 {
			t.Fatalf("expected explicit empty targets in UpdateReq, got %+v", svc.lastUpdate)
		}
	})

	t.Run("更新未带 targetSitesPresent 时标记保持为空", func(t *testing.T) {
		svc := &articleCreateUpdateStub{item: &contentdto.ContentResp{ID: "a1"}}
		h := &Handle{svc: svc, targets: &articleTargetsStub{}}
		form := url.Values{
			"projectId": {"p1"},
			"id":        {"a1"},
			"title":     {"标题"},
		}
		rec := postForm(articleTargetsTestEngine(h), "/admin/articles/update", form)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastUpdate == nil || svc.lastUpdate.TargetSitesPresent != "" {
			t.Fatalf("expected empty TargetSitesPresent, got %+v", svc.lastUpdate)
		}
	})

	t.Run("service 同事务失败时返回错误片段", func(t *testing.T) {
		svc := &articleCreateUpdateStub{err: errors.New("boom")}
		h := &Handle{svc: svc, targets: &articleTargetsStub{}}
		form := url.Values{
			"projectId":          {"p1"},
			"id":                 {"a1"},
			"title":              {"标题"},
			"targetSitesPresent": {"1"},
			"targetSiteIds":      {"site-1"},
		}
		rec := postForm(articleTargetsTestEngine(h), "/admin/articles/update", form)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("新建带 targetSitesPresent=1 时透传给 service 同事务提交", func(t *testing.T) {
		svc := &articleCreateUpdateStub{item: &contentdto.ContentResp{ID: "new-1"}}
		h := &Handle{svc: svc, targets: &articleTargetsStub{}}
		form := url.Values{
			"projectId":          {"p1"},
			"title":              {"新文章"},
			"targetSitesPresent": {"1"},
			"targetSiteIds":      {"site-1", "site-2"},
		}
		rec := postForm(articleTargetsTestEngine(h), "/admin/articles/create", form)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastCreate == nil || svc.lastCreate.TargetSitesPresent != "1" || !reflect.DeepEqual(svc.lastCreate.TargetSiteIDs, []string{"site-1", "site-2"}) {
			t.Fatalf("unexpected CreateReq: %+v", svc.lastCreate)
		}
	})
}

func postForm(e *web.Router, target string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestArticleEditTargetsCannotClearOnIncompleteRead(t *testing.T) {
	item := &contentdto.ContentResp{ID: "a1", Slug: "test", Data: map[string]any{"title": "投放"}}
	h := &Handle{svc: &articleCreateUpdateStub{}, sites: &articleSitesStub{sites: []projectcontract.SiteResp{{ID: "site-1", ProjectID: "p1"}}}}
	data := articleEditFixture(t, h, item, "p1")
	if strings.Contains(renderAdminTemplate(t, "admin/content/article_edit.html", articleLayoutData(data)), `name="targetSitesPresent"`) {
		t.Fatal("没有读口时不得提交投放替换标记")
	}
	for _, v := range []*articleTargetsStub{{listed: []string{"site-2"}}, {listErr: errors.New("read failure")}} {
		h.targets = v
		if _, err := h.articleEditData(t.Context(), item, "p1", nil, "", "zh-CN"); err == nil {
			t.Fatal("读取失败或存在工程外站点时不得生成表单")
		}
	}
	h.sites = &articleSitesStub{sites: []projectcontract.SiteResp{{ID: "site-1", ProjectID: "p2"}}}
	h.targets = &articleTargetsStub{listed: []string{"site-1"}}
	if _, err := h.articleEditData(t.Context(), item, "p1", nil, "", "zh-CN"); err == nil {
		t.Fatal("不能渲染其他工程站点")
	}
}
