package blockhttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type blockOpenAPIVerifier struct{ id *mw.OpenAPIIdentity }

func (v blockOpenAPIVerifier) VerifyToken(_ context.Context, _ string) (*mw.OpenAPIIdentity, error) {
	return v.id, nil
}
func (v blockOpenAPIVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}

type blockOpenAPIStub struct {
	blockcontract.BlockService
	updateCalls int
}

func (s *blockOpenAPIStub) Detail(_ context.Context, req *blockdto.DetailReq) (*blockdto.BlockResp, error) {
	return &blockdto.BlockResp{ID: req.ID, ProjectID: req.ProjectID, Name: "Hero", Version: 2}, nil
}
func (s *blockOpenAPIStub) Update(_ context.Context, req *blockdto.UpdateReq) (*blockdto.BlockResp, error) {
	s.updateCalls++
	return &blockdto.BlockResp{ID: req.ID, Name: req.Name}, nil
}

func TestBlockOpenAPI_DryRunAndScope(t *testing.T) {
	stub := &blockOpenAPIStub{}
	r := web.New(nil)
	setupBlockOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(blockOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	})), stub)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/blocks/b1?dryRun=true",
		strings.NewReader(`{"name":"Hero Updated","expectedVersion":2}`))
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.updateCalls != 0 {
		t.Fatalf("want 200 and 0 updates, got code=%d calls=%d body=%s", rec.Code, stub.updateCalls, rec.Body.String())
	}
	var env struct {
		Data response.DryRunResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Data.DryRun {
		t.Fatalf("expected DryRunResult, err=%v body=%s", err, rec.Body.String())
	}

	denied := httptest.NewRequest(http.MethodGet, "/api/v1/blocks?projectId=proj-2", nil)
	denied.Header.Set("Authorization", "Bearer tok")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", drec.Code)
	}
}
