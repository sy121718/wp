package liquidslider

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

func TestPercentOf(t *testing.T) {
	cases := []struct{ min, max, value, want int }{
		{0, 100, 0, 0}, {0, 100, 50, 50}, {0, 100, 100, 100},
		{0, 200, 50, 25}, {10, 20, 15, 50},
		// 边界外的值在渲染期收口（校验会拒绝，但视图不能产出越界百分比）。
		{0, 100, -5, 0}, {0, 100, 150, 100},
		// 反常区间不许除零。
		{10, 10, 10, 0}, {10, 5, 6, 0},
	}
	for _, c := range cases {
		if got := percentOf(&Props{Min: c.min, Max: c.max, Value: c.value}); got != c.want {
			t.Errorf("min=%d max=%d value=%d → %d, want %d", c.min, c.max, c.value, got, c.want)
		}
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(parseProps(t, `{"min":0,"max":200,"value":50,"step":5,"label":" 音量 ","name":" vol ","showValue":true}`))
	if v.Min != 0 || v.Max != 200 || v.Value != 50 || v.Step != 5 {
		t.Errorf("数值字段不符: %+v", v)
	}
	if v.PercentText != "25%" || v.RatioText != "0.2500" {
		t.Errorf("百分比换算不符: pct=%s ratio=%s", v.PercentText, v.RatioText)
	}
	if v.Label != "音量" || v.Name != "vol" {
		t.Errorf("文本字段未去除首尾空白: %+v", v)
	}
	if !v.ShowValue || !v.HasHead {
		t.Errorf("显示数值时应渲染顶部行: %+v", v)
	}

	empty := BuildView(parseProps(t, `{"min":0,"max":100,"value":40,"step":0}`))
	if empty.Step != 1 {
		t.Errorf("步长缺省应为 1，实际 %d", empty.Step)
	}
	if empty.HasHead {
		t.Errorf("无标签且不显示数值时不该渲染顶部行: %+v", empty)
	}
	if empty.PercentText != "40%" || empty.RatioText != "0.4000" {
		t.Errorf("缺省视图百分比不符: %+v", empty)
	}
}

func TestValidate(t *testing.T) {
	c := &Component{}
	cases := []struct{ name, raw string }{
		{"最大小于最小", `{"min":10,"max":5,"value":6}`},
		{"最大等于最小", `{"min":10,"max":10,"value":10}`},
		{"值超上界", `{"min":0,"max":100,"value":200}`},
		{"值超下界", `{"min":0,"max":100,"value":-1}`},
		{"有子节点", `{"min":0,"max":100,"value":40}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := &core.Node{ID: "n1", Type: Type, Props: []byte(tc.raw)}
			if tc.name == "有子节点" {
				node.Children = []*core.Node{{ID: "c1", Type: "core.text"}}
			}
			if err := c.Validate(node, map[string]bool{}); err == nil {
				t.Errorf("应报错: %s", tc.name)
			}
		})
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"min":0,"max":100,"value":40}`)}, map[string]bool{}); err != nil {
		t.Errorf("合法配置应通过: %v", err)
	}
}

func TestTrackHeightClamp(t *testing.T) {
	for in, want := range map[int]int{0: 10, 2: 4, 12: 12, 100: 32} {
		if got := trackHeight(&Props{Height: in}); got != want {
			t.Errorf("height=%d → %d, want %d", in, got, want)
		}
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("l", parseProps(t, `{"min":0,"max":100,"value":40,"height":12}`), &b)
	css := b.String()
	for _, want := range []string{
		// 液体过渡与回摆：常规过冲曲线、拖动中的短过渡、松手晃动的关键帧。
		"cubic-bezier(.34,1.56,.64,1)",
		"transition: width 420ms",
		".sky-c-l.is-dragging .sky-lq-fill",
		"transition: width 110ms",
		".sky-c-l.is-splash .sky-lq-fill",
		"animation: sky-lq-slosh",
		"@keyframes sky-lq-slosh",
		// 前缘倾斜与把手定位。
		"transform: skewX(var(--sky-lq-tilt, 0deg))",
		"left: calc(var(--sky-lq-ratio, 0) * (100% - 18px))",
		// 作者颜色与令牌兜底（全仓登记值）。
		"--sky-lq-h: 12px",
		"var(--sky-c-primary, #2563eb)",
		"var(--sky-c-surface-alt, rgba(0,0,0,0.05))",
		"width: min(100%, 320px)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
	// 拖动中关过渡必须包在组件作用域里，不能是全局规则。
	if !strings.Contains(css, ".sky-c-l.is-dragging") {
		t.Errorf("拖动态规则未带组件作用域:\n%s", css)
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f != "data-liquid-slider" {
				continue
			}
			for _, fn := range b.Fns {
				if fn == "initLiquidSliders" {
					if strings.TrimSpace(b.Source) == "" {
						t.Error("增强块源码为空")
					}
					return
				}
			}
		}
	}
	t.Error("缺少 initLiquidSliders / data-liquid-slider 增强注册")
}

func TestDeclareFeatures(t *testing.T) {
	attrs, classes := BuildView(parseProps(t, `{"min":0,"max":100,"value":40}`)).DeclareFeatures()
	if len(classes) != 0 {
		t.Errorf("不应登记 class 特征: %v", classes)
	}
	if len(attrs) != 1 || attrs[0] != "data-liquid-slider" {
		t.Errorf("触发属性应为 data-liquid-slider，实际 %v", attrs)
	}
	// 模板必须真的输出这个属性，否则增强脚本永远选不中。
	if !strings.Contains(liquidsliderTemplate, "data-liquid-slider") {
		t.Error("模板缺少 data-liquid-slider 触发属性")
	}
}
