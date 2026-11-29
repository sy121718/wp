package multicard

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
		t.Fatal("空卡片应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"cards":[{"label":" "}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("空标题应报错")
	}
}

func TestColsClamp(t *testing.T) {
	for in, want := range map[int]int{0: 3, 2: 2, 4: 4, 9: 3} {
		if got := colsOf(&Props{Columns: in}); got != want {
			t.Errorf("cols=%d → %d, want %d", in, got, want)
		}
	}
}

func TestBuildViewValueFallback(t *testing.T) {
	v := BuildView(parseProps(t, `{"cards":[{"label":"基础"},{"label":"专业","value":"pro"}]}`))
	if v.Cards[0].Value != "基础" || v.Cards[1].Value != "pro" {
		t.Errorf("value 回落不符: %+v", v.Cards)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("m", parseProps(t, `{"cards":[{"label":"a"}],"columns":2}`), &b)
	css := b.String()
	for _, want := range []string{"sky-mc-card", "repeat(2,", "sky-mc-tick", ":checked", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
