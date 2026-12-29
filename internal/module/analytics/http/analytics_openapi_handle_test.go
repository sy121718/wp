package analyticshttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type analyticsOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v analyticsOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v analyticsOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

type analyticsOpenAPIStub struct {
	analyticscontract.AnalyticsService
	lastProjectID string
}

func (s *analyticsOpenAPIStub) Summary(_ context.Context, req *analyticsdto.SummaryReq) (*analyticsdto.SummaryResp, error) {
	s.lastProjectID = req.ProjectID
	return &analyticsdto.SummaryResp{}, nil
}

func TestAnalyticsOpenAPI_Scope(t *testing.T) {
	stub := &analyticsOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupAnalyticsOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(analyticsOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	})).JSON(), stub)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/summary", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.lastProjectID != "proj-1" {
		t.Fatalf("want scoped default proj-1, got code=%d proj=%q body=%s", rec.Code, stub.lastProjectID, rec.Body.String())
	}

	denied := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/summary?projectId=proj-2", nil)
	denied.Header.Set("Authorization", "Bearer tok")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", drec.Code)
	}
}
