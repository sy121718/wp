package waterdropradio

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
		t.Fatal("空选项应报未完成")
	}
}

func TestActiveIndexClamp(t *testing.T) {
	p := parseProps(t, `{"activeIndex":9,"options":[{"label":"a"},{"label":"b"}]}`)
	if got := activeIndexOf(p); got != 1 {
		t.Errorf("越界应夹到末项，实际 %d", got)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("w", parseProps(t, `{"options":[{"label":"a"},{"label":"b"},{"label":"c"}]}`), &b)
	css := b.String()
	for _, want := range []string{"sky-wd-drop", "sky-wd-stretch", "var(--sky-wd-index, 0)", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
