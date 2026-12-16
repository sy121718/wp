package compareimage

import (
	"errors"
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

func validateRaw(t *testing.T, raw string) error {
	t.Helper()
	return (&Component{}).Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(raw)}, map[string]bool{})
}

// TestValidateNeedsBothImages 守缺图语义：任一为空或只有一张都必须是 incomplete，
// 而不是普通错误 —— 预览据此出占位、发布据此阻断。
func TestValidateNeedsBothImages(t *testing.T) {
	cases := []struct{ name, raw string }{
		{"两图都缺", `{}`},
		{"缺处理后", `{"beforeSrc":"/static/a.jpg"}`},
		{"缺处理前", `{"afterSrc":"/static/b.jpg"}`},
		{"两图为空串", `{"beforeSrc":"","afterSrc":""}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRaw(t, tc.raw)
			if !errors.Is(err, core.ErrIncompleteNode) {
				t.Fatalf("缺图应报 incomplete，实际: %v", err)
			}
		})
	}
	for _, raw := range []string{
		`{"beforeSrc":"/static/a.jpg","afterSrc":"/static/b.jpg"}`,
		`{"beforeSrc":"https://example.test/a.jpg","afterSrc":"https://example.test/b.jpg"}`,
	} {
		if err := validateRaw(t, raw); err != nil {
			t.Fatalf("两图齐全应通过（%s）: %v", raw, err)
		}
	}
}

// TestValidateRejectsDangerousURL 守非法协议：两张图各自都要拒绝 javascript: 等地址，
// 且这类硬错误优先于「缺图」返回，不能被 incomplete 吞掉。
func TestValidateRejectsDangerousURL(t *testing.T) {
	cases := []struct {
		name, raw, want string
	}{
		{"处理前危险协议", `{"beforeSrc":"javascript:alert(1)","afterSrc":"/static/b.jpg"}`, "媒体字段"},
		// data: 地址带尖括号，媒体控件层先以「媒体值非法」拦下；两种说法都算硬错误。
		{"处理后危险协议", `{"beforeSrc":"/static/a.jpg","afterSrc":"data:text/html,<b>x</b>"}`, "媒体字段"},
		{"处理前危险协议且缺后图", `{"beforeSrc":"javascript:alert(1)"}`, "媒体字段"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRaw(t, tc.raw)
			if err == nil {
				t.Fatal("危险协议应报错")
			}
			if errors.Is(err, core.ErrIncompleteNode) {
				t.Fatalf("非法协议不得降级为未完成: %v", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误应含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

// TestBuildViewClampsInitialPos 守初始位置夹紧：越界值夹到 0/100，正常值原样输出整数串。
func TestBuildViewClampsInitialPos(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		{-20, "0"},
		{0, "0"},
		{40, "40"},
		{100, "100"},
		{250, "100"},
	}
	for _, c := range cases {
		v, err := BuildView(&Props{BeforeSrc: "/static/a.jpg", AfterSrc: "/static/b.jpg", InitialPos: c.in})
		if err != nil {
			t.Fatalf("pos=%d 构建视图失败: %v", c.in, err)
		}
		if v.Pos != c.want {
			t.Errorf("pos=%d → %q, want %q", c.in, v.Pos, c.want)
		}
	}
}

// TestBuildViewIncomplete 守渲染入口的缺图兜底：不经 Validate 的渲染路径同样必须返回
// incomplete，避免坏节点静默渲染出空壳。
func TestBuildViewIncomplete(t *testing.T) {
	for _, p := range []*Props{
		{},
		{BeforeSrc: "/static/a.jpg"},
		{AfterSrc: "/static/b.jpg"},
		{BeforeSrc: "javascript:alert(1)", AfterSrc: "/static/b.jpg"},
	} {
		_, err := BuildView(p)
		if !errors.Is(err, core.ErrIncompleteNode) {
			t.Fatalf("缺图或坏地址应返回 incomplete（%+v），实际: %v", p, err)
		}
	}
}

// TestNodeViewReportsIncomplete 走真实视图构建：缺图节点返回 incomplete，
// 完整节点把 data-compare-image 登记进特征表（增强脚本据此注入）。
func TestNodeViewReportsIncomplete(t *testing.T) {
	ctx := &core.RenderContext{CSS: core.NewCSSBuckets(), Features: core.NewFeatureSet()}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"beforeSrc":"/static/a.jpg"}`)}
	if _, err := nodeViewOf(node, true, ctx); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺图节点应报 incomplete，实际: %v", err)
	}

	ctx = &core.RenderContext{CSS: core.NewCSSBuckets(), Features: core.NewFeatureSet()}
	node = &core.Node{ID: "n1", Type: Type, Props: []byte(`{"beforeSrc":"/static/a.jpg","afterSrc":"/static/b.jpg","initialPos":30}`)}
	view, err := nodeViewOf(node, true, ctx)
	if err != nil {
		t.Fatalf("完整节点构建失败: %v", err)
	}
	if view.V.(View).Pos != "30" {
		t.Fatalf("视图未携带夹紧后的位置: %+v", view.V)
	}
	if _, ok := ctx.Features.Attrs()["data-compare-image"]; !ok {
		t.Fatalf("视图应把 data-compare-image 登记进特征表: %v", ctx.Features.Attrs())
	}
}

// TestCompileCSSClipPath 守样式产物：处理后图用 clip-path 按 --sky-ci-pos 裁切，
// 分隔线跟随同一变量；根宽度按 min(100%, Npx) 收口，不写死绝对宽度。
func TestCompileCSSClipPath(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("c", parseProps(t, `{"beforeSrc":"/a","afterSrc":"/b","initialPos":40,"height":"300px"}`), &b)
	css := b.String()
	for _, want := range []string{
		"width: min(100%, 720px)",
		"height: 300px",
		"clip-path: inset(0 0 0 var(--sky-ci-pos, 50%))",
		"left: var(--sky-ci-pos, 50%)",
		".sky-c-c .sky-ci-range",
		"cursor: ew-resize",
		"var(--sky-c-surface, #fff)",
		"var(--sky-c-border, #e5e7eb)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
	// 悬停与按压反馈必须分桶：分隔线在 hover 桶里变主色，触屏靠 @active 收窄把手。
	for _, want := range []string{"@media (hover: hover)", ".sky-c-c:hover .sky-ci-divider", ".sky-c-c:active .sky-ci-handle"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少交互桶 %q\n%s", want, css)
		}
	}
	if strings.Contains(css, "prefers-reduced-motion") {
		t.Error("组件样式不得自带 prefers-reduced-motion（由站点主题统一提供）")
	}
}

// TestCompileCSSFallsBackOnBadValues 守手填值兜底：非法高度 / 颜色不产出声明，
// 回落到组件默认，不会拖垮整篇文档的样式编译。
func TestCompileCSSFallsBackOnBadValues(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("c", parseProps(t, `{"beforeSrc":"/a","afterSrc":"/b","height":"red;}body{x","handleColor":"url(javascript:alert(1))"}`), &b)
	css := b.String()
	if strings.Contains(css, "red;}body") || strings.Contains(css, "javascript:") {
		t.Fatalf("非法手填值漏进了产物:\n%s", css)
	}
	if !strings.Contains(css, "height: "+defaultHeight) || !strings.Contains(css, defaultHandle) {
		t.Errorf("非法值应回落到默认高度与把手颜色:\n%s", css)
	}
}

// TestEnhanceFeatureRegistered 守增强块登记：触发属性、函数名与脚本源一致，
// 登记表与折叠进仓库的产物才能对账（见 pkg/builder/components_manifest_test.go）。
func TestEnhanceFeatureRegistered(t *testing.T) {
	for _, block := range core.OwnedEnhanceBlocks() {
		for _, feat := range block.Feats {
			if feat != "data-compare-image" {
				continue
			}
			if len(block.Fns) != 1 || block.Fns[0] != "initCompareImages" {
				t.Fatalf("函数名应为 initCompareImages，实际 %v", block.Fns)
			}
			if !strings.Contains(block.Source, "function initCompareImages()") {
				t.Fatal("注册的脚本源里没有 initCompareImages 定义")
			}
			return
		}
	}
	t.Fatal("缺少 data-compare-image 增强特征")
}
