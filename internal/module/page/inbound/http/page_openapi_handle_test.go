package pagehttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type pageOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v pageOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v pageOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

func TestPageOpenAPI_ValidationScopeAndDryRun(t *testing.T) {
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	h := &pageOpenAPIHandle{}
	g := r.Group("/api/v1/pages", mw.OpenAPIAuthMiddleware(pageOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	}))
	g.JSON().POST("", h.CreatePage).OpenAPI(web.APIMeta{Domain: "page"})
	g.JSON().POST("/{id}/publish", h.PublishPage).OpenAPI(web.APIMeta{Domain: "page"})
	g.JSON().POST("/{id}/nodes/insert", h.InsertNode).OpenAPI(web.APIMeta{Domain: "page"})

	t.Run("dryRun create and publish return preview", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/pages?dryRun=true",
			strings.NewReader(`{"projectId":"proj-1","kind":"custom","draftPath":"/about"}`))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		var env struct {
			Data response.DryRunResult `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Data.DryRun {
			t.Fatalf("expected DryRunResult, err=%v body=%s", err, rec.Body.String())
		}

		pubReq := httptest.NewRequest(http.MethodPost, "/api/v1/pages/p1/publish?dryRun=true",
			strings.NewReader(`{"projectId":"proj-1","allLangs":true}`))
		pubReq.Header.Set("Authorization", "Bearer tok")
		pubReq.Header.Set("Content-Type", "application/json")
		pubRec := httptest.NewRecorder()
		r.ServeHTTP(pubRec, pubReq)
		if pubRec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d body=%s", pubRec.Code, pubRec.Body.String())
		}
	})

	t.Run("cross project node insert denied with 403 and invalid params 400", func(t *testing.T) {
		denied := httptest.NewRequest(http.MethodPost, "/api/v1/pages/p1/nodes/insert",
			strings.NewReader(`{"projectId":"proj-2","expectedVersion":1,"node":{"type":"core.text"}}`))
		denied.Header.Set("Authorization", "Bearer tok")
		denied.Header.Set("Content-Type", "application/json")
		drec := httptest.NewRecorder()
		r.ServeHTTP(drec, denied)
		if drec.Code != http.StatusForbidden {
			t.Fatalf("want 403, got %d", drec.Code)
		}

		bad := httptest.NewRequest(http.MethodPost, "/api/v1/pages/p1/nodes/insert", strings.NewReader(`{}`))
		bad.Header.Set("Authorization", "Bearer tok")
		bad.Header.Set("Content-Type", "application/json")
		brec := httptest.NewRecorder()
		r.ServeHTTP(brec, bad)
		if brec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d body=%s", brec.Code, brec.Body.String())
		}
	})
}
