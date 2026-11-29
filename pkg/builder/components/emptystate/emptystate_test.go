package emptystate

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

func TestBuildViewActionNeedsBoth(t *testing.T) {
	if v := BuildView(parseProps(t, `{"title":"空","actionText":"去添加"}`)); v.HasAction {
		t.Error("只有文字没有链接时不应渲染按钮")
	}
	if v := BuildView(parseProps(t, `{"title":"空","actionText":"去添加","actionUrl":"/new"}`)); !v.HasAction {
		t.Error("文字+链接应渲染按钮")
	}
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺标题应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"title":"x","actionUrl":"javascript:alert(1)"}`)}, map[string]bool{}); err == nil {
		t.Fatal("危险链接应报错")
	}
}

func TestIconSizeClamp(t *testing.T) {
	for in, want := range map[int]int{0: 48, 10: 24, 200: 120} {
		if got := iconSize(&Props{IconSize: in}); got != want {
			t.Errorf("iconSize=%d → %d, want %d", in, got, want)
		}
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("e", parseProps(t, `{"title":"空","iconSize":64}`), &b)
	css := b.String()
	for _, want := range []string{"sky-es-icon", "64px", "sky-es-title", "sky-es-action"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
