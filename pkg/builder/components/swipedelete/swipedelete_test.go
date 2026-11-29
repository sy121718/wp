package swipedelete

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
	if b.String() == "" {
		t.Error("CSS 不应为空")
	}
	if strings.Contains(b.String(), "@hover") {
		t.Error("@hover 应在构建期展开")
	}
}

func TestValidateEmpty(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空行应报未完成")
	}
}

func TestBuildViewDefaultDeleteText(t *testing.T) {
	if v := BuildView(parseProps(t, `{"items":[{"label":"a"}]}`)); v.DeleteText != "删除" {
		t.Errorf("缺删除文字应兜底，实际 %q", v.DeleteText)
	}
}
