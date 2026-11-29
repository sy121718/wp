package fabmenu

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

func TestValidateEmpty(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺内容应报未完成")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &b)
	if !strings.Contains(b.String(), ".sky-c-x") {
		t.Error("CSS 应输出实例作用域根规则")
	}
}

func TestValidateUnsafeLink(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"actions":[{"label":"x","url":"javascript:1"}]}`)}
	if err := c.Validate(node, map[string]bool{}); err == nil {
		t.Fatal("危险链接应报错")
	}
}

func TestBuildViewPosition(t *testing.T) {
	v := BuildView(parseProps(t, `{"actions":[{"label":"a"}]}`))
	if v.MainLabel != "操作" {
		t.Errorf("缺主标签应兜底，实际 %q", v.MainLabel)
	}
}
