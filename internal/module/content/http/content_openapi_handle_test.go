package contenthttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type contentOpenAPIVerifier struct {
	id *mw.OpenAPIIdentity
}

func (v contentOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v contentOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

type contentOpenAPIStub struct {
	contentcontract.ContentService
	createCalls int
	deleteCalls int
}

func (s *contentOpenAPIStub) Get(_ context.Context, req *contentdto.GetReq) (*contentdto.ContentResp, error) {
	return &contentdto.ContentResp{ID: req.ID, EntityType: "article", Slug: "hello"}, nil
}
func (s *contentOpenAPIStub) Create(_ context.Context, req *contentdto.CreateReq) (*contentdto.ContentResp, error) {
	s.createCalls++
	return &contentdto.ContentResp{ID: "a1", EntityType: req.EntityType, Slug: req.Slug}, nil
}
func (s *contentOpenAPIStub) Delete(_ context.Context, _ *contentdto.DeleteReq) error {
	s.deleteCalls++
	return nil
}

func TestContentOpenAPI(t *testing.T) {
	projID := "11111111-1111-1111-1111-111111111111"
	otherID := "22222222-2222-2222-2222-222222222222"
	stub := &contentOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupContentOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(contentOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: projID, Scopes: []string{"*"}},
	})).JSON(), stub)

	t.Run("dryRun create and delete skip persistence", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/articles?dryRun=true",
			strings.NewReader(`{"projectId":"`+projID+`","slug":"test-post","data":{"title":"Hi"}}`))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || stub.createCalls != 0 {
			t.Fatalf("want 200 and 0 createCalls, got code=%d calls=%d body=%s", rec.Code, stub.createCalls, rec.Body.String())
		}

		dreq := httptest.NewRequest(http.MethodDelete, "/api/v1/articles/a1?dryRun=true&projectId="+projID, nil)
		dreq.Header.Set("Authorization", "Bearer tok")
		drec := httptest.NewRecorder()
		r.ServeHTTP(drec, dreq)
		if drec.Code != http.StatusOK || stub.deleteCalls != 0 {
			t.Fatalf("want 200 and 0 deleteCalls, got code=%d calls=%d body=%s", drec.Code, stub.deleteCalls, drec.Body.String())
		}
		var env struct {
			Data response.DryRunResult `json:"data"`
		}
		if err := json.Unmarshal(drec.Body.Bytes(), &env); err != nil || !env.Data.DryRun {
			t.Fatalf("expected DryRunResult, err=%v body=%s", err, drec.Body.String())
		}
	})

	t.Run("cross project denied and bad params report details", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/articles/a1?projectId="+otherID, nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("want 403, got %d", rec.Code)
		}

		bad := httptest.NewRequest(http.MethodPost, "/api/v1/articles", strings.NewReader(`{}`))
		bad.Header.Set("Authorization", "Bearer tok")
		bad.Header.Set("Content-Type", "application/json")
		brec := httptest.NewRecorder()
		r.ServeHTTP(brec, bad)
		if brec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d", brec.Code)
		}
	})
}
