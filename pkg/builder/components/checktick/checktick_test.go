package checktick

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

func TestSizeClamp(t *testing.T) {
	for in, want := range map[int]int{0: 20, 8: 14, 99: 40} {
		if got := sizeOf(&Props{Size: in}); got != want {
			t.Errorf("size=%d → %d, want %d", in, got, want)
		}
	}
}

func TestBuildViewValueDefault(t *testing.T) {
	if v := BuildView(parseProps(t, `{"label":"x"}`)); v.Value != "1" {
		t.Errorf("缺 value 应兜底 1，实际 %q", v.Value)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("c", parseProps(t, `{"label":"x","size":24}`), &b)
	css := b.String()
	for _, want := range []string{"sky-ct-box", "24px", "clip-path", ":checked", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
