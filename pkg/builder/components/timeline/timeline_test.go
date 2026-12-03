package timeline

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CloudyKit/jet/v6"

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
	tpl, err := jet.NewSet(loader).GetTemplate("timeline.jet")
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
}

func TestTimelineModesCSSAndHTML(t *testing.T) {
	items := []Item{
		{Tag: "2024", Title: "Start", Desc: "Kickoff"},
		{Tag: "2025", Title: "Scale", Desc: "Growth"},
		{Tag: "2026", Title: "Global", Desc: "Worldwide"},
	}

	for _, mode := range []string{ModeTree, ModeRing, ModeTrack, ModeStory} {
		t.Run(mode, func(t *testing.T) {
			p := &Props{Mode: mode, Items: items, ActiveIndex: 2}
			var b core.CSSBuckets
			compileCSS("tl1", p, &b)
			css := b.String()
			if strings.Contains(css, "{{") || strings.Contains(css, "&") {
				t.Fatalf("%s 存在未展开占位或 &:\n%s", mode, css)
			}
			html := renderTimeline(t, p)
			if !strings.Contains(html, "sky-tl-"+mode) {
				t.Fatalf("%s HTML 缺少形态类名: %s", mode, html)
			}
			if mode == ModeRing && !strings.Contains(html, "sky-tl-orbit") {
				t.Fatalf("ring 模式缺少圆环轨道 DOM: %s", html)
			}
		})
	}
}
