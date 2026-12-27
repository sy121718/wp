package producthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type productSitesStub struct {
	sites []projectcontract.SiteResp
	err   error
}

func (s *productSitesStub) GetSite(_ context.Context, _, _ string) (*projectcontract.SiteResp, error) {
	return nil, nil
}
func (s *productSitesStub) GetDefaultSite(_ context.Context, _ string) (*projectcontract.SiteResp, error) {
	return nil, nil
}
func (s *productSitesStub) ListSites(_ context.Context, _ string) ([]projectcontract.SiteResp, error) {
	return s.sites, s.err
}
func (s *productSitesStub) ListSiteDomains(_ context.Context, _, _ string) ([]projectcontract.SiteDomainResp, error) {
	return nil, nil
}

type productTargetsStub struct {
	listed       []string
	listErr      error
	replaceErr   error
	replaceCalls int
	lastProject  string
	lastType     string
	lastEntity   string
	lastSiteIDs  []string
}

func (s *productTargetsStub) ListTargetSiteIDs(_ context.Context, _, _, _ string) ([]string, error) {
	return s.listed, s.listErr
}

func (s *productTargetsStub) ReplaceTargets(_ context.Context, projectID, entityType, entityID string, siteIDs []string) ([]string, error) {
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

type productCreateUpdateTargetsStub struct {
	productPageReaderStub
	item       *productdto.ProductResp
	err        error
	lastCreate *productdto.CreateReq
	lastUpdate *productdto.UpdateReq
}

func (s *productCreateUpdateTargetsStub) Create(_ context.Context, req *productdto.CreateReq) (*productdto.ProductResp, error) {
	s.lastCreate = req
	if s.err != nil {
		return nil, s.err
	}
	return s.item, nil
}

func (s *productCreateUpdateTargetsStub) Update(_ context.Context, req *productdto.UpdateReq) (*productdto.ProductResp, error) {
	s.lastUpdate = req
	if s.err != nil {
		return nil, s.err
	}
	return s.item, nil
}

func productTargetsWriteEngine(h *ProductHandle) *web.Router {
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(e)
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	g := e.Group("/api/product").Scene(productScene)
	g.Fragment().POST("/create", h.Create)
	g.POST("/update", h.Update)
	if err := e.Group("/api/product/create").BindViews(); err != nil {
		panic(err)
	}
	return e
}

func TestProductEditPageEchoesPublishTargetsAndNewDefaultsSite(t *testing.T) {
	sites := []projectcontract.SiteResp{
		{ID: "site-1", Code: "main", Name: "主站", IsDefault: true},
		{ID: "site-2", Code: "eu", Name: "欧洲站", IsDefault: false},
	}

	t.Run("编辑已有商品回显已投放站点与隐藏标记", func(t *testing.T) {
		p := productRowForRender()
		svc := &productPageReaderStub{
			product:    p,
			attributes: p.Attributes,
		}
		h := &ProductHandle{
			svc:     svc,
			sites:   &productSitesStub{sites: sites},
			targets: &productTargetsStub{listed: []string{"site-2"}},
		}
		rec := editorRequest(t, h, "/admin/products/edit?project=p1&product=prod-1")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, headOf(rec.Body.String()))
		}
		body := rec.Body.String()
		if !strings.Contains(body, `name="targetSitesPresent" value="1"`) {
			t.Errorf("缺少 targetSitesPresent 隐藏字段：\n%s", headOf(body))
		}
		if !strings.Contains(body, `name="targetSiteIds" value="site-2" checked`) {
			t.Errorf("site-2 应回显 checked：\n%s", headOf(body))
		}
		if strings.Contains(body, `name="targetSiteIds" value="site-1" checked`) {
			t.Errorf("site-1 不应被勾选：\n%s", headOf(body))
		}
	})

	t.Run("无法确认投放时不提交站点清空标记", func(t *testing.T) {
		for _, targets := range []*productTargetsStub{{listErr: errors.New("injected")}, {listed: []string{"other-project-site"}}} {
			h := &ProductHandle{svc: &productPageReaderStub{product: productRowForRender()}, sites: &productSitesStub{sites: sites}, targets: targets}
			rec := editorRequest(t, h, "/admin/products/edit?project=p1&product=prod-1")
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `name="targetSitesPresent"`) || strings.Contains(rec.Body.String(), `name="targetSiteIds"`) {
				t.Fatalf("投放不可用时应省略投放字段 %d %s", rec.Code, headOf(rec.Body.String()))
			}
		}
	})

	t.Run("新建商品页默认勾选 IsDefault 站点", func(t *testing.T) {
		p := productRowForRender()
		svc := &productPageReaderStub{
			product:    p,
			attributes: p.Attributes,
		}
		h := &ProductHandle{
			svc:     svc,
			sites:   &productSitesStub{sites: sites},
			targets: &productTargetsStub{listed: []string{"site-2"}},
		}
		result := productservice.ReadProductSites(context.Background(), h.sites, h.targets, "p1", "")
		gotSites, targetIDs, targetMap := result.Sites, result.TargetIDs, result.Targets
		if len(gotSites) != 2 {
			t.Fatalf("len(Sites) = %d, want 2", len(gotSites))
		}
		if !reflect.DeepEqual(targetIDs, []string{"site-1"}) {
			t.Fatalf("TargetSiteIDs = %v, want [site-1]", targetIDs)
		}
		if !targetMap["site-1"] || targetMap["site-2"] {
			t.Fatalf("TargetSites = %v, want only site-1 true", targetMap)
		}
		rec := productPageRequest(t, h, "/admin/products/new?project=p1")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "</html>") {
			t.Fatalf("新建商品页渲染失败: %d %s", rec.Code, headOf(rec.Body.String()))
		}
	})
}

func TestProductSavePublishTargetsDistinguishesPresentVsOmitted(t *testing.T) {
	t.Run("Update 带 targetSitesPresent=1 且勾选多站时透传给 service 同事务提交", func(t *testing.T) {
		svc := &productCreateUpdateTargetsStub{item: &productdto.ProductResp{ID: "prod-1", ProjectID: "p1"}}
		h := &ProductHandle{svc: svc, targets: &productTargetsStub{}}
		rec := postJSON(productTargetsWriteEngine(h), "/api/product/update",
			`{"id":"prod-1","projectId":"p1","name":"测试商品","targetSitesPresent":"1","targetSiteIds":["site-2"," site-1 ","site-2"]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastUpdate == nil || svc.lastUpdate.TargetSitesPresent != "1" || !reflect.DeepEqual(svc.lastUpdate.TargetSiteIDs, []string{"site-2", " site-1 ", "site-2"}) {
			t.Fatalf("unexpected UpdateReq: %+v", svc.lastUpdate)
		}
	})

	t.Run("Update 带 targetSitesPresent=1 且全部取消勾选时显式透传空切片", func(t *testing.T) {
		svc := &productCreateUpdateTargetsStub{item: &productdto.ProductResp{ID: "prod-1", ProjectID: "p1"}}
		h := &ProductHandle{svc: svc, targets: &productTargetsStub{}}
		rec := postJSON(productTargetsWriteEngine(h), "/api/product/update",
			`{"id":"prod-1","projectId":"p1","name":"测试商品","targetSitesPresent":"1","targetSiteIds":[]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastUpdate == nil || svc.lastUpdate.TargetSitesPresent != "1" || len(svc.lastUpdate.TargetSiteIDs) != 0 {
			t.Fatalf("expected explicit empty targets in UpdateReq, got %+v", svc.lastUpdate)
		}
	})

	t.Run("Update 未带 targetSitesPresent 时标记保持为空", func(t *testing.T) {
		svc := &productCreateUpdateTargetsStub{item: &productdto.ProductResp{ID: "prod-1", ProjectID: "p1"}}
		h := &ProductHandle{svc: svc, targets: &productTargetsStub{}}
		rec := postJSON(productTargetsWriteEngine(h), "/api/product/update",
			`{"id":"prod-1","projectId":"p1","name":"测试商品","targetSiteIds":["site-1"]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastUpdate == nil || svc.lastUpdate.TargetSitesPresent != "" {
			t.Fatalf("expected empty TargetSitesPresent, got %+v", svc.lastUpdate)
		}
	})

	t.Run("Update service 同事务失败时返回 500", func(t *testing.T) {
		svc := &productCreateUpdateTargetsStub{err: errors.New("boom")}
		h := &ProductHandle{svc: svc, targets: &productTargetsStub{}}
		rec := postJSON(productTargetsWriteEngine(h), "/api/product/update",
			`{"id":"prod-1","projectId":"p1","name":"测试商品","targetSitesPresent":"1","targetSiteIds":["site-1"]}`)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Create 表单带 targetSitesPresent=1 时透传给 service 同事务提交", func(t *testing.T) {
		svc := &productCreateUpdateTargetsStub{item: &productdto.ProductResp{ID: "prod-new", ProjectID: "p1"}}
		h := &ProductHandle{svc: svc, targets: &productTargetsStub{}}
		form := url.Values{
			"projectId":          {"p1"},
			"name":               {"新商品"},
			"targetSitesPresent": {"1"},
			"targetSiteIds":      {"site-1", " site-2 ", "site-1"},
		}
		req := httptest.NewRequest(http.MethodPost, "/api/product/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		productTargetsWriteEngine(h).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastCreate == nil || svc.lastCreate.TargetSitesPresent != "1" || !reflect.DeepEqual(svc.lastCreate.TargetSiteIDs, []string{"site-1", " site-2 ", "site-1"}) {
			t.Fatalf("unexpected CreateReq: %+v", svc.lastCreate)
		}
	})

	t.Run("Create 表单未带 targetSitesPresent 时标记保持为空", func(t *testing.T) {
		svc := &productCreateUpdateTargetsStub{item: &productdto.ProductResp{ID: "prod-new", ProjectID: "p1"}}
		h := &ProductHandle{svc: svc, targets: &productTargetsStub{}}
		form := url.Values{
			"projectId": {"p1"},
			"name":      {"新商品"},
		}
		req := httptest.NewRequest(http.MethodPost, "/api/product/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		productTargetsWriteEngine(h).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if svc.lastCreate == nil || svc.lastCreate.TargetSitesPresent != "" {
			t.Fatalf("expected empty TargetSitesPresent, got %+v", svc.lastCreate)
		}
	})
}

func TestProductLaunchStockAccess(t *testing.T) {
	for _, tc := range []struct {
		name      string
		ai, stock bool
		want      string
	}{
		{"库存只读，不使用向导", false, true, ""},
		{"向导无库存权限", true, false, "unknown"},
		{"向导和库存权限齐全", true, true, "ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
				switch method + " " + path {
				case "POST /api/product/update":
					return true
				case "POST /api/ai/chat":
					return tc.ai
				case "GET /api/inventory/stock/list":
					return tc.stock
				}
				return false
			}})
			t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
			p := productRowForRender()
			p.Variants[0].SKULines = []productdto.VariantSKULineResp{{SKUCode: "A", Qty: 1}}
			p.Variants[0].Available = 3
			s := &productPageReaderStub{product: p}
			rec := editorRequest(t, &ProductHandle{svc: s}, "/admin/products/edit?project=p1&product=p1")
			if rec.Code != 200 || s.checkedStock != (tc.ai && tc.stock) {
				t.Fatalf("响应 %d，查询库存 %t", rec.Code, s.checkedStock)
			}
			_, row, found := strings.Cut(rec.Body.String(), `data-launch-step="stock"`)
			if found != tc.ai {
				t.Fatalf("向导库存步骤存在 %t，期望 %t", found, tc.ai)
			}
			if found {
				tag, _, _ := strings.Cut(row, ">")
				if !strings.Contains(tag, `data-launch-state="`+tc.want+`"`) {
					t.Fatalf("库存状态不符 %q", tag)
				}
			}
		})
	}
}
