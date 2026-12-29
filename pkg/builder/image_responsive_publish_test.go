package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestPublishedImageArtDirection(t *testing.T) {
	set := crosscheckSet(t)
	probe := func(src string) []core.AssetVariant {
		switch src {
		case "https://cdn.test/d.jpg":
			return []core.AssetVariant{{URL: "https://cdn.test/d-sm.jpg", Width: 480, Height: 270, OriginalWidth: 1600, OriginalHeight: 900}}
		case "https://cdn.test/t.jpg":
			return []core.AssetVariant{{URL: "https://cdn.test/t-sm.jpg", Width: 640, Height: 480}}
		case "https://cdn.test/m.jpg":
			return []core.AssetVariant{{URL: "https://cdn.test/m-sm.jpg", Width: 300, Height: 600}}
		}
		return nil
	}
	for _, mode := range []CompileMode{CompileModePublish, CompileModePreview} {
		compile := func() *CompiledPage {
			return crosscheckCompile(t, set, []*core.Node{probeNode("picture", "core.image", `{"src":{"desktop":"https://cdn.test/d.jpg","tablet":"https://cdn.test/t.jpg","mobile":"https://cdn.test/m.jpg"},"advanced":{"width":"100%","maxWidth":"360px"},"clickAction":"lightbox","loading":"on"}`)}, WithCompileMode(mode), WithAssetProbe(probe))
		}
		page := compile()
		if again := compile(); again.HTML != page.HTML || again.CSS != page.CSS {
			t.Fatal("重复编译不一致")
		}
		normal, lightbox, ok := strings.Cut(page.HTML, "<dialog")
		if !ok || !strings.Contains(normal, `sizes="min(100vw, 360px)"`) || strings.Contains(normal, `height="0"`) || !strings.Contains(normal, `loading="lazy"`) {
			t.Fatalf("正文候选不正确: %s", normal)
		}
		for _, want := range []string{`width="300" height="600"`, `width="640" height="480"`, `width="1600" height="900"`} {
			if !strings.Contains(normal, want) {
				t.Fatalf("缺少 %q: %s", want, normal)
			}
		}
		if strings.Contains(lightbox, "360px") || strings.Count(lightbox, `sizes="90vw"`) != 3 || !strings.Contains(lightbox, `srcset="https://cdn.test/m-sm.jpg 300w"`) || strings.Contains(page.HTML, "d.jpg 1600w") || !strings.Contains(lightbox, `src="https://cdn.test/d.jpg"`) {
			t.Fatalf("灯箱误用小图: %s", lightbox)
		}
		if strings.Contains(page.CSS, "aspect-ratio: inherit") {
			t.Fatal("图片固有比例不应被空根比例覆盖")
		}
	}
}
