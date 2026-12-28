package audio

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAudioValidateAndBuildView(t *testing.T) {
	c := &Component{}
	if c.Type() != Type {
		t.Fatalf("expected type %s, got %s", Type, c.Type())
	}

	// 默认演示态（无 src）合法且输出黑胶变体
	v := BuildView(&Props{})
	if v.Title != "Midnight Radio" || !v.IsVinyl || v.HasSrc {
		t.Fatalf("unexpected default view: %+v", v)
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-audio-player" {
		t.Fatalf("unexpected features: %v", attrs)
	}

	// 合法 bar 变体与安全音频 URL
	node := &core.Node{
		ID:    "au-1",
		Type:  Type,
		Props: []byte(`{"title":"夏日电台","subtitle":"Lo-Fi","src":"https://media.example.test/summer.mp3","variant":"bar","loop":true}`),
	}
	if err := c.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("unexpected validate error: %v", err)
	}

	// 非法 URL 必须拦截
	badNode := &core.Node{
		ID:    "au-2",
		Type:  Type,
		Props: []byte(`{"src":"javascript:alert(1)"}`),
	}
	if err := c.Validate(badNode, map[string]bool{}); err == nil {
		t.Fatalf("expected error for unsafe audio src")
	}

	// 编译 CSS 包含黑胶旋转关键帧与高亮阴影变量
	b := core.NewCSSBuckets()
	CompileCSS("au-1", &Props{Variant: "vinyl", AccentColor: "#ff5c8a", ActiveShadowColor: "#14b5c7"}, b)
	css := b.LayeredCSS()
	for _, want := range []string{"#ff5c8a", "#14b5c7", "sky-au-spin", "sky-au-bar"} {
		if !strings.Contains(css, want) {
			t.Fatalf("expected css to contain %q, got:\n%s", want, css)
		}
	}

	// bar 变体不输出黑胶专属样式
	bBar := core.NewCSSBuckets()
	CompileCSS("au-bar", &Props{Variant: "bar"}, bBar)
	if strings.Contains(bBar.LayeredCSS(), "sky-au-deck") {
		t.Fatalf("bar variant should not emit vinyl deck rules")
	}
}
