package producthttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type productOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v productOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v productOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

type productOpenAPIStub struct {
	productcontract.ProductService
	applyCalls int
}

func (s *productOpenAPIStub) PreviewPricing(_ context.Context, req *productdto.PricingPreviewReq) (*productdto.PricingPreviewResp, error) {
	return &productdto.PricingPreviewResp{RuleType: req.RuleType, ProjectID: req.ProjectID, TargetCount: 5, ChangedCount: 3}, nil
}
func (s *productOpenAPIStub) ApplyPricing(_ context.Context, _ *productdto.PricingApplyReq) (*productdto.PricingApplyResp, error) {
	s.applyCalls++
	return &productdto.PricingApplyResp{}, nil
}

func TestProductOpenAPI_BulkPricingDryRunAndScope(t *testing.T) {
	stub := &productOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupProductOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(productOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	})).JSON(), stub)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/products/variants/bulk-price?dryRun=true",
		strings.NewReader(`{"projectId":"proj-1","ruleType":"percent"}`))
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.applyCalls != 0 {
		t.Fatalf("want 200 and 0 applyCalls, got code=%d calls=%d body=%s", rec.Code, stub.applyCalls, rec.Body.String())
	}
	var env struct {
		Data response.DryRunResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Data.DryRun || env.Data.WouldAffectCount != 3 {
		t.Fatalf("expected DryRunResult with WouldAffectCount=3, err=%v data=%+v", err, env.Data)
	}

	denied := httptest.NewRequest(http.MethodGet, "/api/v1/products?projectId=proj-2", nil)
	denied.Header.Set("Authorization", "Bearer tok")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", drec.Code)
	}
}

func (s *productOpenAPIStub) PriceBySKU(_ context.Context, req *productdto.PricingApplyReq, preview bool) (*productdto.SKUPriceResp, error) {
	s.applyCalls++
	return &productdto.SKUPriceResp{Changed: len(req.Prices)}, nil
}

func TestProductOpenAPIActingAsSKUPrice(t *testing.T) {
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	grant := func(path, code string) {
		t.Helper()
		if _, err := e.AddPolicy("32", path, "POST", code); err != nil {
			t.Fatal(err)
		}
	}
	grant("/api/ai/chat", "ai:chat")
	grant("/api/product/pricing/apply", "product:pricing_apply")
	stub := &productOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	auth := mw.OpenAPIAuthMiddleware(productOpenAPIVerifier{id: &mw.OpenAPIIdentity{
		UserID: 32, Kind: "acting_as", Scopes: []string{"*"}, Delegate: mw.AuthzTarget{Obj: "/api/ai/chat", Act: "POST"},
	}})
	setupProductOpenAPI(r.Group("/api/v1", auth, mw.CasbinMiddleware()).JSON(), stub)
	check := func(status, calls int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/products/variants/bulk-price?dryRun=true", strings.NewReader(`{"projectId":"proj-1","prices":[{"sku":"A","expected":"12.00","price":"13.00"}]}`))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status || stub.applyCalls != calls {
			t.Fatalf("按 SKU 调价授权错误，状态 %d 调用 %d 响应 %s", rec.Code, stub.applyCalls, rec.Body.String())
		}
	}
	check(403, 0)
	grant("/api/product/update", "product:update")
	check(200, 1)
	if _, err := e.RemovePolicy("32", "/api/product/update", "POST", "product:update"); err != nil {
		t.Fatal(err)
	}
	check(403, 1)
}
