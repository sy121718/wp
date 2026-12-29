package seohttp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	seodto "go_wp/internal/module/seo/dto"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type seoOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v seoOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v seoOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

type sitemapSyncCall struct {
	projectID string
	rawURL    string
	siteIDs   []string
}

type stubSEOOpenAPIService struct {
	calls []sitemapSyncCall
}

func (s *stubSEOOpenAPIService) OpenAPIAudit(_ context.Context, _ string, _ int64) (*seodto.OpenAPIAuditResp, error) {
	return &seodto.OpenAPIAuditResp{}, nil
}

func (s *stubSEOOpenAPIService) SyncSitemap(_ context.Context, projectID, rawURL string, siteID ...string) error {
	copied := append([]string(nil), siteID...)
	s.calls = append(s.calls, sitemapSyncCall{projectID: projectID, rawURL: rawURL, siteIDs: copied})
	return nil
}

func TestSeoOpenAPI_DryRunAndScope(t *testing.T) {
	const (
		proj1 = "00000000-0000-4000-8000-000000000001"
		proj2 = "00000000-0000-4000-8000-000000000002"
		siteA = "11111111-1111-4111-8111-111111111111"
	)
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	h := &seoOpenAPIHandle{}
	g := r.Group("/api/v1/seo", mw.OpenAPIAuthMiddleware(seoOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: proj1, Scopes: []string{"*"}},
	}))
	g.JSON().POST("/sitemap/sync", h.SyncSitemap).OpenAPI(web.APIMeta{Domain: "seo"})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync?dryRun=true",
		strings.NewReader(fmt.Sprintf(`{"projectId":"%s","siteId":"%s","url":"https://example.com/sitemap.xml"}`, proj1, siteA)))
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
	diff, _ := env.Data.DiffPreview.(map[string]any)
	if got, _ := diff["siteId"].(string); got != siteA {
		t.Fatalf("dryRun diffPreview.siteId = %q, want %q (diff=%+v)", got, siteA, env.Data.DiffPreview)
	}

	missingSite := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync",
		strings.NewReader(fmt.Sprintf(`{"projectId":"%s","url":"https://example.com/sitemap.xml"}`, proj1)))
	missingSite.Header.Set("Authorization", "Bearer tok")
	missingSite.Header.Set("Content-Type", "application/json")
	mrec := httptest.NewRecorder()
	r.ServeHTTP(mrec, missingSite)
	if mrec.Code != http.StatusBadRequest {
		t.Fatalf("missing siteId: want 400, got %d body=%s", mrec.Code, mrec.Body.String())
	}

	badProject := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync",
		strings.NewReader(fmt.Sprintf(`{"projectId":"not-a-uuid","siteId":"%s","url":"https://example.com/sitemap.xml"}`, siteA)))
	badProject.Header.Set("Authorization", "Bearer tok")
	badProject.Header.Set("Content-Type", "application/json")
	prec := httptest.NewRecorder()
	r.ServeHTTP(prec, badProject)
	if prec.Code != http.StatusBadRequest {
		t.Fatalf("invalid projectId: want 400, got %d body=%s", prec.Code, prec.Body.String())
	}

	badSite := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync",
		strings.NewReader(fmt.Sprintf(`{"projectId":"%s","siteId":"not-a-uuid","url":"https://example.com/sitemap.xml"}`, proj1)))
	badSite.Header.Set("Authorization", "Bearer tok")
	badSite.Header.Set("Content-Type", "application/json")
	brec := httptest.NewRecorder()
	r.ServeHTTP(brec, badSite)
	if brec.Code != http.StatusBadRequest {
		t.Fatalf("invalid siteId: want 400, got %d body=%s", brec.Code, brec.Body.String())
	}

	denied := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync",
		strings.NewReader(fmt.Sprintf(`{"projectId":"%s","siteId":"%s","url":"https://example.com/sitemap.xml"}`, proj2, siteA)))
	denied.Header.Set("Authorization", "Bearer tok")
	denied.Header.Set("Content-Type", "application/json")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d body=%s", drec.Code, drec.Body.String())
	}
}

func TestSeoOpenAPI_SyncSitemapMultiSite(t *testing.T) {
	const (
		projectID = "00000000-0000-4000-8000-000000000001"
		siteA     = "11111111-1111-4111-8111-111111111111"
		siteB     = "22222222-2222-4222-8222-222222222222"
	)
	stub := &stubSEOOpenAPIService{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	h := &seoOpenAPIHandle{openAPIResearch: stub.OpenAPIResearch, openAPIAudit: stub.OpenAPIAudit, syncSitemap: stub.SyncSitemap}
	g := r.Group("/api/v1/seo", mw.OpenAPIAuthMiddleware(seoOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: projectID, Scopes: []string{"*"}},
	}))
	g.JSON().POST("/sitemap/sync", h.SyncSitemap).OpenAPI(web.APIMeta{Domain: "seo"})

	cases := []struct {
		siteID string
		url    string
	}{
		{siteA, "https://a.example.com/sitemap.xml"},
		{siteB, "https://b.example.com/sitemap.xml"},
	}
	for _, tc := range cases {
		body := fmt.Sprintf(`{"projectId":"%s","siteId":"%s","url":"%s"}`, projectID, tc.siteID, tc.url)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/seo/sitemap/sync", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("site %s sync failed: status=%d body=%s", tc.siteID, rec.Code, rec.Body.String())
		}
		var env struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("site %s decode resp failed: %v body=%s", tc.siteID, err, rec.Body.String())
		}
		if got, _ := env.Data["siteId"].(string); got != tc.siteID {
			t.Fatalf("resp siteId = %q, want %q", got, tc.siteID)
		}
		if synced, _ := env.Data["synced"].(bool); !synced {
			t.Fatalf("resp synced = %v, want true", env.Data["synced"])
		}
	}

	if len(stub.calls) != len(cases) {
		t.Fatalf("SyncSitemap call count = %d, want %d", len(stub.calls), len(cases))
	}
	for i, tc := range cases {
		call := stub.calls[i]
		if call.projectID != projectID || call.rawURL != tc.url {
			t.Fatalf("call[%d] = %+v, want project=%q url=%q", i, call, projectID, tc.url)
		}
		if len(call.siteIDs) != 1 || call.siteIDs[0] != tc.siteID {
			t.Fatalf("call[%d].siteIDs = %v, want [%s]", i, call.siteIDs, tc.siteID)
		}
	}
}

func (s *stubSEOOpenAPIService) OpenAPIResearch(_ context.Context, q *seodto.OpenAPIResearchQuery) (*seodto.OpenAPIResearchResp, error) {
	res := &seodto.OpenAPIResearchResp{ProjectID: q.ProjectID}
	if q.ID != nil {
		res.ID = *q.ID
	}
	return res, nil
}

func TestResearchOpenAPIDelegateRead(t *testing.T) {
	const project = "11111111-1111-4111-8111-111111111123"
	const other = "22222222-2222-4222-8222-222222222224"
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	change := func(ok bool, err error) {
		t.Helper()
		if err != nil || !ok {
			t.Fatalf("策略修改失败：%v", err)
		}
	}
	const role = "reader"
	change(enforcer.AddRoleForUser("51", role))
	change(enforcer.AddNamedGroupingPolicy("g2", role, "active"))
	change(enforcer.AddPolicy(role, "/admin/assist", "POST", "assist"))
	identity := &mw.OpenAPIIdentity{UserID: 51, ProjectID: project, Kind: "acting_as", Scopes: []string{"*"}, Delegate: mw.AuthzTarget{Obj: "/admin/assist", Act: "POST"}}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	api := r.Group("/api/v1", mw.OpenAPIAuthMiddleware(seoOpenAPIVerifier{id: identity})).JSON().Group("", mw.CasbinMiddleware())
	stub := &stubSEOOpenAPIService{}
	setupSeoOpenAPI(api, &seoOpenAPIHandle{openAPIResearch: stub.OpenAPIResearch, openAPIAudit: stub.OpenAPIAudit, syncSitemap: stub.SyncSitemap})
	request := func(query string, code int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/seo/research?projectId="+query, nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("query %s 状态=%d，期望 %d %s", query, rec.Code, code, rec.Body.String())
		}
		return rec.Body.String()
	}
	request(project, 403)
	change(enforcer.AddPolicy(role, "/admin/traffic/keywords", "GET", "read"))
	request(project, 200)
	if body := request(project+"&id=42", 200); !strings.Contains(body, `"id":42`) {
		t.Fatalf("未按指定批次读取：%s", body)
	}
	request(other, 403)
	request(project+"&id=0", 400)
	request(project+"&id=-1", 400)
	identity.Kind = "pat"
	request(project, 403)
}
