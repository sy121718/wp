package core

import (
	"strings"
	"testing"
)

// 定位 + 水平/垂直偏移是所有组件共用的高级属性（Elementor 那套 Position + 偏移）。
// 关键约束是「默认不产任何声明」：43 个以上组件共享这个结构，产物一变 golden 全红。

func TestPositionEmitsDeclForFourModes(t *testing.T) {
	for _, pos := range []string{"relative", "absolute", "fixed", "sticky"} {
		t.Run(pos, func(t *testing.T) {
			b := &CSSBuckets{}
			CompileAdvanced("n1", &AdvancedProps{Position: ResponsiveString{Desktop: pos}}, b)
			mustDecl(t, b.String(), "."+NodeClass("n1"), "position", pos)
		})
	}
}

func TestOffsetDirectionSelectsSideAndAutosOpposite(t *testing.T) {
	cases := []struct {
		name   string
		a      *AdvancedProps
		want   map[string]string
		absent []string
	}{
		{
			name: "左 + 上（默认方向）",
			a:    &AdvancedProps{Position: ResponsiveString{Desktop: "absolute"}, OffsetX: ResponsiveString{Desktop: "10%"}, OffsetY: ResponsiveString{Desktop: "20px"}},
			want: map[string]string{"left": "10%", "right": "auto", "top": "20px", "bottom": "auto"},
		},
		{
			name: "右 + 下",
			a:    &AdvancedProps{Position: ResponsiveString{Desktop: "fixed"}, OffsetXDir: ResponsiveString{Desktop: "right"}, OffsetX: ResponsiveString{Desktop: "10%"}, OffsetYDir: ResponsiveString{Desktop: "bottom"}, OffsetY: ResponsiveString{Desktop: "20px"}},
			want: map[string]string{"right": "10%", "left": "auto", "bottom": "20px", "top": "auto"},
		},
		{
			name: "只设水平：垂直两侧都不出现",
			a:    &AdvancedProps{Position: ResponsiveString{Desktop: "relative"}, OffsetX: ResponsiveString{Desktop: "-8px"}},
			want: map[string]string{"left": "-8px", "right": "auto"},
			// 没填垂直偏移时不能凭空给 top/bottom，否则 sticky 等场景行为被改。
			absent: []string{"top", "bottom"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := &CSSBuckets{}
			CompileAdvanced("n1", tc.a, b)
			css := b.String()
			sel := "." + NodeClass("n1")
			mustDecl(t, css, sel, "position", tc.a.Position.Desktop)
			for prop, want := range tc.want {
				mustDecl(t, css, sel, prop, want)
			}
			for _, prop := range tc.absent {
				mustNoDecl(t, css, sel, prop)
			}
			// 两侧互斥：一侧给值，另一侧必是 auto。
			for _, pair := range [][2]string{{"left", "right"}, {"top", "bottom"}} {
				first, ok1 := declOf(t, css, sel, pair[0])
				second, ok2 := declOf(t, css, sel, pair[1])
				if ok1 != ok2 {
					t.Fatalf("%s/%s 必须成对出现（对侧补 auto），实际 %q / %q\n%s", pair[0], pair[1], first, second, css)
				}
			}
		})
	}
}

// 未设定位时不能新增任何声明：偏移字段单独存在也不输出（静态定位下 left/top 无意义）。
func TestPositionUnsetAddsNoDeclarations(t *testing.T) {
	b := &CSSBuckets{}
	CompileAdvanced("n1", &AdvancedProps{
		Margin:    ResponsiveSpacing{Desktop: Spacing{Top: "4px", Right: "5px", Bottom: "6px", Left: "7px"}},
		Padding:   ResponsiveSpacing{Desktop: Spacing{Top: "1px", Right: "2px", Bottom: "3px", Left: "4px"}},
		Width:     ResponsiveString{Desktop: "320px"},
		AlignSelf: "center",
		Opacity:   50,
		ZIndex:    5,
	}, b)
	css := b.String()
	sel := "." + NodeClass("n1")
	for _, prop := range []string{"position", "left", "right", "top", "bottom"} {
		mustNoDecl(t, css, sel, prop)
	}
	// 同一次编译里其它声明照旧；像素宽度按多端硬规则输出视口封顶。
	mustDecl(t, css, sel, "z-index", "5")
	mustDecl(t, css, sel, "width", "min(100%, 320px)")

	// 只填偏移、不填定位：一条偏移声明都不该出现。
	b2 := &CSSBuckets{}
	CompileAdvanced("n2", &AdvancedProps{OffsetXDir: ResponsiveString{Desktop: "right"}, OffsetX: ResponsiveString{Desktop: "10%"}, OffsetYDir: ResponsiveString{Desktop: "bottom"}, OffsetY: ResponsiveString{Desktop: "5px"}}, b2)
	if got := b2.String(); got != "" {
		t.Fatalf("没有定位时偏移不该产出任何 CSS，实际:\n%s", got)
	}
}

func TestUnsafeOffsetValueIsDropped(t *testing.T) {
	for _, tc := range []struct {
		name string
		x, y string
	}{
		{"分号注入", "10px; color: red", ""},
		{"外部 url", "url(https://evil.example/x)", ""},
		{"垂直注入", "", "0;background:url(//x)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &CSSBuckets{}
			CompileAdvanced("n1", &AdvancedProps{Position: ResponsiveString{Desktop: "absolute"}, OffsetX: ResponsiveString{Desktop: tc.x}, OffsetY: ResponsiveString{Desktop: tc.y}}, b)
			css := b.String()
			sel := "." + NodeClass("n1")
			if tc.x != "" {
				mustNoDecl(t, css, sel, "left")
				mustNoDecl(t, css, sel, "right")
			}
			if tc.y != "" {
				mustNoDecl(t, css, sel, "top")
				mustNoDecl(t, css, sel, "bottom")
			}
			// 不合法的值只丢偏移本身，定位声明仍然保留。
			mustDecl(t, css, sel, "position", "absolute")
		})
	}
}

// 渐变边框默认补 position: relative 来撑起 ::after 的定位上下文；
// 作者显式选了定位时必须让作者的值胜出，且只有一条 position 声明。
func TestGradientBorderKeepsAuthorPosition(t *testing.T) {
	a := &AdvancedProps{
		Position: ResponsiveString{Desktop: "fixed"},
		Border:   BorderProps{Gradient: "linear-gradient(90deg,#f43f5e,#3b82f6)"},
	}
	b := &CSSBuckets{}
	CompileAdvanced("n1", a, b)
	css := b.String()
	sel := "." + NodeClass("n1")
	mustDecl(t, css, sel, "position", "fixed")
	if strings.Contains(css, "position: relative") {
		t.Errorf("作者已设定位时不该再补 position: relative\n%s", css)
	}
	// 渐变环本身仍然要画在 ::after 上。
	mustDecl(t, css, "."+NodeClass("n1")+"::after", "position", "absolute")

	// 作者没设定位时保持原行为：补 relative。
	b2 := &CSSBuckets{}
	CompileAdvanced("n2", &AdvancedProps{Border: BorderProps{Gradient: "linear-gradient(90deg,#f43f5e,#3b82f6)"}}, b2)
	mustDecl(t, b2.String(), "."+NodeClass("n2"), "position", "relative")
}

func TestValidatePositionAndOffsets(t *testing.T) {
	ok := []*AdvancedProps{
		{},
		{Position: ResponsiveString{Desktop: "absolute"}, OffsetX: ResponsiveString{Desktop: "10%"}, OffsetY: ResponsiveString{Desktop: "-20px"}},
		{Position: ResponsiveString{Desktop: "sticky"}, OffsetXDir: ResponsiveString{Desktop: "right"}, OffsetYDir: ResponsiveString{Desktop: "bottom"}},
	}
	for _, a := range ok {
		if err := ValidateAdvanced(a, "n1", map[string]bool{}); err != nil {
			t.Errorf("合法值不该报错: %v", err)
		}
	}
	bad := []*AdvancedProps{
		{Position: ResponsiveString{Desktop: "float"}},
		{Position: ResponsiveString{Desktop: "absolute"}, OffsetXDir: ResponsiveString{Desktop: "center"}},
		{Position: ResponsiveString{Desktop: "absolute"}, OffsetYDir: ResponsiveString{Desktop: "left"}},
		{Position: ResponsiveString{Desktop: "absolute"}, OffsetX: ResponsiveString{Desktop: strings.Repeat("1", 21)}},
	}
	for _, a := range bad {
		if err := ValidateAdvanced(a, "n1", map[string]bool{}); err == nil {
			t.Errorf("非法值必须报错: %+v", *a)
		}
	}
}

// 检查器：五项都在「布局」页签，排在 Z-index 之前；偏移项只在非默认定位时显示。
type advancedHost struct {
	Advanced AdvancedProps `json:"advanced" ct:"group"`
}

func TestAdvancedControlsPositionBeforeZIndex(t *testing.T) {
	controls, err := ParseControls(&advancedHost{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	index := func(key string) int {
		for i, c := range controls {
			if c.Key == key {
				return i
			}
		}
		t.Fatalf("控件 %q 不存在", key)
		return -1
	}
	order := []string{"advanced.position", "advanced.offsetXDir", "advanced.offsetX", "advanced.offsetYDir", "advanced.offsetY", "advanced.zIndex"}
	for i := 1; i < len(order); i++ {
		if index(order[i-1]) >= index(order[i]) {
			t.Fatalf("%q 应排在 %q 之前", order[i-1], order[i])
		}
	}
	for _, key := range order {
		if c := findControl(t, controls, key); c.Section != "layout" {
			t.Errorf("%q 应属于 layout 页签，实际 %q", key, c.Section)
		}
	}

	// 偏移四项：定位为默认值时隐藏，选了任一非默认定位时显示。
	for _, key := range []string{"advanced.offsetXDir", "advanced.offsetX", "advanced.offsetYDir", "advanced.offsetY"} {
		c := findControl(t, controls, key)
		if len(c.ShowIf) != 1 || c.ShowIf[0].Key != "advanced.position" {
			t.Fatalf("%q 的显隐条件应引用 advanced.position: %+v", key, c.ShowIf)
		}
		if ShowIfVisible(c.ShowIf, map[string]string{"advanced.position": ""}) {
			t.Errorf("%q 在默认定位时不该显示", key)
		}
		for _, pos := range []string{"relative", "absolute", "fixed", "sticky"} {
			if !ShowIfVisible(c.ShowIf, map[string]string{"advanced.position": pos}) {
				t.Errorf("%q 在定位为 %s 时应显示", key, pos)
			}
		}
	}
	// 「定位」本身没有显隐条件。
	if c := findControl(t, controls, "advanced.position"); len(c.ShowIf) != 0 {
		t.Errorf("定位控件不该有 showif: %+v", c.ShowIf)
	}
}
