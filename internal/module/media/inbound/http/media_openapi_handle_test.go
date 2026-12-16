package mediahttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"testing"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type mediaOpenAPIStub struct {
	mediacontract.MediaService
	deleteCalls int
}

func (s *mediaOpenAPIStub) Detail(_ context.Context, req *mediadto.DetailReq) (*mediadto.AttachmentResp, error) {
	return &mediadto.AttachmentResp{ID: req.ID, FileName: "hero.webp"}, nil
}
func (s *mediaOpenAPIStub) References(_ context.Context, _ uint64) ([]mediadto.AttachmentRefResp, error) {
	return []mediadto.AttachmentRefResp{{Kind: "page", ID: "home"}}, nil
}
func (s *mediaOpenAPIStub) Delete(_ context.Context, _ *mediadto.DeleteReq) error {
	s.deleteCalls++
	return nil
}

func TestMediaOpenAPI_DryRunAndValidation(t *testing.T) {
	stub := &mediaOpenAPIStub{}
	r := web.New(nil)
	setupMediaOpenAPI(r.Group("/api/v1"), stub)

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

	t.Run("invalid id yields 400 with field detail", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/media/not-a-number", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d body=%s", rec.Code, rec.Body.String())
		}
	})
}
