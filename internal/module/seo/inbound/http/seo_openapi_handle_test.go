package seohttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type seoOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v seoOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v seoOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

func TestSeoOpenAPI_DryRunAndScope(t *testing.T) {
	r := web.New(nil)
	h := &seoOpenAPIHandle{}
	g := r.Group("/api/v1/seo", mw.OpenAPIAuthMiddleware(seoOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	}))
	g.POST("/sitemap/sync", h.SyncSitemap)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync?dryRun=true",
		strings.NewReader(`{"projectId":"proj-1","url":"https://example.com/sitemap.xml"}`))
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

	denied := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync",
		strings.NewReader(`{"projectId":"proj-2","url":"https://example.com/sitemap.xml"}`))
	denied.Header.Set("Authorization", "Bearer tok")
	denied.Header.Set("Content-Type", "application/json")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", drec.Code)
	}
}
