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
	pageview "go_wp/pkg/view"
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
	detailFn    func(ctx context.Context, req *blockdto.DetailReq) (*blockdto.BlockResp, error)
}

func (s *blockOpenAPIStub) Detail(ctx context.Context, req *blockdto.DetailReq) (*blockdto.BlockResp, error) {
	if s.detailFn != nil {
		return s.detailFn(ctx, req)
	}
	return &blockdto.BlockResp{ID: req.ID, ProjectID: req.ProjectID, Name: "Hero", Version: 2}, nil
}
func (s *blockOpenAPIStub) Update(_ context.Context, req *blockdto.UpdateReq) (*blockdto.BlockResp, error) {
	s.updateCalls++
	return &blockdto.BlockResp{ID: req.ID, Name: req.Name}, nil
}

func TestBlockOpenAPI_DryRunAndScope(t *testing.T) {
	stub := &blockOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupBlockOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(blockOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "proj-1", Scopes: []string{"*"}},
	})).JSON(), stub)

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

	stub.detailFn = func(_ context.Context, req *blockdto.DetailReq) (*blockdto.BlockResp, error) {
		if req.ProjectID != "proj-1" {
			t.Errorf("请求未收窄 %q", req.ProjectID)
		}
		return &blockdto.BlockResp{ID: req.ID, ProjectID: "proj-2", Version: 2}, nil
	}
	patch := httptest.NewRequest(http.MethodPatch, "/api/v1/blocks/b1", strings.NewReader(`{"name":"Hero Updated","expectedVersion":2}`))
	patch.Header.Set("Authorization", "Bearer tok")
	patch.Header.Set("Content-Type", "application/json")
	rejected := httptest.NewRecorder()
	r.ServeHTTP(rejected, patch)
	if rejected.Code != 403 || stub.updateCalls != 0 || !strings.Contains(rejected.Body.String(), `"errorKey"`) {
		t.Fatalf("跨工程写入未拒绝：%d %s", rejected.Code, rejected.Body.String())
	}

	denied := httptest.NewRequest(http.MethodGet, "/api/v1/blocks?projectId=proj-2", nil)
	denied.Header.Set("Authorization", "Bearer tok")
	drec := httptest.NewRecorder()
	r.ServeHTTP(drec, denied)
	if drec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", drec.Code)
	}
}

func TestBlockOpenAPI_NonScopedProjectAndDryRunValidation(t *testing.T) {
	var seenDetailProject string
	stub := &blockOpenAPIStub{
		detailFn: func(_ context.Context, req *blockdto.DetailReq) (*blockdto.BlockResp, error) {
			seenDetailProject = req.ProjectID
			if req.ID == "missing" || (req.ProjectID != "" && req.ProjectID != "proj-owner") {
				return nil, blockcontract.ErrNotFound
			}
			return &blockdto.BlockResp{ID: req.ID, ProjectID: "proj-owner", Name: "Hero", Version: 3}, nil
		},
	}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupBlockOpenAPI(r.Group("/api/v1", mw.OpenAPIAuthMiddleware(blockOpenAPIVerifier{
		id: &mw.OpenAPIIdentity{UserID: 1, ProjectID: "", Scopes: []string{"*"}},
	})).JSON(), stub)

	doPatch := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// 非工程限定令牌传入错误 projectId 必须按归属拒绝，不能直接透传 Update。
	rec := doPatch("/api/v1/blocks/b1", `{"projectId":"proj-other","name":"Hack","expectedVersion":3}`)
	if rec.Code != http.StatusNotFound || stub.updateCalls != 0 || seenDetailProject != "proj-other" {
		t.Fatalf("want 404/0 updates with project check, got code=%d calls=%d seen=%q body=%s",
			rec.Code, stub.updateCalls, seenDetailProject, rec.Body.String())
	}

	// dryRun 块不存在必须返回 404。
	rec = doPatch("/api/v1/blocks/missing?dryRun=true", `{"name":"X","expectedVersion":3}`)
	if rec.Code != http.StatusNotFound || stub.updateCalls != 0 {
		t.Fatalf("dryRun missing want 404, got code=%d body=%s", rec.Code, rec.Body.String())
	}

	// dryRun 乐观锁版本不一致必须返回 409。
	rec = doPatch("/api/v1/blocks/b1?dryRun=true", `{"projectId":"proj-owner","name":"X","expectedVersion":2}`)
	if rec.Code != http.StatusConflict || stub.updateCalls != 0 {
		t.Fatalf("dryRun version mismatch want 409, got code=%d body=%s", rec.Code, rec.Body.String())
	}

	// dryRun 归属与版本都匹配时返回 200 且不写库。
	rec = doPatch("/api/v1/blocks/b1?dryRun=true", `{"projectId":"proj-owner","name":"X","expectedVersion":3}`)
	if rec.Code != http.StatusOK || stub.updateCalls != 0 {
		t.Fatalf("dryRun valid want 200, got code=%d body=%s", rec.Code, rec.Body.String())
	}
}
