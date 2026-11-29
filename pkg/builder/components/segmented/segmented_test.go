package segmented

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

func TestActiveIndexClamp(t *testing.T) {
	p := parseProps(t, `{"activeIndex":9,"items":[{"label":"a"},{"label":"b"}]}`)
	if got := activeIndex(p); got != 1 {
		t.Errorf("越界应夹到末项，实际 %d", got)
	}
	p2 := parseProps(t, `{"activeIndex":-3,"items":[{"label":"a"}]}`)
	if got := activeIndex(p2); got != 0 {
		t.Errorf("负值应夹到 0，实际 %d", got)
	}
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空分段应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"a"},{"label":" "}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("空名称应报错")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("g", parseProps(t, `{"items":[{"label":"日"},{"label":"周"}]}`), &b)
	css := b.String()
	for _, want := range []string{
		".sky-c-g::before",
		"var(--sky-seg-index, 0)",
		"translateX(calc(var(--sky-seg-index, 0) * 100%))",
		"var(--sky-c-primary, #2563eb)",
		"cubic-bezier(.65,0,.35,1)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
}

func TestSizeVariants(t *testing.T) {
	for _, s := range []string{"sm", "md", "lg"} {
		var b core.CSSBuckets
		compileCSS("g", parseProps(t, `{"size":"`+s+`","items":[{"label":"a"}]}`), &b)
		if !strings.Contains(b.String(), "--sky-seg-h:") {
			t.Errorf("size=%s 应输出高度变量", s)
		}
	}
}
