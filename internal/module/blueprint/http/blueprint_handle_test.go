package blueprinthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintenums "go_wp/internal/module/blueprint/enums"
	"go_wp/pkg/web"
)

type blueprintStubSvc struct {
	blueprintcontract.BlueprintService
	updateErr error
	getErr    error
	listErr   error
	createErr error
}

func (s *blueprintStubSvc) Update(context.Context, *blueprintdto.UpdateReq) (*blueprintdto.BlueprintResp, error) {
	return nil, s.updateErr
}
func (s *blueprintStubSvc) Get(context.Context, *blueprintdto.GetReq) (*blueprintdto.BlueprintResp, error) {
	return nil, s.getErr
}
func (s *blueprintStubSvc) List(context.Context, *blueprintdto.ListReq) ([]*blueprintdto.BlueprintResp, error) {
	return nil, s.listErr
}
func (s *blueprintStubSvc) Create(context.Context, *blueprintdto.CreateReq) (*blueprintdto.BlueprintResp, error) {
	return nil, s.createErr
}

func TestBlueprintHandlePreservesStatusCodes(t *testing.T) {
	svc := &blueprintStubSvc{
		updateErr: blueprintenums.DraftVersionConflict(),
		getErr:    blueprintenums.Err(blueprintenums.ErrNotFound),
		listErr:   errors.New("pq: secret db failure"),
		createErr: blueprintenums.Err(blueprintenums.ErrInvalidKind),
	}
	h := NewHandle(svc)
	r := web.New(nil)
	r.POST("/update", h.Update).JSON().OnSuccess(blueprintenums.MsgUpdateSuccess)
	r.GET("/get", h.Get).JSON().OnSuccess(blueprintenums.MsgDetailSuccess)
	r.GET("/list", h.List).JSON().OnSuccess(blueprintenums.MsgListSuccess)
	r.POST("/create", h.Create).JSON().OnSuccess(blueprintenums.MsgCreateSuccess)

	// 1. DraftVersionConflict -> 409
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(`{"id":"11111111-1111-1111-1111-111111111111","draftDocument":{}}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("DraftVersionConflict 应为 409，实际 %d body=%s", rec.Code, rec.Body.String())
	}

	// 2. ErrNotFound -> 404
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/get?id=11111111-1111-1111-1111-111111111111", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("ErrNotFound 应为 404，实际 %d body=%s", rec.Code, rec.Body.String())
	}

	// 3. 未标注状态码的 DB 错误 -> 500 且不泄漏原文
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/list", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("未知错误应为 500，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret db failure") {
		t.Fatalf("不应泄漏底层错误原文：%s", rec.Body.String())
	}

	svc.listErr = &http.MaxBytesError{Limit: 1}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/list", nil))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("请求体超限被覆盖：%d %s", rec.Code, rec.Body.String())
	}

	// 4. ErrInvalidKind -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(`{"name":"a","kind":"bad","draftDocument":{}}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ErrInvalidKind 应为 400，实际 %d body=%s", rec.Code, rec.Body.String())
	}
}
