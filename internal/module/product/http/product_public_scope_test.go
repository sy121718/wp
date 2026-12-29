package producthttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/web"
)

type spyPublicProductReaders struct {
	variantsCalled bool
	variantsReq    *productdto.PublicVariantsReq

	catalogCalled bool
	catalogReq    *productdto.PublicCatalogReq

	optionsCalled bool
	optionsReq    *productdto.PublicProductOptionsReq
	purchaseReq   *productdto.PurchaseOptionsReq
}

func (s *spyPublicProductReaders) PurchaseOptions(_ context.Context, req *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error) {
	cp := *req
	s.purchaseReq = &cp
	return &productdto.PurchaseOptionsResp{}, nil
}

func (s *spyPublicProductReaders) PublicVariants(_ context.Context, req *productdto.PublicVariantsReq) ([]productdto.PublicVariantResp, error) {
	s.variantsCalled = true
	cp := *req
	s.variantsReq = &cp
	return []productdto.PublicVariantResp{}, nil
}

func (s *spyPublicProductReaders) PublicCatalog(_ context.Context, req *productdto.PublicCatalogReq) (*productdto.PublicCatalogResp, error) {
	s.catalogCalled = true
	cp := *req
	s.catalogReq = &cp
	return &productdto.PublicCatalogResp{Items: []productdto.PublicCatalogItemResp{}}, nil
}

func (s *spyPublicProductReaders) PublicProductOptions(_ context.Context, req *productdto.PublicProductOptionsReq) (*productdto.PublicProductOptionsResp, error) {
	s.optionsCalled = true
	cp := *req
	s.optionsReq = &cp
	return &productdto.PublicProductOptionsResp{}, nil
}

func newPublicScopeTestEngine(spy *spyPublicProductReaders, withScope bool, trustedProjectID, trustedSiteID string) *web.Router {
	engine := web.New(nil)
	mw := func(c *web.Ctx) {
		if withScope {
			c.Set(builtin.SiteProjectIDKey, trustedProjectID)
			c.Set(builtin.SiteIDKey, trustedSiteID)
		}
		c.Next()
	}
	h := NewProductPublicHandle(spy, spy, spy)
	g := engine.Group("", mw).Scene("product").JSON()
	g.GET("/api/site/product/catalog", h.List)
	g.GET("/api/site/product/variants", h.Variants)
	g.GET("/api/site/product/options", h.Get)
	g.GET("/api/site/product/purchase-options", h.PurchaseOptions)
	return engine
}

func TestProductPublicScopeCatalogOverridesTrustedSiteScope(t *testing.T) {
	trustedProject := uuid.NewString()
	trustedSite := uuid.NewString()
	forgedProject := uuid.NewString()
	forgedSite := uuid.NewString()

	spy := &spyPublicProductReaders{}
	engine := newPublicScopeTestEngine(spy, true, trustedProject, trustedSite)

	q := url.Values{"projectId": {forgedProject}, "siteId": {forgedSite}}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/site/product/catalog?"+q.Encode(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if !spy.catalogCalled {
		t.Fatal("期望调用 PublicCatalog")
	}
	if spy.catalogReq.ProjectID != trustedProject || spy.catalogReq.SiteID != trustedSite {
		t.Fatalf("未强制覆盖可信站点上下文: got project=%s site=%s, want project=%s site=%s",
			spy.catalogReq.ProjectID, spy.catalogReq.SiteID, trustedProject, trustedSite)
	}
}

func TestProductPublicScopeCatalogRejectsMissingOrInvalidSiteID(t *testing.T) {
	projectID := uuid.NewString()
	validSiteID := uuid.NewString()

	cases := []struct {
		name             string
		withScope        bool
		trustedProjectID string
		trustedSiteID    string
		querySiteID      string
	}{
		{name: "no scope and no siteId", withScope: false, querySiteID: ""},
		{name: "no scope and invalid siteId", withScope: false, querySiteID: "not-a-uuid"},
		{name: "trusted invalid siteId does not fall back to query", withScope: true, trustedProjectID: projectID, trustedSiteID: "bad-site", querySiteID: validSiteID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spy := &spyPublicProductReaders{}
			engine := newPublicScopeTestEngine(spy, tc.withScope, tc.trustedProjectID, tc.trustedSiteID)
			q := url.Values{"projectId": {projectID}}
			if tc.querySiteID != "" {
				q.Set("siteId", tc.querySiteID)
			}
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/site/product/catalog?"+q.Encode(), nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("期望 404，实际 %d body=%s", rec.Code, rec.Body.String())
			}
			if spy.catalogCalled {
				t.Fatal("缺少合法 SiteID 时不得扩大并调用 PublicCatalog")
			}
		})
	}
}

func TestProductPublicScopeRejectsClientOnlyIdentifiers(t *testing.T) {
	for _, kind := range []string{"catalog", "variants", "options", "purchase-options"} {
		spy := &spyPublicProductReaders{}
		engine := newPublicScopeTestEngine(spy, false, "", "")
		q := url.Values{"projectId": {uuid.NewString()}, "siteId": {uuid.NewString()}, "variantIds": {uuid.NewString()}, "productId": {uuid.NewString()}}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/site/product/"+kind+"?"+q.Encode(), nil))
		if rec.Code != http.StatusNotFound || spy.catalogCalled || spy.variantsCalled || spy.optionsCalled || spy.purchaseReq != nil {
			t.Errorf("无站点上下文不应查商品 %s：%d %s", kind, rec.Code, rec.Body.String())
		}
	}
}

func TestProductPublicScopeVariantsAndOptionsOverrideProjectID(t *testing.T) {
	trustedProject := uuid.NewString()
	trustedSite := uuid.NewString()
	forgedProject := uuid.NewString()
	variantID := uuid.NewString()
	productID := uuid.NewString()

	spy := &spyPublicProductReaders{}
	engine := newPublicScopeTestEngine(spy, true, trustedProject, trustedSite)

	vq := url.Values{"projectId": {forgedProject}, "variantIds": {variantID}}
	vRec := httptest.NewRecorder()
	engine.ServeHTTP(vRec, httptest.NewRequest(http.MethodGet, "/api/site/product/variants?"+vq.Encode(), nil))
	if vRec.Code != http.StatusOK {
		t.Fatalf("Variants 期望 200，实际 %d body=%s", vRec.Code, vRec.Body.String())
	}
	if !spy.variantsCalled || spy.variantsReq.ProjectID != trustedProject || spy.variantsReq.SiteID != trustedSite {
		t.Fatalf("Variants 未覆盖可信 ProjectID/SiteID: called=%v req=%+v", spy.variantsCalled, spy.variantsReq)
	}

	oq := url.Values{"projectId": {forgedProject}, "productId": {productID}}
	oRec := httptest.NewRecorder()
	engine.ServeHTTP(oRec, httptest.NewRequest(http.MethodGet, "/api/site/product/options?"+oq.Encode(), nil))
	if oRec.Code != http.StatusOK {
		t.Fatalf("Options 期望 200，实际 %d body=%s", oRec.Code, oRec.Body.String())
	}
	if !spy.optionsCalled || spy.optionsReq.ProjectID != trustedProject || spy.optionsReq.SiteID != trustedSite {
		t.Fatalf("Options 未覆盖可信 ProjectID/SiteID: called=%v req=%+v", spy.optionsCalled, spy.optionsReq)
	}

	oq.Set("siteId", uuid.NewString())
	pRec := httptest.NewRecorder()
	engine.ServeHTTP(pRec, httptest.NewRequest(http.MethodGet, "/api/site/product/purchase-options?"+oq.Encode(), nil))
	if pRec.Code != http.StatusOK || spy.purchaseReq == nil || spy.purchaseReq.ProjectID != trustedProject || spy.purchaseReq.SiteID != trustedSite || spy.purchaseReq.ProductID != productID {
		t.Fatalf("购买选项未使用可信工程、站点或请求商品，状态 %d，请求 %+v", pRec.Code, spy.purchaseReq)
	}
}
