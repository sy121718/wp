package producthttp

import (
	"context"
	"errors"
	productservice "go_wp/internal/module/product/service"
	pageview "go_wp/pkg/view"
	"go_wp/public/test/support/htmltest"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type pricingCatalogStub struct {
	*productservice.Service
	scopeErr         error
	historyErr       error
	requestedProject string
	historyReq       *productdto.ListPriceAdjustmentReq
	empty            bool
}

func (s *pricingCatalogStub) ResolveCatalogScope(_ context.Context, projectID string) (*productcontract.CatalogScope, error) {
	s.requestedProject = projectID
	if s.scopeErr != nil {
		return nil, s.scopeErr
	}
	if s.empty {
		return &productcontract.CatalogScope{}, nil
	}
	return &productcontract.CatalogScope{ProjectID: "p1", Projects: []projectdto.ProjectResp{{ID: "p1", Name: "定价工程"}}}, nil
}
func (s *pricingCatalogStub) ListPricingRuleTypes(context.Context) []*productdto.PricingRuleTypeResp {
	return []*productdto.PricingRuleTypeResp{{Type: "fixed_price"}}
}
func (s *pricingCatalogStub) ListPricingRoundingOptions(context.Context) []*productdto.PricingRoundingOptionResp {
	return []*productdto.PricingRoundingOptionResp{{Value: "none"}}
}
func (s *pricingCatalogStub) QueryCategories(context.Context, *productdto.CatalogTaxonomyReq) (*productdto.CategorySearchResp, error) {
	return &productdto.CategorySearchResp{}, nil
}

func (s *pricingCatalogStub) QueryBrands(context.Context, *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.BrandResp], error) {
	return &productdto.TaxonomyListResp[*productdto.BrandResp]{}, nil
}

func (s *pricingCatalogStub) QueryTags(context.Context, *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.TagResp], error) {
	return &productdto.TaxonomyListResp[*productdto.TagResp]{}, nil
}

func (s *pricingCatalogStub) ListPriceAdjustments(_ context.Context, req *productdto.ListPriceAdjustmentReq) ([]*productdto.PriceAdjustmentResp, error) {
	s.historyReq = req
	return []*productdto.PriceAdjustmentResp{}, s.historyErr
}

func pricingPageRequest(t *testing.T, h *ProductHandle, target string) *httptest.ResponseRecorder {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Group("").GET("/admin/product-pricing", h.ProductPricingPage)
	if err := engine.Group("/admin/product-pricing").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestProductPricingPageUsesBusinessObjectsAndHTMLWrites(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodPost && (path == "/api/product/pricing/preview" || path == "/api/product/pricing/apply")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	service := &pricingCatalogStub{}
	rec := pricingPageRequest(t, newProductTestHandle(service), "/admin/product-pricing?project=p1")
	if rec.Code != http.StatusOK {
		t.Fatalf("页面应成功：%d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	htmltest.PostForm(t, body, "/api/product/pricing/preview")
	for _, want := range []string{"</html>", "定价工具", "统一售价", "调价留痕", "data-write-status", "data-rule-param", "formaction=\"/api/product/pricing/apply\""} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q：%s", want, body)
		}
	}
	if strings.Contains(body, "action=\"/admin/product-pricing/preview\"") {
		t.Fatal("不能恢复页面POST预览")
	}
	if service.requestedProject != "p1" {
		t.Fatalf("定价页未使用工程范围：%+v", service.requestedProject)
	}
	if service.historyReq != nil {
		t.Fatal("定价页不再加载台账：调价留痕已是独立页")
	}
}

func pricingHistoryRequest(t *testing.T, h *ProductHandle, target string) *httptest.ResponseRecorder {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	pageview.InstallOnRouter(engine)
	engine.GET("/admin/product-pricing/history", h.ProductPricingHistoryPage)
	if err := engine.Group("/admin/product-pricing/history").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestProductPricingHistoryPageReadsScopedAdjustments(t *testing.T) {
	service := &pricingCatalogStub{}
	rec := pricingHistoryRequest(t, newProductTestHandle(service), "/admin/product-pricing/history?project=p1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "</html>") {
		t.Fatalf("台账页应完整渲染：%d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "调价留痕") {
		t.Error("台账页缺少标题")
	}
	if service.historyReq == nil || !service.historyReq.IncludeItems || service.historyReq.ProjectID != "p1" {
		t.Fatalf("台账查询未使用工程范围与批量明细：%+v", service.historyReq)
	}
}

func TestProductPricingPageDoesNotHideReadFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		service *pricingCatalogStub
	}{
		{"工程失败", &pricingCatalogStub{scopeErr: errors.New("private project db error")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := pricingPageRequest(t, newProductTestHandle(tc.service), "/admin/product-pricing?project=p1")
			assertProductHTMLFailure(t, "定价页工程失败", rec, http.StatusInternalServerError)
			if strings.Contains(rec.Body.String(), "private") {
				t.Fatal("错误泄漏数据库原文")
			}
		})
	}
	t.Run("台账读取失败", func(t *testing.T) {
		service := &pricingCatalogStub{historyErr: errors.New("private history db error")}
		rec := pricingHistoryRequest(t, newProductTestHandle(service), "/admin/product-pricing/history?project=p1")
		assertProductHTMLFailure(t, "定价台账失败", rec, http.StatusInternalServerError)
		if strings.Contains(rec.Body.String(), "private") {
			t.Fatal("错误泄漏数据库原文")
		}
	})
}

func TestProductPricingEmptyScopeDoesNotReadOtherProjects(t *testing.T) {
	service := &pricingCatalogStub{empty: true}
	rec := pricingPageRequest(t, newProductTestHandle(service), "/admin/product-pricing")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "</html>") {
		t.Fatalf("空工程目录应完整渲染：%d %s", rec.Code, rec.Body.String())
	}
	if service.historyReq != nil {
		t.Fatal("空工程不得调用可能兜底到其他工程的历史查询")
	}
}
