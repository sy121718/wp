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
	r.POST("/import", h.ImportFile).JSON()
	r.POST("/export", h.ExportFile).Stream()
	req := httptest.NewRequest("POST", "/export", strings.NewReader(`{"format":"docx","text":"文档正文"}`))
	req.Header.Set("Content-Type", "application/json")
	out := httptest.NewRecorder()
	r.ServeHTTP(out, req)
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
		if (n == 1 && (rec.Code != 200 || !strings.Contains(rec.Body.String(), "文档正文"))) || (n == 2 && rec.Code != 400) {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
}
