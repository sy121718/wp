package templates

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	app "go_wp/internal/templates"
)

func TestBrowserExtensionDownload(t *testing.T) {
	assets, err := app.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/static/download/go-wp-browser.zip", nil)
	reply := httptest.NewRecorder()
	http.StripPrefix("/static", http.FileServer(assets)).ServeHTTP(reply, req)
	if reply.Code != http.StatusOK {
		t.Fatal(reply.Code)
	}
	z, err := zip.NewReader(bytes.NewReader(reply.Body.Bytes()), int64(reply.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, entry := range z.File {
		if entry.Name != path.Base(entry.Name) || entry.Name == ".." || strings.Contains(entry.Name, "test") || got[entry.Name] {
			t.Fatal(entry.Name)
		}
		got[entry.Name] = true
		if entry.Name != "manifest.json" {
			continue
		}
		file, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Contains(raw, []byte(`"manifest_version": 3`)) {
			t.Fatalf("缺少有效清单 %v", err)
		}
		for _, forbidden := range []string{"<all_urls>", "host_permissions", "externally_connectable", "content_scripts", "cookies", "webRequest"} {
			if bytes.Contains(raw, []byte(forbidden)) {
				t.Fatal("清单包含未授权的权限或注入入口", forbidden)
			}
		}
	}
	for _, name := range []string{"manifest.json", "bridge.js", "worker.js", "popup.html", "target.js", "confirm.js", "measure.js", "render.js", "renderer.html"} {
		if !got[name] {
			t.Error("下载缺少文件", name)
		}
	}
}
