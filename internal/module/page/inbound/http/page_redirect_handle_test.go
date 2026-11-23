package pagehttp

import (
	"context"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type redirectCreateStub struct {
	pagecontract.PageService
	createErr error
	listErr   error
	created   int
	listed    string
}

func (s *redirectCreateStub) CreateRedirect(_ context.Context, _ *pagedto.RedirectCreateReq) (*pagedto.RedirectItemResp, error) {
	s.created++
	return nil, s.createErr
}

func (s *redirectCreateStub) ListRedirects(_ context.Context, req *pagedto.RedirectListReq) (*pagedto.RedirectListResp, error) {
	s.listed = req.ProjectID
	if s.listErr != nil {
		return nil, s.listErr
	}
	return &pagedto.RedirectListResp{
		ProjectID: "p1", Projects: []pagedto.RedirectProjectOptionResp{{ID: "p1", Name: "官网"}},
	}, nil
}

func TestRedirectCreatePageSuccessRendersSharedSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &redirectCreateStub{}
	router := newPageErrEngine(t)
	router.POST("/admin/page-redirects/create", pageview.HTMLFragment, NewHandle(stub).RedirectCreatePage)
	form := url.Values{"project": {"p1"}, "sourcePath": {"/old"}, "targetPath": {"/new"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/page-redirects/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.created != 1 {
		t.Fatalf("新建页写入失败：status=%d created=%d body=%s", rec.Code, stub.created, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `role="status"`) {
		t.Errorf("成功响应应走共享成功出口：%s", body)
	}
	if strings.Contains(body, `data-form-next`) {
		t.Errorf("去向已由发起页面提供，成功片段不应再携带导航链接：%s", body)
	}
}

func TestRedirectCreatePageFailureRendersError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &redirectCreateStub{createErr: pageservice.ErrRedirectOccupied}
	router := newPageErrEngine(t)
	router.POST("/admin/page-redirects/create", pageview.HTMLFragment, NewHandle(stub).RedirectCreatePage)
	form := url.Values{"project": {"p1"}, "sourcePath": {"/old"}, "targetPath": {"/new"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/page-redirects/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code < http.StatusBadRequest || !strings.Contains(body, `data-ui-error`) {
		t.Fatalf("业务失败应渲染错误片段：status=%d body=%s", rec.Code, body)
	}
	if strings.Contains(body, "ErrRedirectOccupied") || strings.Contains(body, "admin.redirect.err") {
		t.Fatalf("错误片段泄漏内部 key：%s", body)
	}
}
