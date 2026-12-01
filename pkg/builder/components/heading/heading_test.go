package heading

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestHeadingAnchorValidation(t *testing.T) {
	for _, tc := range []struct {
		name, anchor string
		used         map[string]bool
		wantErr      bool
	}{
		{"有效", "section-one", map[string]bool{}, false},
		{"空", "", map[string]bool{}, false},
		{"数字开头", "1section", map[string]bool{}, true},
		{"过长", strings.Repeat("a", 65), map[string]bool{}, true},
		{"非法", "bad id", map[string]bool{}, true},
		{"重复", "section-one", map[string]bool{"section-one": true}, true},
		{"节点冲突", "heading", map[string]bool{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"text":"标题","anchorId":"` + tc.anchor + `"}`)
			err := Widget.Validate(&core.Node{ID: "heading", Type: Type, Props: raw}, tc.used)
			if (err != nil) != tc.wantErr {
				t.Fatalf("anchor=%q err=%v", tc.anchor, err)
			}
			if err == nil && tc.anchor != "" && !tc.used[tc.anchor] {
				t.Fatal("锚点未登记唯一性")
			}
		})
	}
}

func TestResolveWeight(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"空", "", "", false},
		{"regular token", "regular", "400", false},
		{"medium token", "medium", "500", false},
		{"semibold token", "semibold", "600", false},
		{"bold token", "bold", "700", false},
		{"token 大小写不敏感", "BOLD", "700", false},
		{"数值 100", "100", "100", false},
		{"数值 400", "400", "400", false},
		{"数值 900", "900", "900", false},
		{"数值 50 过小", "50", "", true},
		{"数值 950 过大", "950", "", true},
		{"数值 123 非百步长", "123", "", true},
		{"非数字", "abc", "", true},
		{"小数", "700.0", "", true},
		{"负数", "-100", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveWeight(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("resolveWeight(%q) err=%v, wantErr=%v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("resolveWeight(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestValidateExtra(t *testing.T) {
	binding := func(field string) *Binding {
		return &Binding{Field: field}
	}
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 报错", &Props{}, true},
		{"仅静态文本", &Props{Text: "你好"}, false},
		{"仅绑定", &Props{Binding: binding("post.title")}, false},
		{"文本+绑定并存", &Props{Text: "你好", Binding: binding("post.title")}, false},
		{"绑定首字母大写非法", &Props{Binding: binding("Post.title")}, true},
		{"绑定数字段非法", &Props{Binding: binding("post.123")}, true},
		{"绑定多段非法", &Props{Binding: binding("post.title.sub")}, true},
		{"绑定空字段名非法", &Props{Binding: binding("post.")}, true},
		{"绑定下划线合法", &Props{Binding: binding("post_1.title_2")}, false},
		{"装饰 underline 合法", &Props{Text: "x", Decor: DecorProps{Decoration: "underline"}}, false},
		{"装饰 line-through 合法", &Props{Text: "x", Decor: DecorProps{Decoration: "line-through"}}, false},
		{"装饰非法", &Props{Text: "x", Decor: DecorProps{Decoration: "strike"}}, true},
		{"字重 token 合法", &Props{Text: "x", Weight: "bold"}, false},
		{"字重非法", &Props{Text: "x", Weight: "50"}, true},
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

func cssBlock(css, selector string) string {
	i := strings.Index(css, selector+" {")
	if i < 0 {
		return ""
	}
	j := strings.Index(css[i:], "}")
	if j < 0 {
		return css[i:]
	}
	return css[i : i+j]
}

func TestCompileCSS(t *testing.T) {
	b := &core.CSSBuckets{}
	compileCSS("n1", &Props{
		Text:            "标题",
		Weight:          "bold",
		Color:           "#ff0000",
		Align:           Align{Desktop: "center"},
		TextShadowY:     "2px",
		TextShadowBlur:  "6px",
		TextStrokeWidth: "1px",
		LineClamp:       2,
		Subtitle:        "副标题",
		SubtitleColor:   "#888",
	}, b)
	css := b.String()

	for _, want := range []string{
		"font-weight: 700",
		"color: #ff0000",
		"text-align: center",
		"text-shadow: 0 2px 6px rgba(0,0,0,.45)",
		"-webkit-text-stroke: 1px currentColor",
		"-webkit-line-clamp: 2",
		".sky-heading-sub",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}

	if strings.Contains(cssBlock(css, ".sky-c-n1"), "text-transform") {
		t.Errorf("Transform 为空不应输出 text-transform\n%s", css)
	}
}

func TestCompileCSSInvalidWeight(t *testing.T) {
	b := &core.CSSBuckets{}
	compileCSS("n1", &Props{Text: "x", Weight: "oops"}, b)
	css := b.String()

	if strings.Contains(cssBlock(css, ".sky-c-n1"), "font-weight") {
		t.Errorf("非法字重不应输出 font-weight 声明\n%s", css)
	}
}

func TestHeadingControlsReachSchema(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range controls {
		byKey[c.Key] = c
	}
	for _, key := range []string{
		"anchorId", "text", "binding.field", "binding.fallback",
		"weight", "letterSpacing", "decor.decoration", "decor.decorationColor",
		"color", "lineClamp",
	} {
		ctl, ok := byKey[key]
		if !ok || ctl.Label == "" {
			t.Errorf("标题控件 %q 缺失或缺少中文标签: %+v", key, ctl)
		}
	}
	for _, w := range []string{"700", "bold"} {
		raw := []byte(`{"text":"标题","weight":"` + w + `"}`)
		if err := Widget.Validate(&core.Node{ID: "h1", Type: Type, Props: raw}, map[string]bool{}); err != nil {
			t.Fatalf("weight=%q 应通过完整节点校验: %v", w, err)
		}
	}
}
