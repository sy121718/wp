package searchresults

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

func TestSearchIconNativeControls(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, c := range controls {
		if c.Key == "submitStyle" || c.Key == "triggerStyle" {
			count++
			if c.Default != "text" || len(c.Options) != 2 {
				t.Fatalf("错误控件: %+v", c)
			}
		}
	}
	if count != 2 {
		t.Fatal("缺少搜索图标控件")
	}
	for _, tc := range []struct {
		style string
		valid bool
	}{{"", true}, {"text", true}, {"icon", true}, {"image", false}} {
		if err := Widget.Spec.ValidateExtra(&Props{SubmitStyle: tc.style}, "search"); (err == nil) != tc.valid {
			t.Errorf("submitStyle=%q: %v", tc.style, err)
		}
		if err := Widget.Spec.ValidateExtra(&Props{TriggerStyle: tc.style}, "search"); (err == nil) != tc.valid {
			t.Errorf("triggerStyle=%q: %v", tc.style, err)
		}
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := set.GetTemplate("search_widget")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{ModeInline, ModeModal} {
		v := BuildView(&Props{Mode: mode, SubmitStyle: "icon", TriggerStyle: "icon", TriggerLabel: "查找家具"}, "proj-1", "zh-CN")
		var out strings.Builder
		vars := jet.VarMap{}
		vars.Set("t", func(_, fallback string) string { return fallback })
		if err := tpl.Execute(&out, vars, struct {
			Classes string
			V       View
		}{V: v}); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`sky-search-field`, `sky-search-submit btn btn-primary btn-lg is-icon`, `<svg`, `sky-search-sr`} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s 缺少 %q", mode, want)
			}
		}
		if mode == ModeModal && !strings.Contains(out.String(), `查找家具`) {
			t.Error("图标入口丢失可访问名称")
		}
	}
}
