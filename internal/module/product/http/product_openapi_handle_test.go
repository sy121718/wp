package producthttp

import (
	"context"
	productservice "go_wp/internal/module/product/service"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/openapi"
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
	*productservice.Service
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
	})).JSON(), &productOpenAPIHandle{pricing: stub, draftCopy: stub.DraftCopy})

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
	setupProductOpenAPI(r.Group("/api/v1", auth, mw.CasbinMiddleware()).JSON(), &productOpenAPIHandle{pricing: stub, draftCopy: stub.DraftCopy})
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

func (s *productOpenAPIStub) DraftCopy(_ context.Context, q *productdto.DraftCopyReq, operator string, preview bool) (*openapi.Mutation, error) {
	s.applyCalls++
	return &openapi.Mutation{DryRun: preview, ID: q.ProductID, Summary: operator}, nil
}

func TestProductOpenAPIDraftCopy(t *testing.T) {
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	grant := func(path, method, code string) {
		t.Helper()
		if _, err := e.AddPolicy("32", path, method, code); err != nil {
			t.Fatal(err)
		}
	}
	const project = "df095735-4b1f-4b86-84fd-9e0fe702d9b9"
	const id = "ff38e60c-0fe5-48fc-a09b-a4b0e0cdb101"
	stub := &productOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	identity := &mw.OpenAPIIdentity{UserID: 32, Kind: "acting_as", ProjectID: project, Scopes: []string{"*"}, Delegate: mw.AuthzTarget{Obj: "/api/ai/chat", Act: "POST"}}
	auth := mw.OpenAPIAuthMiddleware(productOpenAPIVerifier{id: identity})
	setupProductOpenAPI(r.Group("/api/v1", auth, mw.CasbinMiddleware()).JSON(), &productOpenAPIHandle{pricing: stub, draftCopy: stub.DraftCopy})
	check := func(fields string, want int) {
		t.Helper()
		raw := `{"projectId":"` + project + `","productId":"` + id + `","revision":"` + strings.Repeat("a", 64) + `",` + fields + `}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/products/draft-copy?dryRun=true", strings.NewReader(raw))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		calls := stub.applyCalls
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("文案接口应返回 %d，实际 %d %s", want, rec.Code, rec.Body.String())
		}
		if want == 200 {
			var envelope struct {
				Data openapi.Mutation `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil || !envelope.Data.DryRun || envelope.Data.ID != id || envelope.Data.Summary != "32" || stub.applyCalls != calls+1 {
				t.Fatalf("预演未保留身份、标识或预演语义 %v %s", err, rec.Body.String())
			}
		} else if stub.applyCalls != calls {
			t.Fatal("拒绝的请求意外调用了业务服务")
		}
	}
	const subtitle = `"subtitle":"轻便随身杯"`
	const seo = `"seoTitle":"随身杯","seoDescription":"轻便随行"`
	grant("/api/ai/chat", "POST", "ai:chat")
	grant("/api/product/update", "POST", "product:update")
	check(subtitle, 403)
	grant("/api/product/get", "GET", "product:get")
	check(subtitle, 200)
	check(seo, 200)
	for _, bad := range []string{subtitle + "," + seo, `"seoTitle":"缺少描述"`, `"subtitle":" "`, `"subtitle":"<img>"`, `"subtitle":"` + strings.Repeat("长", 201) + `"`} {
		check(bad, 400)
	}
	identity.ProjectID = id
	check(subtitle, 403)
	identity.ProjectID = project
	if _, err = e.RemovePolicy("32", "/api/product/update", "POST", "product:update"); err != nil {
		t.Fatal(err)
	}
	check(seo, 403)
}
