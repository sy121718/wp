package pagehttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type redirectListFailStub struct {
	pagecontract.PageService
	err error
}

func (s *redirectListFailStub) ListRedirects(_ context.Context, _ *pagedto.RedirectListReq) (*pagedto.RedirectListResp, error) {
	return nil, s.err
}

func TestRedirectPageLoadFailureReturnsJSON(t *testing.T) {
	rawErr := errors.New(`pq: relation "page_redirect" does not exist`)

	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(newPageErrTestRender(t))
	router.Scene(pageErrScene).JSON().GET("/api/page/redirect", NewHandle(&redirectListFailStub{err: rawErr}).RedirectPage)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/page/redirect?project=p1&lang=zh-CN", nil))
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("取数失败的状态码应为 500，得到 %d：%s", rec.Code, body)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("失败出口应为 JSON，得到 %q", ct)
	}
	for _, banned := range []string{"<!DOCTYPE", "</body>", "</html>"} {
		if strings.Contains(body, banned) {
			t.Errorf("失败出口不该渲染页壳（出现 %q）：%s", banned, body)
		}
	}
	if !strings.Contains(body, response.InternalFallback) {
		t.Errorf("失败响应应带归口文案：%s", body)
	}
	if strings.Contains(body, rawErr.Error()) {
		t.Errorf("内部错误原文漏进了响应：%s", body)
	}
}

type missingTranslationsFailure struct {
	pagecontract.PageService
}

func (missingTranslationsFailure) UntranslatedPageLangs(context.Context, string) ([]pagedto.TranslationMissResp, error) {
	return nil, errors.New("private SQLSTATE 42P01")
}

func TestTranslationMissesPagePreservesFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		h     *pagesAdminHandle
		query string
	}{
		{"工程列表", &pagesAdminHandle{projects: failingProjectList{err: errors.New("private SQLSTATE 42P01")}}, ""},
		{"缺译列表", &pagesAdminHandle{pages: missingTranslationsFailure{}}, "?project=p1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := newPageErrEngine(t)
			router.GET("/admin/page-translation-misses", tc.h.TranslationMissesPage).Page("admin/page/page_translation_misses.html")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/page-translation-misses"+tc.query, nil))
			body := rec.Body.String()
			if rec.Code != http.StatusInternalServerError || !strings.Contains(body, "</html>") || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "请先选择站点工程") || strings.Contains(body, "没有缺译的页面") {
				t.Fatalf("缺译报告读取失败应返回脱敏 500，实际 %d %s", rec.Code, body)
			}
		})
	}
}
