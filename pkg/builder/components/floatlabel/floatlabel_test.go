package floatlabel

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
		t.Fatal("缺标签应报未完成")
	}
}

func TestBuildViewInputType(t *testing.T) {
	if v := BuildView(parseProps(t, `{"label":"x","inputType":"bogus"}`)); v.InputType != "text" {
		t.Errorf("未知类型应回落 text，实际 %q", v.InputType)
	}
	if v := BuildView(parseProps(t, `{"label":"x","inputType":"email"}`)); v.InputType != "email" {
		t.Errorf("合法类型应保留，实际 %q", v.InputType)
	}
}

func TestPlaceholderSpaceFallback(t *testing.T) {
	if v := BuildView(parseProps(t, `{"label":"x"}`)); !v.PlaceholderIsSpace {
		t.Error("无占位时应给空格以保证 :placeholder-shown 生效")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("f", parseProps(t, `{"label":"x"}`), &b)
	css := b.String()
	for _, want := range []string{"sky-fl-input", "sky-fl-label", "placeholder-shown", ":focus"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
