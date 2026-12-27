package aiservice

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/httpclient/reference"
)

func compileReplicaMotion(t *testing.T) string {
	t.Helper()
	l := reference.Layout{Height: 2700, Width: 1440, ContentWidth: 1440, ImageHeight: 900, FontSize: 28}
	zero, one, two := 0., 1., 2.
	in := []reference.MotionFrame{{Opacity: &zero}, {Offset: 100, Opacity: &one}}
	out := []reference.MotionFrame{{Opacity: &one, Scale: &one}, {Offset: 100, Opacity: &zero, Scale: &two}}
	story := reference.Section{Kind: "content", Desktop: l, Mobile: l, Title: "引言", Text: "主标 引言", Paragraphs: []string{"正文"}, Images: []string{"https://example.org/background.jpg"},
		Tracks: []reference.ScrollTrack{{Role: "background", Frames: in}, {Role: "veil", Frames: in}, {Role: "body", Frames: in}, {Role: "title", Text: "主标", Frames: out, Angle: 120, Colors: []string{"#120000", "#334455"}}}}
	l.Height, l.ImageHeight = 800, 350
	cards := reference.Section{Kind: "gallery", Desktop: l, Mobile: l, Headings: []string{"左卡片", "右卡片"}, Images: []string{"https://example.org/a.jpg", "https://example.org/b.jpg"}, Actions: []reference.Action{{Label: "第一项", URL: "https://example.org/a"}, {Label: "第二项", URL: "https://example.org/b"}},
		ImageEffects: []reference.ImageEffect{{Index: 0, Hover: true, Focus: true, Tint: "#ab32fa", Glow: true, Zoom: 1.05, Inferred: true}}}
	raw, n, e := replicaDocument(&reference.CaptureResult{URL: "https://example.org/", Sections: []reference.Section{story, cards}}, nil)
	if e != nil || n != 2 {
		t.Fatal(n, e)
	}
	if strings.Count(string(raw), `"scrollStory":"stage"`) != 1 || strings.Count(string(raw), `"hoverEffect":"card-glow"`) != 1 {
		t.Fatal("动效没有绑定到唯一的目标节点")
	}
	p, e := builder.ParsePage(raw)
	if e != nil {
		t.Fatal(e)
	}
	if bad, e := builder.ValidatePageTolerant(p); e != nil || len(bad) > 0 {
		t.Fatal(bad, e)
	}
	set, e := templates.NewEmbeddedComponentSet()
	if e != nil {
		t.Fatal(e)
	}
	compiled, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePreview))
	if e != nil {
		t.Fatal(e)
	}
	if strings.Count(compiled.CSS, "animation-timeline: --sky-section") != 4 || !strings.Contains(compiled.CSS, "linear-gradient(120deg, #120000, #334455)") || !strings.Contains(compiled.CSS, "--sky-card-light: #ab32fa") {
		t.Fatal("背景、遮罩、字标、正文轨道或原生颜色未保留")
	}
	doc, e := builder.RenderDocument(compiled)
	if e != nil {
		t.Fatal(e)
	}
	return doc
}

func TestReplicaMotionNative(t *testing.T) {
	compileReplicaMotion(t)
	bad := reference.Section{Kind: "content", Images: []string{"https://example.org/x.jpg"}, Tracks: []reference.ScrollTrack{{Role: "body", Frames: []reference.MotionFrame{{Offset: 0}, {Offset: 150}}}}}
	if replicaStory(bad) || replicaMotionTrack(bad, "body") != nil {
		t.Fatal("无效轨道不应创建滚动舞台")
	}
}
