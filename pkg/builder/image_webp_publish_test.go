package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestPublishedImageWebPWithLightboxAndPreview(t *testing.T) {
	set := crosscheckSet(t)
	const origin = "http://127.0.0.1:8080"
	probe := func(string) []core.AssetVariant {
		return []core.AssetVariant{
			{URL: origin + "/storage/s.jpg", Width: 320, Height: 180},
			{URL: origin + "/storage/l.jpg", Width: 960, Height: 540, WebPURL: origin + "/storage/l.webp"},
		}
	}
	for _, mode := range []CompileMode{CompileModePublish, CompileModePreview} {
		node := probeNode("photo", "core.image", `{"src":"http://127.0.0.1:8080/storage/photo.jpg","advanced":{"width":"100vw"},"clickAction":"lightbox"}`)
		opts := []CompileOption{WithCompileMode(mode), WithAssetProbe(probe)}
		base := origin
		if mode == CompileModePreview {
			opts = append(opts, WithCanvasSlotFrames())
			base = ""
		}
		html := crosscheckCompile(t, set, []*core.Node{node}, opts...).HTML
		normal, lightbox, ok := strings.Cut(html, "<dialog")
		if !ok || strings.Count(normal, "<picture") != 1 || strings.Count(normal, "</picture>") != 1 ||
			!strings.Contains(normal, `srcset="`+base+`/storage/l.webp">`) || !strings.Contains(normal, `</picture></a>`) ||
			strings.Contains(lightbox, "picture") || strings.Contains(lightbox, ".webp") {
			t.Fatalf("WebP 只应影响正文，且 picture 必须正确闭合 %s", html)
		}
		jpeg := `srcset="` + base + `/storage/s.jpg 320w, ` + base + `/storage/l.jpg 960w" sizes="`
		if !strings.Contains(normal, jpeg+`100vw"`) || !strings.Contains(lightbox, jpeg+`90vw"`) ||
			strings.Count(html, `src="`+base+`/storage/photo.jpg"`) != 2 {
			t.Fatalf("正文与灯箱的 JPEG 或预览路径异常 %s", html)
		}
	}
}
