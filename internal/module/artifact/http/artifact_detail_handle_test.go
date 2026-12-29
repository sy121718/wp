package artifacthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	artifactcontract "go_wp/internal/module/artifact/contract"
	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
	"go_wp/pkg/web"
)

type artifactDetailStub struct {
	artifactcontract.ArtifactService
	byIDFn   func(ctx context.Context, req *artifactdto.DetailByIDReq) (*artifactdto.ArtifactResp, error)
	detailFn func(ctx context.Context, req *artifactdto.DetailReq) (*artifactdto.ArtifactResp, error)
}

func (s *artifactDetailStub) DetailByID(ctx context.Context, req *artifactdto.DetailByIDReq) (*artifactdto.ArtifactResp, error) {
	return s.byIDFn(ctx, req)
}
func (s *artifactDetailStub) Detail(ctx context.Context, req *artifactdto.DetailReq) (*artifactdto.ArtifactResp, error) {
	return s.detailFn(ctx, req)
}

func TestArtifactDetailHandleErrorsAndValidation(t *testing.T) {
	stub := &artifactDetailStub{
		byIDFn: func(_ context.Context, req *artifactdto.DetailByIDReq) (*artifactdto.ArtifactResp, error) {
			if req.ID == "bad" {
				return nil, artifactenums.Err(artifactenums.ErrInvalidParam)
			}
			return nil, errors.New("pq: connection reset")
		},
		detailFn: func(_ context.Context, req *artifactdto.DetailReq) (*artifactdto.ArtifactResp, error) {
			return nil, artifactenums.Err(artifactenums.ErrInvalidParam)
		},
	}
	r := web.New(nil)
	r.GET("/api/artifact/detail", ArtifactDetail(stub)).JSON().OnSuccess(artifactenums.MsgArtifactFound)

	// 非法 id -> 400
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/artifact/detail?id=bad", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应返回 400，实际 %d body=%s", rec.Code, rec.Body.String())
	}

	// 非法 pageId -> 400
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/artifact/detail?pageId=bad&hash=h", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 pageId 应返回 400，实际 %d body=%s", rec.Code, rec.Body.String())
	}

	// 内部错误 -> 500 且绝不得误报 ErrArtifactMiss（产物不存在）
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/artifact/detail?id=11111111-1111-1111-1111-111111111111", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("内部错误应返回 500，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), artifactenums.ErrArtifactNotFound) || strings.Contains(rec.Body.String(), "connection reset") {
		t.Fatalf("500 不应误报产物不存在或泄漏底层原文：%s", rec.Body.String())
	}
}
