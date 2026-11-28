package loader

import (
	"reflect"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestValidateExtra(t *testing.T) {
	cases := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 合法（缺省 spinner）", &Props{}, false},
		{"形态合法（脉冲）", &Props{Variant: VariantPulse}, false},
		{"形态合法（波浪）", &Props{Variant: VariantWave}, false},
		{"形态合法（弹跳）", &Props{Variant: VariantBounce}, false},
		{"非法形态", &Props{Variant: "spiral"}, true},
		{"尺寸合法", &Props{Size: "48px"}, false},
		{"尺寸注入非法", &Props{Size: "48px;}"}, true},
		{"颜色注入非法", &Props{Color: "red;"}, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExtra(tt.props, "n1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

func TestCompileCSS(t *testing.T) {
	b := &core.CSSBuckets{}
	compileCSS("n1", &Props{}, b)
	css := b.String()
	for _, want := range []string{
		"--sky-loader-size: 32px",
		".sky-c-n1 .sky-loader-ring",
		"animation: sky-loader-spin .8s linear infinite",
		"@keyframes sky-loader-spin",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}

	for _, s := range shapes {
		b2 := &core.CSSBuckets{}
		compileCSS("n2", &Props{Variant: s.variant}, b2)
		if !strings.Contains(b2.String(), "@keyframes sky-loader-") {
			t.Errorf("形态 %s 缺少 keyframes", s.variant)
		}
	}

	b3 := &core.CSSBuckets{}
	compileCSS("n3", &Props{Size: "48px"}, b3)
	if !strings.Contains(b3.String(), "--sky-loader-size: 48px") {
		t.Errorf("自定义尺寸未生效:\n%s", b3.String())
	}
}

func TestResolveSize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"缺省", "", "32px"},
		{"绝对像素透传", "24px", "24px"},
		{"百分比按 32px 基准换算", "50%", "16px"},
		{"100% 等于缺省", "100%", "32px"},
		{"超过 100% 继续换算", "150%", "48px"},
		{"前导空白与空格", "  50% ", "16px"},
		{"过小百分比夹到下限", "2%", "8px"},
		{"过大百分比夹到上限", "4000%", "512px"},
		{"无法解析退回缺省", "abc%", "32px"},
		{"相对单位不换算", "1.5rem", "1.5rem"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := resolveSize(c.in); got != c.want {
				t.Fatalf("resolveSize(%q)=%q, want=%q", c.in, got, c.want)
			}
		})
	}
}

func TestTemplateOwnsAriaText(t *testing.T) {
	// 组件模板拿不到请求级全局 t（pkg/builder/jetview.go 以 nil VarMap 执行），
	// 所以文案走 I18nAware：Go 只给短 key，模板保留中文兜底。
	if strings.Contains(loaderTemplate, "t(") {
		t.Error("loader.jet 不应调用全局 t：组件渲染拿不到请求级取词函数")
	}
	if !strings.Contains(loaderTemplate, ".V.AriaText") {
		t.Error("loader.jet 应先使用编译期译文")
	}
	if !strings.Contains(loaderTemplate, "加载中") {
		t.Error("loader.jet 应保留中文兜底，供缺词/无取词上下文时使用")
	}
	if got := BuildView(&Props{}).AriaText; got != "" {
		t.Fatalf("Go 视图不该产出成品文案: %q", got)
	}
}

func TestApplyI18nKeyed(t *testing.T) {
	v := BuildView(&Props{})
	v.ApplyI18n(func(key, fallback string) string {
		if key != TextKeyAria {
			t.Fatalf("取词 key = %q, want %q", key, TextKeyAria)
		}
		return "Loading"
	})
	if v.AriaText != "Loading" {
		t.Fatalf("ApplyI18n 未写入译文: %q", v.AriaText)
	}

	// 缺词时取词器把 key 原样返回（pkg/i18n.Translate 的既有语义），裸 key 不能进前端。
	echo := BuildView(&Props{})
	echo.ApplyI18n(func(key, _ string) string { return key })
	if echo.AriaText != "" {
		t.Fatalf("缺词回退成 key 时应留空: %q", echo.AriaText)
	}
	blank := BuildView(&Props{})
	blank.ApplyI18n(func(_, _ string) string { return "" })
	if blank.AriaText != "" {
		t.Fatalf("缺词时应留空: %q", blank.AriaText)
	}
	noFn := BuildView(&Props{})
	noFn.ApplyI18n(nil)
	if noFn.AriaText != "" {
		t.Fatalf("无取词函数时应留空: %q", noFn.AriaText)
	}
}

// 构建链路（core.AtomViewOf → core.ApplyI18n）必须把编译语言译文写进 View，
// Go 侧只提供 key，中文只存在于模板兜底。
func TestNodeViewAppliesI18n(t *testing.T) {
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"variant":"spinner"}`)}
	var seenKey string
	ctx := &core.RenderContext{
		CSS: &core.CSSBuckets{},
		Translate: func(key, fallback string) string {
			seenKey = key
			return "Loading"
		},
	}
	nv, err := nodeViewOf(node, false, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if seenKey != TextKeyAria {
		t.Fatalf("构建期取词 key = %q, want %q", seenKey, TextKeyAria)
	}
	v, ok := nv.V.(View)
	if !ok {
		t.Fatalf("视图类型 = %T", nv.V)
	}
	if v.AriaText != "Loading" {
		t.Fatalf("构建期译文没写进视图: %q", v.AriaText)
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(&Props{Variant: VariantDots, Label: "加载中…"})
	if v.Self != "dot" || v.Wrap || len(v.Items) != 3 {
		t.Errorf("dots 视图不符: %+v", v)
	}
	if v.Label != "加载中…" {
		t.Errorf("标签不符: %q", v.Label)
	}

	if g := BuildView(&Props{Variant: VariantGrid}); !g.Wrap || g.Self != "grid" || len(g.Items) != 9 {
		t.Errorf("grid 视图不符: %+v", g)
	}
	if w := BuildView(&Props{Variant: VariantWave}); !w.Wrap || w.Self != "wave" || len(w.Items) != 5 {
		t.Errorf("wave 视图不符: %+v", w)
	}

	for _, variant := range []string{VariantPlane, VariantOrbit, VariantPulse, VariantSpinner} {
		if s := BuildView(&Props{Variant: variant}); s.Items != nil || s.Wrap {
			t.Errorf("形态 %s 应为单元素结构: %+v", variant, s)
		}
	}
	if p := BuildView(&Props{Variant: VariantBounce}); p.Self != "bounce" || len(p.Items) != 3 || p.Wrap {
		t.Errorf("bounce 视图不符: %+v", p)
	}
	p := &Props{Variant: VariantBars}
	if !reflect.DeepEqual(BuildView(p), BuildView(p)) {
		t.Errorf("BuildView 输出不确定")
	}
}

func TestShapeTableSync(t *testing.T) {
	if len(shapes) != len(shapeByVariant) {
		t.Fatalf("形态表存在重复项：%d 项 / %d 唯一", len(shapes), len(shapeByVariant))
	}
	for _, s := range shapes {
		b := &core.CSSBuckets{}
		compileCSS("n1", &Props{Variant: s.variant}, b)
		css := b.String()
		sel := ".sky-c-n1 .sky-loader-" + s.self
		if !strings.Contains(css, sel) {
			t.Errorf("形态 %s：CSS 缺少选择器 %s", s.variant, sel)
		}
		if s.items > 0 && !strings.Contains(css, sel+" i") && !strings.Contains(css, sel+":nth-child") {
			t.Errorf("形态 %s：子元素缺少样式（选择器 %s）", s.variant, sel)
		}
	}
}
