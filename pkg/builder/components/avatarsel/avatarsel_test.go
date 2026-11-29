package avatarsel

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
		t.Fatal("空成员应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"people":[{"label":"x","avatar":"javascript:1"}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("危险头像 URL 应报错")
	}
}

func TestSizeClamp(t *testing.T) {
	for in, want := range map[int]int{0: 32, 10: 24, 99: 56} {
		if got := sizeOf(&Props{Size: in}); got != want {
			t.Errorf("size=%d → %d, want %d", in, got, want)
		}
	}
}

func TestBuildViewInitial(t *testing.T) {
	v := BuildView(parseProps(t, `{"people":[{"label":"张三"}]}`))
	if v.People[0].Initial != "张" {
		t.Errorf("无头像时应用姓名首字，实际 %q", v.People[0].Initial)
	}
	if v.People[0].Value != "张三" {
		t.Errorf("缺 value 应回落姓名，实际 %q", v.People[0].Value)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("a", parseProps(t, `{"people":[{"label":"x"}],"size":40}`), &b)
	css := b.String()
	for _, want := range []string{"sky-as-ava", "40px", "checked", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
