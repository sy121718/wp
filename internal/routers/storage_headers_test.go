package routers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/web"
)

func TestStorageSecurityHeadersMiddleware(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "photo.png"), []byte{0x89, 0x50, 0x4E, 0x47}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.csv"), []byte("a,b\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "doc.pdf"), []byte("%PDF-1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "font.woff2"), []byte("wOF2"), 0o600); err != nil {
		t.Fatal(err)
	}

	r := web.New(nil)
	r.Group("/storage", storageSecurityHeadersMiddleware(), fontCORSHeadersMiddleware()).StaticFS("/", builtin.NoDirListFS(dir))

	req := func(p string) *httptest.ResponseRecorder {
		rq := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, rq)
		return rec
	}

	img := req("/storage/photo.png")
	if img.Code != http.StatusOK || img.Header().Get("X-Content-Type-Options") != "nosniff" || img.Header().Get("Content-Disposition") != "inline" {
		t.Fatalf("图片响应头不符: code=%d nosniff=%q disp=%q", img.Code, img.Header().Get("X-Content-Type-Options"), img.Header().Get("Content-Disposition"))
	}

	for _, p := range []string{"/storage/report.csv", "/storage/doc.pdf"} {
		rec := req(p)
		if rec.Code != http.StatusOK || rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Disposition") != "attachment" {
			t.Fatalf("%s 响应头不符: code=%d nosniff=%q disp=%q", p, rec.Code, rec.Header().Get("X-Content-Type-Options"), rec.Header().Get("Content-Disposition"))
		}
	}
	font := req("/storage/font.woff2")
	if font.Code != http.StatusOK || font.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("字体响应应带 Access-Control-Allow-Origin: *（sandbox 不透明源下 @font-face 需要 CORS）: code=%d acao=%q", font.Code, font.Header().Get("Access-Control-Allow-Origin"))
	}
	if img.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("非字体媒体不应被加跨源头: %q", img.Header().Get("Access-Control-Allow-Origin"))
	}
}
