package sidebarcollapse

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空项应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"x","url":"javascript:1"}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("危险链接应报错")
	}
}

func TestWidthClamp(t *testing.T) {
	for in, want := range map[int]int{0: 220, 100: 140, 999: 320} {
		if got := widthOf(&Props{Width: in}); got != want {
			t.Errorf("width=%d → %d, want %d", in, got, want)
		}
	}
}

func TestBuildViewTitleFallback(t *testing.T) {
	if v := BuildView(parseProps(t, `{"items":[{"label":"a"}]}`)); v.Title != "菜单" {
		t.Errorf("缺标题应兜底，实际 %q", v.Title)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("s", parseProps(t, `{"items":[{"label":"a"}],"width":240}`), &b)
	css := b.String()
	for _, want := range []string{"240px", "sky-sbc-item", "52px", ":not([open])", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
