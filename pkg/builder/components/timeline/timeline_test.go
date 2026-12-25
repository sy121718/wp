package timeline

import (
	"strings"
	"testing"
	"testing/fstest"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
)

func renderTimeline(t *testing.T, p *Props) string {
	t.Helper()
	src, ok := core.OwnedTemplate("timeline")
	if !ok {
		t.Fatal("timeline 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"timeline.jet": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("加载器失败: %v", err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".jet"}).GetTemplate("timeline.jet")
	if err != nil {
		t.Fatalf("模板解析失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var buf strings.Builder
	v := BuildView(p)
	err = tpl.Execute(&buf, vars, struct {
		Classes string
		NodeID  string
		V       View
	}{Classes: "sky-c-tl1", NodeID: "tl1", V: v})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	return buf.String()
}

func TestTimelineValidate(t *testing.T) {
	c := &Component{}
	n := &core.Node{
		ID:    "tl1",
		Type:  Type,
		Props: []byte(`{"mode":"ring","items":[{"tag":"01","title":"Step 1"},{"tag":"02","title":"Step 2"}]}`),
	}
	if err := c.Validate(n, map[string]bool{}); err != nil {
		t.Fatalf("合法 ring 时间线校验失败: %v", err)
	}
	bad := &core.Node{
		ID:    "tl2",
		Type:  Type,
		Props: []byte(`{"mode":"bogus","items":[{"title":"A"}]}`),
	}
	if err := c.Validate(bad, map[string]bool{}); err == nil {
		t.Fatal("非法形态应校验失败")
	}

	tunnel := &core.Node{
		ID:    "tl3",
		Type:  Type,
		Props: []byte(`{"mode":"tunnel","items":[{"tag":"23:00","title":"Night","color":"#ff4fa3","badges":"序章, 吸顶","linkText":"进入","linkUrl":"#go"}]}`),
	}
	if err := c.Validate(tunnel, map[string]bool{}); err != nil {
		t.Fatalf("合法 tunnel 时间线校验失败: %v", err)
	}

	badColor := &core.Node{
		ID:    "tl4",
		Type:  Type,
		Props: []byte(`{"mode":"ring","items":[{"title":"A","color":"red;position:fixed"}]}`),
	}
	if err := c.Validate(badColor, map[string]bool{}); err == nil {
		t.Fatal("非法节点颜色应被拒绝")
	}

	badLink := &core.Node{
		ID:    "tl5",
		Type:  Type,
		Props: []byte(`{"mode":"ring","items":[{"title":"A","linkText":"点击","linkUrl":"javascript:alert(1)"}]}`),
	}
	if err := c.Validate(badLink, map[string]bool{}); err == nil {
		t.Fatal("非法链接协议应被拒绝")
	}
}

func TestTimelineModesCSSAndHTML(t *testing.T) {
	items := []Item{
		{Tag: "2024", Title: "Start", Desc: "Kickoff", Color: "#ff4fa3", Badges: "Alpha, Beta", LinkText: "Explore", LinkURL: "#start"},
		{Tag: "2025", Title: "Scale", Desc: "Growth", Color: "#22e6d5"},
		{Tag: "2026", Title: "Global", Desc: "Worldwide"},
	}

	for _, mode := range []string{ModeTree, ModeRing, ModeTrack, ModeStory, ModeTunnel} {
		t.Run(mode, func(t *testing.T) {
			p := &Props{
				Mode:        mode,
				Items:       items,
				ActiveIndex: 2,
				OrbitSpin:   true,
				AmbientHalo: true,
				ScrollCue:   "继续滚动",
				SkipLabel:   "跳过",
			}
			var b core.CSSBuckets
			compileCSS("tl1", p, &b)
			css := b.String()
			if mode == ModeStory && !strings.Contains(css, ".sky-tl-stage {\n  align-self: stretch;\n  display: flex;\n  flex-direction: column;\n  justify-content: center;") {
				t.Fatal("故事时间线详情应等高且内容垂直居中")
			}
			if strings.Contains(css, "{{") || strings.Contains(css, "&") {
				t.Fatalf("%s 存在未展开占位或 &:\n%s", mode, css)
			}
			html := renderTimeline(t, p)
			if !strings.Contains(html, "sky-tl-"+mode) {
				t.Fatalf("%s HTML 缺少形态类名: %s", mode, html)
			}
			switch mode {
			case ModeRing:
				for _, want := range []string{"sky-tl-orbit", "sky-tl-halo", `data-tl-spin="1"`, "Alpha", "Explore →"} {
					if !strings.Contains(html, want) {
						t.Fatalf("ring 模式缺少 %q:\n%s", want, html)
					}
				}
			case ModeTunnel:
				for _, want := range []string{"sky-tl-tunnel-track", "data-tl-counter", "data-tl-skip", "sky-tl-ring-circle", "Alpha"} {
					if !strings.Contains(html, want) {
						t.Fatalf("tunnel 模式缺少 %q:\n%s", want, html)
					}
				}
				if strings.Contains(css, "container-type: inline-size") {
					t.Fatalf("tunnel 模式外层不得含 container-type: inline-size（会破坏 position: sticky）:\n%s", css)
				}
				for _, wantCSS := range []string{"position: sticky", "perspective: 1000px"} {
					if !strings.Contains(css, wantCSS) {
						t.Fatalf("tunnel CSS 缺少 %q:\n%s", wantCSS, css)
					}
				}
			}
		})
	}
}
