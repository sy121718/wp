package errorfield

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

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &b)
	if !strings.Contains(b.String(), ".sky-c-x") {
		t.Error("CSS 应输出实例作用域根规则")
	}
}

func TestBuildViewLabelPassThrough(t *testing.T) {
	if v := BuildView(parseProps(t, `{"label":"邮箱"}`)); v.Label != "邮箱" {
		t.Errorf("标签应透传，实际 %q", v.Label)
	}
}

func TestValidateNeedsLabel(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺标签应报未完成")
	}
}

func TestInputTypeFallback(t *testing.T) {
	if v := BuildView(parseProps(t, `{"label":"x","inputType":"bogus"}`)); v.InputType != "text" {
		t.Errorf("未知类型应回落 text，实际 %q", v.InputType)
	}
}
