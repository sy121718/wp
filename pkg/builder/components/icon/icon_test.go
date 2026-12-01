package icon

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestValidateExtra(t *testing.T) {
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 合法", &Props{}, false},
		{"图标源里的图标", &Props{IconName: "heart"}, false},
		// 之前只认 8 个固定图标；现在图标源全量可选，抽查几个以前选不到的。
		{"图标源其它图标", &Props{IconName: "zap"}, false},
		{"另一个图标源图标", &Props{IconName: "shopping-cart"}, false},
		{"图标源里没有的名字", &Props{IconName: "no-such-icon-xyz"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExtra(tt.props, "n1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

// 图标选择器列的是图标源全量，不是固定几个 —— 组件不再有自己的一份白名单。
func TestIconFieldUsesIconControlKind(t *testing.T) {
	items, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	for _, c := range items {
		if c.Key != "iconName" {
			continue
		}
		if c.Kind != core.ControlIcon {
			t.Fatalf("iconName 的控件类型 = %s，期望 %s", c.Kind, core.ControlIcon)
		}
		if len(c.Options) != 0 {
			t.Errorf("icon 控件不该带固定选项列表（图标由图标源提供），实际 %d 项", len(c.Options))
		}
		return
	}
	t.Fatal("iconName 没有进入检查器 schema")
}

func TestBuildViewIcon(t *testing.T) {
	// 图标源全量的代表样本，含以前白名单外的图标。
	names := []string{"star", "heart", "check", "arrow-right", "info", "x", "search", "zap"}
	for _, n := range names {
		v := BuildView(&Props{IconName: n})
		if v.IconSVG == "" {
			t.Errorf("图标 %q 未命中图标源", n)
		}
		if !strings.Contains(v.IconSVG, "<") {
			t.Errorf("图标 %q 输出非法 SVG 元素: %q", n, v.IconSVG)
		}
	}

	if v := BuildView(&Props{}); v.IconSVG != mustIconPath(t, defaultIconName) {
		t.Errorf("空图标名应兜底 star, got %q", v.IconSVG)
	}

	if v := BuildView(&Props{IconName: "nope"}); v.IconSVG != mustIconPath(t, defaultIconName) {
		t.Errorf("未知图标名应兜底 star, got %q", v.IconSVG)
	}
}

// 历史文档里存的是 "close"（图标源里叫 "x"）：解码时归一，下游只看到真实名字。
func TestLegacyCloseAliasNormalizedOnDecode(t *testing.T) {
	p, err := core.DecodeProps[Props](json.RawMessage(`{"iconName":"close"}`))
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if p.IconName != "x" {
		t.Errorf("历史别名 close 应归一为 x，实际 %q", p.IconName)
	}
	if err := validateExtra(&p, "n1"); err != nil {
		t.Errorf("归一后的图标应通过校验: %v", err)
	}
	if v := BuildView(&p); v.IconSVG != mustIconPath(t, "x") {
		t.Error("归一后应渲染 x 图标")
	}
}

func mustIconPath(t *testing.T, name string) string {
	t.Helper()
	p, ok := iconPath(name)
	if !ok {
		t.Fatalf("图标 %q 不在图标源", name)
	}
	return p
}

func TestCompileCSS(t *testing.T) {
	tests := []struct {
		name  string
		props *Props
		wants []string
	}{
		{"默认尺寸颜色", &Props{}, []string{"width: 1.5em", "height: 1.5em", "color: currentColor"}},
		{"自定义尺寸", &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "24px"}, Height: core.ResponsiveString{Desktop: "24px"}}}, []string{"width: min(100%, 24px)", "height: 24px"}},
		{"自定义颜色", &Props{Color: "#f00"}, []string{"color: #f00"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &core.CSSBuckets{}
			testCompileGeometryCSS("n1", tt.props, b)
			css := b.String()
			for _, want := range tt.wants {
				if !strings.Contains(css, want) {
					t.Errorf("CSS 缺少 %q\n%s", want, css)
				}
			}
		})
	}
}
