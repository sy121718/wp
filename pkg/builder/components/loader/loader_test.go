package loader

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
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
	// 文案只在模板里取词：key + 中文兜底，译文由渲染期注入的 t 提供。
	if !strings.Contains(loaderTemplate, "t(\"loaderlabel\", \"加载中\")") {
		t.Fatalf("loader.jet 应通过 t(loaderlabel, 加载中) 取词: %s", loaderTemplate)
	}
	if strings.Contains(loaderTemplate, ".V.AriaText") {
		t.Error("loader.jet 不该再读 Go 侧成品文案")
	}
}

// renderLoaderAria 用给定取词函数渲染；translate 为 nil 时按模板兜底输出。
func renderLoaderAria(t *testing.T, translate func(key, fallback string) string) string {
	t.Helper()
	src, ok := core.OwnedTemplate("loader")
	if !ok {
		t.Fatal("loader 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"loader.jet": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jet.NewSet(loader).GetTemplate("loader.jet")
	if err != nil {
		t.Fatalf("解析 loader 模板失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(key, fallback string) string {
		if translate != nil {
			if got := translate(key, fallback); got != "" {
				return got
			}
		}
		return fallback
	})
	var buf strings.Builder
	root := struct {
		Classes string
		V       View
	}{Classes: "sky-c-l1", V: BuildView(&Props{})}
	if err := tpl.Execute(&buf, vars, root); err != nil {
		t.Fatalf("渲染 loader 模板失败: %v", err)
	}
	return buf.String()
}

func TestAriaLabelComesFromTemplateT(t *testing.T) {
	if html := renderLoaderAria(t, nil); !strings.Contains(html, "aria-label=\"加载中\"") {
		t.Fatalf("缺词时应输出中文兜底: %s", html)
	}
	var seenKey string
	html := renderLoaderAria(t, func(key, fallback string) string {
		seenKey = key
		return "Loading"
	})
	if seenKey != "loaderlabel" {
		t.Fatalf("取词 key = %q, want loaderlabel", seenKey)
	}
	if !strings.Contains(html, "aria-label=\"Loading\"") {
		t.Fatalf("有译文时应输出译文: %s", html)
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
