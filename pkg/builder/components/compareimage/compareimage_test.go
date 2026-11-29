package compareimage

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

func TestValidateNeedsBothImages(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"beforeSrc":"/a.jpg"}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺一张图应报未完成")
	}
	ok := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"beforeSrc":"/a.jpg","afterSrc":"/b.jpg"}`)}
	if err := c.Validate(ok, map[string]bool{}); err != nil {
		t.Fatalf("两图齐全应通过: %v", err)
	}
}

func TestValidateRejectsDangerousURL(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"beforeSrc":"javascript:alert(1)","afterSrc":"/b.jpg"}`)}
	if err := c.Validate(node, map[string]bool{}); err == nil {
		t.Fatal("危险协议应报错")
	}
}

func TestInitialPosClamp(t *testing.T) {
	for in, want := range map[int]int{0: 50, 30: 30, 200: 100} {
		if got := initialPos(&Props{InitialPos: in}); got != want {
			t.Errorf("pos=%d → %d, want %d", in, got, want)
		}
	}
}

func TestBuildViewAltFallback(t *testing.T) {
	v := BuildView(parseProps(t, `{"beforeSrc":"/a.jpg","afterSrc":"/b.jpg"}`))
	if v.BeforeAlt != "处理前" || v.AfterAlt != "处理后" {
		t.Errorf("缺 alt 应有兜底，实际 %q / %q", v.BeforeAlt, v.AfterAlt)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("c", parseProps(t, `{"beforeSrc":"/a","afterSrc":"/b","initialPos":40,"height":"300px"}`), &b)
	css := b.String()
	for _, want := range []string{"sky-ci-after", "clip-path: inset(0 0 0 var(--sky-ci-pos", "300px", "sky-ci-range", "--sky-ci-pos, 50%"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
