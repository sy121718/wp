package aihttp

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/web"
)

func TestWorkbenchDocumentHTTP(t *testing.T) {
	h := &aiWorkbenchHandle{svc: new(aiservice.Service)}
	r := web.New(nil)
	private := r.Group("", web.PrivateNoStore)
	private.POST("/import", h.ImportFile).JSON()
	private.POST("/export", h.ExportFile).Stream()
	req := httptest.NewRequest("POST", "/export", strings.NewReader(`{"format":"docx","text":"文档正文"}`))
	req.Header.Set("Content-Type", "application/json")
	out := httptest.NewRecorder()
	r.ServeHTTP(out, req)
	if got := out.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("导出缓存策略 %q", got)
	}
	if out.Code != 200 || !strings.HasPrefix(out.Body.String(), "PK") || !strings.Contains(out.Header().Get("Content-Disposition"), "report.docx") {
		t.Fatal(out.Code, out.Body.String())
	}
	for _, n := range []int{1, 2} {
		var upload bytes.Buffer
		form := multipart.NewWriter(&upload)
		for i := 0; i < n; i++ {
			f, err := form.CreateFormFile("file", "sample.docx")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.Copy(f, bytes.NewReader(out.Body.Bytes())); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req = httptest.NewRequest("POST", "/import", &upload)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
			t.Fatalf("导入 %d 个文件时缓存策略 %q", n, got)
		}
		if (n == 1 && (rec.Code != 200 || !strings.Contains(rec.Body.String(), "文档正文"))) || (n == 2 && rec.Code != 400) {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
}

func TestAIWorkbenchCachePolicyBeforeGuard(t *testing.T) {
	r := web.New(nil)
	setupAIPages(r, new(aiservice.Service), nil, nil, nil, nil, nil, nil, nil, nil)
	for _, tc := range []struct{ method, path, want string }{
		{"GET", "/ai/workbench/bootstrap", "private, no-store"},
		{"GET", "/ai/workbench/manage", "private, no-store"},
		{"GET", "/ai/workbench/capabilities", "private, no-store"},
		{"GET", "/ai/fab/history", "private, no-store"},
		{"POST", "/ai/workbench/search", "private, no-store"},
		{"POST", "/ai/workbench/file/import", "private, no-store"},
		{"POST", "/ai/workbench/file/export", "private, no-store"},
		{"GET", "/ai/workbench/export", "no-store"},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if got := rec.Header().Get("Cache-Control"); rec.Code != 401 || got != tc.want {
			t.Errorf("%s 未登录状态 %d 缓存策略 %q，应为 %q", tc.path, rec.Code, got, tc.want)
		}
	}
}
