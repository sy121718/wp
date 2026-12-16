package orderhttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type orderOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v orderOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v orderOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

type orderOpenAPIStub struct {
	ordercontract.OrderService
	cancelCalls int
}

func (s *orderOpenAPIStub) GetOrder(_ context.Context, req *orderdto.GetOrderReq) (*orderdto.OrderDetailResp, error) {
	return &orderdto.OrderDetailResp{Head: &orderdto.OrderResp{ID: req.OrderID, ProjectID: "proj-1", OrderNo: "ORD-100", Status: "paid", Total: 2500}}, nil
}
func (s *orderOpenAPIStub) CancelOrder(_ context.Context, _ *orderdto.CancelOrderReq) (*orderdto.CancelOrderResp, error) {
	s.cancelCalls++
	return &orderdto.CancelOrderResp{}, nil
}

func TestOrderOpenAPI_DryRunAndScope(t *testing.T) {
	stub := &orderOpenAPIStub{}
	r := web.New(nil)
	setupOrderOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(orderOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	})), stub)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders/100/cancel?dryRun=true",
		strings.NewReader(`{"projectId":"proj-1","reason":"customer asked"}`))
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.cancelCalls != 0 {
		t.Fatalf("want 200 and 0 cancelCalls, got code=%d calls=%d body=%s", rec.Code, stub.cancelCalls, rec.Body.String())
	}
	var env struct {
		Data response.DryRunResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Data.DryRun {
		t.Fatalf("expected DryRunResult, err=%v body=%s", err, rec.Body.String())
	}

	denied := httptest.NewRequest(http.MethodGet, "/api/v1/orders/100?projectId=proj-other", nil)
	denied.Header.Set("Authorization", "Bearer tok")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", drec.Code)
	}
}
