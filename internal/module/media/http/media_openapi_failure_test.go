package mediahttp

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	mediacontract "go_wp/internal/module/media/contract"
	"go_wp/pkg/enums"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type noWriteMedia struct{ mediacontract.MediaService }

// 测试只允许在校验和预演路径返回，任何落库调用都会触发未装配的服务。
func TestOpenAPIMediaFieldHintsAndDryRun(t *testing.T) {
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	setupMediaOpenAPI(r.Group("/api/v1").JSON(), noWriteMedia{})
	for _, tc := range []struct {
		name, method, path string
		status             int
		fields             []string
	}{
		{"无效编号", "GET", "/api/v1/media/0", 400, []string{enums.ErrInvalidParams, `"hint":"invalid media id"`, `"field":"id"`, `"code":"invalid"`}},
		{"缺文件", "POST", "/api/v1/media/upload", 400, []string{enums.ErrInvalidParams, `"hint":"file is required"`, `"field":"file"`, `"code":"required"`}},
		{"上传预演", "POST", "/api/v1/media/upload?dryRun=true", 200, []string{`"dryRun":true`, `"sizeBytes":4`, `"fileName":"test.txt"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			w := multipart.NewWriter(&body)
			if tc.status == 200 {
				part, err := w.CreateFormFile("file", "test.txt")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = part.Write([]byte("test")); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(tc.method, tc.path, &body)
			req.Header.Set("Content-Type", w.FormDataContentType())
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("HTTP %d %s", rec.Code, rec.Body.String())
			}
			for _, part := range tc.fields {
				if !strings.Contains(rec.Body.String(), part) {
					t.Errorf("响应缺少 %q: %s", part, rec.Body.String())
				}
			}
		})
	}
}
