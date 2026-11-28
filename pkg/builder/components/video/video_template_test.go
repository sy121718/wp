package video

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
)

type videoRenderCtx struct {
	Classes string
	NodeID  string
	V       View
}

func renderVideoTemplate(t *testing.T, v View) string {
	t.Helper()
	src, ok := core.OwnedTemplate("video")
	if !ok {
		t.Fatal("video 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"video.jet": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jet.NewSet(loader).GetTemplate("video.jet")
	if err != nil {
		t.Fatalf("解析 video 模板失败: %v", err)
	}
	var buf strings.Builder
	if err := tpl.Execute(&buf, nil, videoRenderCtx{Classes: "sky-c-v1", NodeID: "v1", V: v}); err != nil {
		t.Fatalf("渲染 video 模板失败: %v", err)
	}
	return buf.String()
}

func TestVideoEmbedIframeHardening(t *testing.T) {
	html := renderVideoTemplate(t, BuildView(&Props{URL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ"}))
	for _, want := range []string{
		"<iframe",
		`src="https://www.youtube.com/embed/dQw4w9WgXcQ"`,
		`referrerpolicy="strict-origin-when-cross-origin"`,
		`sandbox="allow-scripts allow-same-origin allow-presentation allow-popups"`,
		`title="视频"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("iframe 缺少 %q: %s", want, html)
		}
	}
	if strings.Contains(html, "allow-forms") || strings.Contains(html, "allow-top-navigation") {
		t.Fatalf("sandbox 不应给多余权限: %s", html)
	}
}

// Go 侧不再产出中文成品句：词库缺词时 Title 为空，模板的中文兜底接管；
// 有译文时输出译文。
func TestVideoEmbedTitleFallbackLivesInTemplate(t *testing.T) {
	missing := BuildView(&Props{URL: "https://youtu.be/dQw4w9WgXcQ"})
	missing.ApplyI18n(func(key, fallback string) string { return key })
	if missing.Title != "" {
		t.Fatalf("缺词时 Go 不应填入文案: %q", missing.Title)
	}
	if html := renderVideoTemplate(t, missing); !strings.Contains(html, `title="视频"`) {
		t.Fatalf("模板应提供中文兜底标题: %s", html)
	}

	translated := BuildView(&Props{URL: "https://youtu.be/dQw4w9WgXcQ"})
	translated.ApplyI18n(func(key, fallback string) string {
		if key == KeyTitle {
			return "Video"
		}
		return fallback
	})
	if translated.Title != "Video" {
		t.Fatalf("有译文时应使用译文: %q", translated.Title)
	}
	if html := renderVideoTemplate(t, translated); !strings.Contains(html, `title="Video"`) {
		t.Fatalf("模板应输出译文标题: %s", html)
	}
}

func TestVideoKeyTitleIsCompliant(t *testing.T) {
	if KeyTitle == "" || strings.Contains(KeyTitle, ".") || len(KeyTitle) > 15 {
		t.Fatalf("词条 key 必须 ≤15 字符且不含点: %q", KeyTitle)
	}
	for _, r := range KeyTitle {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			t.Fatalf("词条 key 只允许 ASCII 字母数字: %q", KeyTitle)
		}
	}
}

func TestVideoTemplateVideoElement(t *testing.T) {
	on := true
	html := renderVideoTemplate(t, BuildView(&Props{URL: "/storage/clip.mp4", Controls: &on, Autoplay: true, Loop: true}))
	for _, want := range []string{"<video", " controls", " autoplay", " muted", " loop", "playsinline", `preload="metadata"`, `<source src="/storage/clip.mp4">`} {
		if !strings.Contains(html, want) {
			t.Fatalf("video 元素缺少 %q: %s", want, html)
		}
	}
}
