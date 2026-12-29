package pagehttp

import (
	"context"
	"errors"
	"fmt"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectcontract "go_wp/internal/module/project/contract"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type redirectCreateStub struct {
	createErr error
	listErr   error
	list      *pagedto.RedirectListResp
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
	if s.list != nil {
		return s.list, nil
	}
	return &pagedto.RedirectListResp{
		ProjectID: "p1", Projects: []pagedto.RedirectProjectOptionResp{{ID: "p1", Name: "官网"}},
	}, nil
}

func TestRedirectCreatePageSuccessRendersSharedSuccess(t *testing.T) {
	stub := &redirectCreateStub{}
	router := newPageErrEngine(t)
	router.POST("/admin/page-redirects/create", (&Handle{listRedirects: stub.ListRedirects, createRedirect: stub.CreateRedirect}).RedirectCreatePage)
	form := url.Values{"project": {"p1"}, "sourcePath": {"/old"}, "targetPath": {"/new"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/page-redirects/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.created != 1 {
		t.Fatalf("新建页写入失败：status=%d created=%d body=%s", rec.Code, stub.created, rec.Body.String())
	}
	if rec.Header().Get("X-UI-Action") != "1" {
		t.Errorf("成功响应应走统一 Action 出口，缺少 X-UI-Action: 1")
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"code":200`) {
		t.Errorf("成功响应应包含 code=200：%s", body)
	}
	if strings.Contains(body, `data-form-next`) {
		t.Errorf("去向已由发起页面提供，成功响应不应再携带导航链接：%s", body)
	}
}

func TestRedirectCreatePageFailureRendersError(t *testing.T) {
	stub := &redirectCreateStub{createErr: pageservice.ErrRedirectOccupied}
	router := newPageErrEngine(t)
	router.POST("/admin/page-redirects/create", (&Handle{listRedirects: stub.ListRedirects, createRedirect: stub.CreateRedirect}).RedirectCreatePage)
	form := url.Values{"project": {"p1"}, "sourcePath": {"/old"}, "targetPath": {"/new"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/page-redirects/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Header().Get("X-UI-Action") != "1" {
		t.Fatalf("业务失败应走统一 Action 出口：status=%d body=%s", rec.Code, body)
	}
	if rec.Code != http.StatusConflict || !strings.Contains(body, `"code":409`) {
		t.Fatalf("业务失败应返回错误状态与 JSON：%d %s", rec.Code, body)
	}
	if strings.Contains(body, "ErrRedirTaken") || strings.Contains(body, "admin.redirect.err") {
		t.Fatalf("错误响应泄漏内部 key：%s", body)
	}
}

func TestRedirectDrawerRejectsAmbiguousPath(t *testing.T) {
	stub := &redirectCreateStub{list: &pagedto.RedirectListResp{
		ProjectID: "p1",
		Sites:     []projectcontract.SiteResp{{ID: "a"}, {ID: "b"}},
		Items:     []pagedto.RedirectItemResp{{SiteID: "a", SourcePath: "/old"}, {SiteID: "b", SourcePath: "/old"}},
	}}
	router := newPageErrEngine(t)
	router.GET("/admin/page-redirects/form", (&Handle{listRedirects: stub.ListRedirects, createRedirect: stub.CreateRedirect}).RedirectFormDrawer).JSON()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/page-redirects/form?project=p1&path=/old", nil))
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("未拒绝双站同路径编辑请求，得到 %d %s", rec.Code, rec.Body.String())
	}
}

func TestRedirectCreatePreservesFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"目标不存在", pageservice.ErrRedirectNotFound, http.StatusNotFound},
		{"依赖不可用", pageservice.ErrRedirectUnavailable, http.StatusServiceUnavailable},
		{"内部失败", errors.New("private SQLSTATE 42P01"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := newPageErrEngine(t)
			router.POST("/admin/page-redirects/create", (&Handle{createRedirect: (&redirectCreateStub{createErr: tc.err}).CreateRedirect}).RedirectCreatePage)
			req := httptest.NewRequest(http.MethodPost, "/admin/page-redirects/create", strings.NewReader("project=p1&sourcePath=/old&targetPath=/next"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Body.String(), fmt.Sprintf(`"code":%d`, tc.status)) || strings.Contains(rec.Body.String(), "SQLSTATE") {
				t.Fatalf("写入失败应保留错误状态，实际 %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
