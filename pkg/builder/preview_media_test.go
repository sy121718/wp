package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestPreviewUploadURL(t *testing.T) {
	for raw, want := range map[string]string{
		"http://127.0.0.1:8080/storage/32-e51f4c.jpg":                          "/storage/32-e51f4c.jpg",
		"https://LOCALHOST:9999/storage/2026/photo%20a.webp?e=abc%26def&n=1#x": "/storage/2026/photo%20a.webp?e=abc%26def&n=1#x",
		"http://[::1]:8080/storage/a.svg#icon":                                 "/storage/a.svg#icon",
	} {
		if got := previewUploadURL(raw); got != want {
			t.Errorf("%s 归一为 %q，期望 %q", raw, got, want)
		}
	}
	for _, raw := range []string{
		"/storage/a.jpg", "//localhost/storage/a.jpg", "ftp://localhost/storage/a.jpg",
		"https://example.org/storage/a.jpg", "https://127.0.0.1.example.org/storage/a.jpg",
		"https://localhost.evil.test/storage/a.jpg", "http://192.168.0.1/storage/a.jpg",
		"http://example.org@localhost/storage/a.jpg", "http://localhost@evil.test/storage/a.jpg",
		"http://localhost/storage/", "http://localhost/other/storage/a.jpg", "http://localhost/assets/?file=/storage/a.jpg",
		"http://localhost/storage/../admin", "http://localhost/storage/./foo", "http://localhost/storage/%2e%2E/admin",
		"http://localhost/storage/%252e%252e/admin", "http://localhost/storage/a%2Fb", "http://localhost/storage/a%5cb",
		"http://localhost/storage/%00x.jpg", "http://localhost/storage//a.jpg", "http://localhost/storage/%zz",
	} {
		if got := previewUploadURL(raw); got != raw {
			t.Errorf("不应将 %q 归一为 %q", raw, got)
		}
	}
}

func TestPreviewMediaOnlyRewritesMediaAttributes(t *testing.T) {
	const local = "http://127.0.0.1:8080/storage/a.png"
	const unchanged = `<a href="` + local + `">` + local + `</a><script src="` + local + `"></script><script>const fragment='<img src="` + local + `">'</script><iframe src="` + local + `"></iframe><img src="https://cdn.test/storage/a.png">`
	markup := unchanged + `<picture><source srcset="` + local + `?v=1,2 320w, https://cdn.test/storage/b.png 600w, ` + local + `?q=90&amp;n=2 2x"><img src="` + local + `" alt="` + local + `"></picture><video poster="` + local + `"></video>`
	got := previewMediaMarkup(markup)
	if !strings.HasPrefix(got, unchanged) || !strings.Contains(got, `src="/storage/a.png" alt="`+local+`"`) ||
		!strings.Contains(got, `srcset="/storage/a.png?v=1,2 320w, https://cdn.test/storage/b.png 600w, /storage/a.png?q=90&amp;n=2 2x"`) ||
		!strings.Contains(got, `poster="/storage/a.png"`) {
		t.Fatalf("媒体地址转换不符合预期: %s", got)
	}
	if previewMediaMarkup(got) != got {
		t.Fatal("同一份节点预览重复处理后内容变化")
	}
}

func TestPreviewMediaAcrossCanvasAndStandalone(t *testing.T) {
	set := crosscheckSet(t)
	nodes := []*core.Node{
		probeNode("product", "core.productList", `{"dataMode":"static","staticItems":[{"title":"商品","image":"http://127.0.0.1:8080/storage/p.jpg"}],"quickView":true}`),
		probeNode("post", "core.articleList", `{"dataMode":"static","staticItems":[{"title":"文章","featuredImage":"http://127.0.0.1:8080/storage/a.jpg"}]}`),
		probeNode("image", "core.image", `{"src":"http://127.0.0.1:8080/storage/b.jpg"}`),
	}
	for _, tc := range []struct {
		name  string
		mode  CompileMode
		extra []CompileOption
	}{
		{"画布", CompileModePreview, []CompileOption{WithCanvasSlotFrames()}},
		{"独立预览", CompileModePreview, []CompileOption{WithInteractivePreview()}},
		{"正式发布", CompileModePublish, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := append([]CompileOption{WithCompileMode(tc.mode), WithAssetProbe(func(raw string) []core.AssetVariant {
				return []core.AssetVariant{{URL: raw + "?w=240", Width: 240, Height: 180}}
			})}, tc.extra...)
			page := crosscheckCompile(t, set, nodes, opts...)
			origin := "http://127.0.0.1:8080"
			if tc.mode == CompileModePreview {
				if strings.Contains(page.HTML, origin) {
					t.Fatalf("预览仍含本机绝对地址: %s", page.HTML)
				}
				origin = ""
			}
			for _, want := range []string{`src="` + origin + `/storage/p.jpg"`, `src="` + origin + `/storage/a.jpg"`, `src="` + origin + `/storage/b.jpg"`, `data-quick-image="` + origin + `/storage/p.jpg"`, `srcset="` + origin + `/storage/p.jpg?w=240 240w"`} {
				if !strings.Contains(page.HTML, want) {
					t.Errorf("缺少媒体 %s: %s", want, page.HTML)
				}
			}
		})
	}
}
