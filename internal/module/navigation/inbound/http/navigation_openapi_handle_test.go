package navigationhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type navOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v navOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v navOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

type navOpenAPIStub struct {
	navigationcontract.NavigationService
	createCalls int
}

func (s *navOpenAPIStub) Create(_ context.Context, req *navigationdto.CreateReq) (*navigationdto.NavigationResp, error) {
	s.createCalls++
	return &navigationdto.NavigationResp{ID: "n1", ProjectID: req.ProjectID, Title: req.Title}, nil
}

func TestNavigationOpenAPI_DryRunAndScope(t *testing.T) {
	stub := &navOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupNavigationOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(navOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	})).JSON(), stub)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/navigations?dryRun=true",
		strings.NewReader(`{"projectId":"proj-1","title":"Blog","path":"/blog","kind":"header"}`))
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.createCalls != 0 {
		t.Fatalf("want 200 and 0 creates, got code=%d calls=%d body=%s", rec.Code, stub.createCalls, rec.Body.String())
	}

	denied := httptest.NewRequest(http.MethodGet, "/api/v1/navigations?projectId=proj-other", nil)
	denied.Header.Set("Authorization", "Bearer tok")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", drec.Code)
	}
}
