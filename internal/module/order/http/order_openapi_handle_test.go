package orderhttp

import (
	"context"
	orderservice "go_wp/internal/module/order/service"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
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
	*orderservice.Service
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
	pageview.InstallOnRouter(r)
	setupOrderOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(orderOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	})).JSON(), newOrderTestHandle(stub))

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

type returnApprovalStub struct {
	*orderservice.Service
	approved, rejected int
}

func (s *returnApprovalStub) GetReturn(context.Context, uint64) (*orderdto.ReturnDetailResp, error) {
	return returnStatusSampleDetail("requested", "paid"), nil
}
func (s *returnApprovalStub) ApproveReturn(context.Context, *orderdto.ReturnReviewReq) (*orderdto.ReturnResp, error) {
	s.approved++
	return &orderdto.ReturnResp{}, nil
}
func (s *returnApprovalStub) RejectReturn(context.Context, *orderdto.ReturnReviewReq) (*orderdto.ReturnResp, error) {
	s.rejected++
	return &orderdto.ReturnResp{}, nil
}

func TestOrderOpenAPIAutoReceiveRequiresReceivePermission(t *testing.T) {
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	grant := func(ok bool, err error) {
		t.Helper()
		if !ok || err != nil {
			t.Fatalf("授权失败 %v", err)
		}
	}
	grant(enforcer.AddRoleForUser("51", "reviewer"))
	grant(enforcer.AddNamedGroupingPolicy("g2", "reviewer", "active"))
	grant(enforcer.AddPolicy("reviewer", "/api/v1/aftersales/{id}/resolve", "POST", "order:resolve"))
	grant(enforcer.AddPolicy("warehouse", returnReceivePath, "POST", "order:return_receive"))
	grant(enforcer.AddNamedGroupingPolicy("g2", "warehouse", "active"))
	identity := &mw.OpenAPIIdentity{UserID: 51, Scopes: []string{"*"}}
	stub := &returnApprovalStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupOrderOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(orderOpenAPIVerifier{id: identity}), mw.CasbinMiddleware()).JSON(), newOrderTestHandle(stub))
	call := func(body string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/aftersales/7/resolve", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s 状态 %d，预期 %d，%s", body, rec.Code, want, rec.Body.String())
		}
	}
	const auto = `{"action":"approve","autoReceive":true}`
	call(`{"action":"approve"}`, http.StatusOK)
	call(`{"action":"reject","autoReceive":true,"remark":"拒绝"}`, http.StatusOK)
	call(auto, http.StatusForbidden)
	grant(enforcer.AddRoleForUser("51", "warehouse"))
	identity.Scopes = []string{"order:resolve"}
	call(auto, http.StatusForbidden)
	identity.Scopes = []string{"order:resolve", "order:return_receive"}
	call(auto, http.StatusOK)
	if stub.approved != 2 || stub.rejected != 1 {
		t.Fatalf("意外执行批准 %d 次，拒绝 %d 次", stub.approved, stub.rejected)
	}
}
