package projecthttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"testing"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type projectOpenAPIVerifier struct {
	id *mw.OpenAPIIdentity
}

func (v projectOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}

func (v projectOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

func TestProjectOpenAPI_ValidationAndScope(t *testing.T) {
	r := web.New(nil)
	setupProjectOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(projectOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "11111111-1111-1111-1111-111111111111", Scopes: []string{"*"}},
	})), nil)
	// Direct handle mount because setupProjectOpenAPI guards svc != nil.
	h := &projectOpenAPIHandle{}
	g := r.Group("/api/v1", mw.OpenAPIAuthMiddleware(projectOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "11111111-1111-1111-1111-111111111111", Scopes: []string{"*"}},
	}))
	g.GET("/projects/{id}", h.GetProject)
	g.GET("/themes/active", h.ActiveTheme)

	t.Run("cross project blocked with 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/22222222-2222-2222-2222-222222222222", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("want 403, got %d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing projectId yields field details", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/themes/active", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		var env struct {
			Data response.OpenAPIErrorData `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if len(env.Data.Details) == 0 {
			t.Fatalf("expected structured field details, got %+v", env.Data)
		}
	})
}
