package toggleswitch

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
		t.Fatalf("解析 props 失败: %v", err)
	}
	return &p
}

func TestTrackWidthClamp(t *testing.T) {
	cases := []struct{ in, want int }{{0, 52}, {20, 32}, {60, 60}, {200, 120}}
	for _, c := range cases {
		if got := trackWidth(&Props{Width: c.in}); got != c.want {
			t.Errorf("width=%d → %d, want %d", c.in, got, c.want)
		}
	}
}

func TestBuildViewLabelPosition(t *testing.T) {
	if v := BuildView(&Props{Label: "通知"}); !v.LabelLeft || v.LabelRight {
		t.Errorf("默认标签在左，实际 %+v", v)
	}
	if v := BuildView(&Props{Label: "通知", LabelPosition: "right"}); v.LabelLeft || !v.LabelRight {
		t.Errorf("right 应为右侧，实际 %+v", v)
	}
	if v := BuildView(&Props{Label: "通知", LabelPosition: "hidden"}); v.LabelLeft || v.LabelRight {
		t.Errorf("hidden 两侧都不显示，实际 %+v", v)
	}
}

func TestCompileCSSSwitchRules(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("s", parseProps(t, `{"label":"通知","on":true,"width":60}`), &b)
	css := b.String()
	for _, want := range []string{
		"--sky-toggle-w: 60px",
		".sky-c-s .sky-toggle-track",
		`.sky-c-s .sky-toggle-track[aria-checked="true"]`,
		"translateX(calc(var(--sky-toggle-w)",
		"var(--sky-c-primary, #2563eb)",
		"cubic-bezier(.33,1,.68,1)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
}

func TestCompileCSSHiddenLabel(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("s", parseProps(t, `{"label":"x","labelPosition":"hidden"}`), &b)
	if !strings.Contains(b.String(), "display: none;") {
		t.Error("hidden 应输出 display:none")
	}
}

func TestValidateChildrenRejected(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Children: []*core.Node{{ID: "c1", Type: "core.text"}}}
	if err := c.Validate(node, map[string]bool{"n1": true}); err == nil {
		t.Fatal("开关不允许子节点")
	}
}

func TestEnhanceFeatureRegistered(t *testing.T) {
	found := false
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-toggle-switch" {
				found = true
			}
		}
	}
	if !found {
		t.Error("增强脚本应以 data-toggle-switch 为触发特征")
	}
}
