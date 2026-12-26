package mediahttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type mediaOpenAPIStub struct {
	mediacontract.MediaService
	deleteCalls   int
	referencesErr error
}

func (s *mediaOpenAPIStub) Detail(_ context.Context, req *mediadto.DetailReq) (*mediadto.AttachmentResp, error) {
	return &mediadto.AttachmentResp{ID: req.ID, FileName: "hero.webp"}, nil
}
func (s *mediaOpenAPIStub) References(_ context.Context, _ uint64) ([]mediadto.AttachmentRefResp, error) {
	return []mediadto.AttachmentRefResp{{Kind: "page", ID: "home"}}, s.referencesErr
}
func (s *mediaOpenAPIStub) Delete(_ context.Context, _ *mediadto.DeleteReq) error {
	s.deleteCalls++
	return nil
}

func TestMediaOpenAPI_DryRunAndValidation(t *testing.T) {
	stub := &mediaOpenAPIStub{}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupMediaOpenAPI(r.Group("/api/v1").JSON(), stub)

	t.Run("dryRun delete includes reference warnings", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/media/42?dryRun=true", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || stub.deleteCalls != 0 {
			t.Fatalf("want 200 and 0 deletes, got code=%d calls=%d body=%s", rec.Code, stub.deleteCalls, rec.Body.String())
		}
		var env struct {
			Data response.DryRunResult `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if !env.Data.DryRun || len(env.Data.Warnings) == 0 {
			t.Fatalf("expected DryRun warning, got %+v", env.Data)
		}
	})

	t.Run("引用查询失败时不能给出成功预演", func(t *testing.T) {
		stub.referencesErr = errors.New("private database diagnostic")
		t.Cleanup(func() { stub.referencesErr = nil })
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/media/42?dryRun=true", nil))
		if rec.Code != 500 || stub.deleteCalls != 0 || strings.Contains(rec.Body.String(), "private") || strings.Contains(rec.Body.String(), "referenceCount") || !strings.Contains(rec.Body.String(), response.InternalKey) {
			t.Fatalf("HTTP %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid id yields 400 with field detail", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/media/not-a-number", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d body=%s", rec.Code, rec.Body.String())
		}
	})
}

type mediaTokenStub struct {
	identity mw.OpenAPIIdentity
}

func (m mediaTokenStub) VerifyToken(context.Context, string) (*mw.OpenAPIIdentity, error) {
	return &m.identity, nil
}
func (mediaTokenStub) RoutePerms(string, string) []string { return []string{"media:delete"} }

func TestMediaOpenAPIDeleteScope(t *testing.T) {
	for _, tc := range []struct {
		name, project, scope string
		status               int
	}{
		{"只读令牌", "", "media:list", 403},
		{"工程令牌不得删除共享附件", "project-a", "media:delete", 403},
		{"全局删除权限", "", "media:delete", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &mediaOpenAPIStub{}
			r := web.New(nil)
			pageview.InstallOnRouter(r)
			auth := mw.OpenAPIAuthMiddleware(mediaTokenStub{identity: mw.OpenAPIIdentity{UserID: 42, ProjectID: tc.project, Scopes: []string{tc.scope}}})
			setupMediaOpenAPI(r.Group("/api/v1", auth).JSON(), stub)
			req := httptest.NewRequest(http.MethodDelete, "/api/v1/media/9007199254740993", nil)
			req.Header.Set("Authorization", "Bearer test")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status || (tc.status == 200 && (stub.deleteCalls != 1 || !strings.Contains(rec.Body.String(), `"id":"9007199254740993"`))) || (tc.status != 200 && stub.deleteCalls != 0) {
				t.Fatalf("状态码 %d，删除次数 %d，响应 %s", rec.Code, stub.deleteCalls, rec.Body.String())
			}
		})
	}
}
