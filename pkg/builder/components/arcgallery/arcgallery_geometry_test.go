package arcgallery

import (
	"errors"
	"math"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// itemsOf 造 n 张占位图，作为几何与校验用例的共同夹具。
func itemsOf(n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{URL: "https://example.test/" + string(rune('a'+i)) + ".png", Alt: "图"}
	}
	return out
}

func TestArcSpanDeg(t *testing.T) {
	cases := map[string]float64{
		"":       120, // 空值按默认档
		"60deg":  60,
		"180deg": 180,
		"90":     90,  // 裸数字也接受（编辑器旧值/手填）
		"45deg":  45,  // 档位外但合法
		"999deg": 120, // 超范围回默认
		"abc":    120, // 非法回默认
	}
	for in, want := range cases {
		if got := arcSpanDeg(in); got != want {
			t.Errorf("arcSpanDeg(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestCornerDeltaYZeroAngleKeepsCard(t *testing.T) {
	up, down := cornerDeltaY(0, 260, 195, 900)
	if up != 0 || down != 0 {
		t.Fatalf("不旋转时四角位移都应为 0，实际 up=%v down=%v", up, down)
	}
}

func TestCornerDeltaYPositiveAngleSinks(t *testing.T) {
	up, down := cornerDeltaY(10, 260, 195, 900)
	if up > 0 {
		t.Errorf("顺时针旋转必有角点向上翻出（上角），up 应为负，实际 %v", up)
	}
	if down <= 0 {
		t.Errorf("顺时针旋转必有角点下沉（下角），down 应为正，实际 %v", down)
	}
	// 转角越大，四角位移越大：舞台留白必须按最大转角采样，不能只看一张卡。
	_, downMore := cornerDeltaY(20, 260, 195, 900)
	if !(downMore > down) {
		t.Errorf("转角变大时下沉应加剧：10° → %v, 20° → %v", down, downMore)
	}
}

func TestLayoutOfDefaultGeometry(t *testing.T) {
	p := &Props{Items: itemsOf(5), Radius: "1100px", ArcSpan: "120deg", CardWidth: "260px", Gap: "16px", AspectRatio: "4:3"}
	l := layoutOf(p, len(p.Items))

	// 卡片高度 = 卡片宽度 × 高/宽 比，舞台必须撑住「卡片 + 头部留白」。
	cardH := 260 * 3.0 / 4.0
	if l.step <= 0 || l.pitch <= 0 {
		t.Fatalf("多卡片时张角与拖动基准必须为正：step=%v pitch=%v", l.step, l.pitch)
	}
	if l.step > maxStepDeg {
		t.Errorf("每步张角 %v 超过可读上限 %v", l.step, maxStepDeg)
	}
	if spanStep := 120.0 / 4; l.step > spanStep {
		t.Errorf("每步张角 %v 不应超过最大弧度均分 %v", l.step, spanStep)
	}
	if l.top < 44 {
		t.Errorf("头部留白应留足悬浮跳出放大空间（>=44px），实际 %v", l.top)
	}
	if l.stage < l.top+cardH {
		t.Errorf("舞台高度 %v 应容下头部留白 %v 与卡片高度 %v", l.stage, l.top, cardH)
	}
	// 默认参数下张角由「按半径摊开」决定：拖动基准应接近 卡片宽 + 间距。
	if math.Abs(l.pitch-(260+16)) > 2 {
		t.Errorf("拖动基准 %v 应接近卡片宽 + 间距 276（张角由摊开决定时）", l.pitch)
	}
}

func TestLayoutOfSmallerRadiusBendsMore(t *testing.T) {
	base := Props{Items: itemsOf(5), ArcSpan: "180deg", CardWidth: "260px", Gap: "16px", AspectRatio: "4:3"}
	near := base
	near.Radius = "600px"
	far := base
	far.Radius = "4000px"

	nearL := layoutOf(&near, 5)
	farL := layoutOf(&far, 5)
	if !(nearL.step > farL.step) {
		t.Fatalf("半径越小弧面应越弯（张角更大）：r=600 → %v, r=4000 → %v", nearL.step, farL.step)
	}
	if nearL.step > maxStepDeg || farL.step > maxStepDeg {
		t.Fatalf("两侧都不得超过可读上限：near=%v far=%v", nearL.step, farL.step)
	}
}

func TestLayoutOfArcSpanCapsStep(t *testing.T) {
	// 卡片多、半径大：最大弧度均分小于「按半径摊开」，应被最大弧度限制。
	p := &Props{Items: itemsOf(22), Radius: "4000px", ArcSpan: "60deg", CardWidth: "260px", Gap: "16px", AspectRatio: "4:3"}
	l := layoutOf(p, len(p.Items))
	if want := 60.0 / 21; math.Abs(l.step-want) > 1e-6 {
		t.Errorf("每步张角 = %v, want %v（最大弧度保护）", l.step, want)
	}
}

func TestLayoutOfSingleItemHasNoRotation(t *testing.T) {
	p := &Props{Items: itemsOf(1), Radius: "900px", CardWidth: "260px", AspectRatio: "1:1"}
	l := layoutOf(p, 1)
	if l.step != 0 {
		t.Errorf("单张卡片不该旋转，step = %v", l.step)
	}
	if l.stage <= 260 {
		t.Errorf("单张卡片舞台高度也应撑住卡片：stage=%v", l.stage)
	}
}

func TestValidateExtraRejectsIncompleteItems(t *testing.T) {
	p := &Props{}
	err := validateExtra(p, "n1")
	if !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("无图片应报 ErrIncompleteNode，实际 %v", err)
	}
}

func TestValidateExtraRejectsBadColumns(t *testing.T) {
	cases := []struct {
		name  string
		mut   func(*Props)
		wants string
	}{
		{"图片地址非法", func(p *Props) { p.Items[0].URL = "javascript:alert(1)" }, "图片地址无效"},
		{"图片链接非法", func(p *Props) { p.Items[1].Link = "javascript:alert(1)" }, "图片链接无效"},
		{"替代文字过长", func(p *Props) { p.Items[0].Alt = strings.Repeat("字", 201) }, "替代文字过长"},
		{"说明文字过长", func(p *Props) { p.Items[0].Caption = strings.Repeat("字", 201) }, "说明文字过长"},
		{"弧半径非 px", func(p *Props) { p.Radius = "60vw" }, "弧半径必须是 px"},
		{"弧半径非正数", func(p *Props) { p.Radius = "0px" }, "弧半径必须是正数"},
		{"弧半径值非法", func(p *Props) { p.Radius = "900px;}" }, "无效的弧半径"},
		{"卡片宽度值非法", func(p *Props) { p.CardWidth = "260px;}" }, "无效的卡片宽度"},
		{"宽高比不在档位", func(p *Props) { p.AspectRatio = "21:9" }, "无效的宽高比"},
		{"自动播放过短", func(p *Props) { p.Autoplay = 0.2 }, "自动播放间隔"},
		{"自动播放过长", func(p *Props) { p.Autoplay = 61 }, "自动播放间隔"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := &Props{Items: itemsOf(2), Radius: "900px", AspectRatio: "4:3"}
			c.mut(p)
			err := validateExtra(p, "n1")
			if err == nil || !strings.Contains(err.Error(), c.wants) {
				t.Fatalf("应报 %q，实际 %v", c.wants, err)
			}
			if errors.Is(err, core.ErrIncompleteNode) {
				t.Fatalf("普通非法值不该被当成「未完成」：%v", err)
			}
		})
	}
}

func TestValidateExtraAcceptsFullConfig(t *testing.T) {
	p := &Props{
		Items:       itemsOf(3),
		Radius:      "900px",
		ArcSpan:     "150deg",
		CardWidth:   "240px",
		Gap:         "12px",
		CardRadius:  "16px",
		AspectRatio: "16:9",
		Autoplay:    4,
		Label:       "精选作品",
	}
	if err := validateExtra(p, "n1"); err != nil {
		t.Fatalf("合法配置被拒: %v", err)
	}
}

// TestCompileCSSArcLayoutRules 守弧排布的四条关键契约：旋转角由「相对位置 × 每步张角」算、
// 枢轴在卡片下方弧半径处、舞台高度与头部留白来自构建期变量、就绪态舞台才定高。
func TestCompileCSSArcLayoutRules(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Items: itemsOf(5), Radius: "1100px", ArcSpan: "120deg", CardWidth: "260px", Gap: "16px", AspectRatio: "4:3"}, &b)
	out := b.String()

	for _, want := range []string{
		"transform: rotate(calc(var(--ag-off, 0) * var(--sky-ag-step, 12) * 1deg));",
		"transform-origin: 50% calc(50% + var(--sky-ag-radius, 1100px));",
		"--sky-ag-step:",
		"--sky-ag-stage-top:",
		"--sky-ag-stage-h:",
		"--sky-ag-pitch:",
		"[data-ag-ready] .sky-ag-item",
		`[data-ag-ready][data-ag-stacked="1"] .sky-ag-item`,
		"transform: translateY(-20px) scale(1.1);",
		"z-index: 40;",
		"height: var(--sky-ag-stage-h, 420px);",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q:\n%s", want, out)
		}
	}

	// 基态必须是横向滚动行：无 JS 时内容可滚动可达。
	// 选择器按完整形态匹配：就绪态也有一条 .sky-ag-track 规则（绝对定位），不能取错。
	track := cssRuleBody(t, b.String(), ".sky-c-t .sky-ag-track")
	for _, want := range []string{
		"display: flex;",
		"overflow-x: auto;",
		"scroll-snap-type: x mandatory;",
	} {
		if !strings.Contains(track, want) {
			t.Errorf("基态轨道缺少 %q:\n%s", want, track)
		}
	}
	readyTrack := cssRuleBody(t, b.String(), ".sky-c-t[data-ag-ready] .sky-ag-track")
	if !strings.Contains(readyTrack, "position: absolute;") {
		t.Errorf("就绪态轨道应绝对定位在舞台里:\n%s", readyTrack)
	}
}

// TestCompileCSSTokenFallbacks 守令牌兜底：无主题页面里兜底就是真实生效值。
func TestCompileCSSTokenFallbacks(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Items: itemsOf(3), Radius: "900px", CardWidth: "260px", AspectRatio: "4:3"}, &b)
	out := b.String()

	for _, want := range []string{
		"var(--sky-c-border, #e5e7eb)",
		"var(--sky-c-surface, #fff)",
		"var(--sky-c-on-primary, #fff)",
		"var(--sky-c-primary, #2563eb)",
		"var(--sky-c-heading, #000)",
		"var(--sky-border-width, 1px)",
		"var(--sky-space-7, 16px)",
		"var(--sky-fs-sm, 12px)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少令牌兜底 %q:\n%s", want, out)
		}
	}

	// 关节指令：hover 走 hover 桶（包 @media (hover: hover)），触屏等价走 @active。
	if !strings.Contains(out, "@media (hover: hover)") {
		t.Errorf("hover 规则应包在 (hover: hover) 里:\n%s", out)
	}
	if !strings.Contains(out, ".sky-c-t .sky-ag-card:active {") {
		t.Errorf("触屏按压反馈缺失:\n%s", out)
	}
}

func TestCompileCSSEmptyItemsEmitsNothing(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	if out := b.String(); out != "" {
		t.Fatalf("无图片时不该产出样式，实际:\n%s", out)
	}
}

func TestCompileCSSMobileCapsCardWidth(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Items: itemsOf(3), CardWidth: "260px", Radius: "900px", AspectRatio: "4:3"}, &b)
	out := b.String()
	if !strings.Contains(out, "@media (max-width: 767px)") || !strings.Contains(out, "--sky-ag-card-w: min(64vw, 260px);") {
		t.Fatalf("窄视口应把卡片宽度按视口封顶:\n%s", out)
	}
}

// cssRuleBody 取以 suffix 结尾的选择器的最后一个规则体（不含外层大括号）。
func cssRuleBody(t *testing.T, css, suffix string) string {
	t.Helper()
	lines := strings.Split(css, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasSuffix(strings.TrimSpace(line), suffix+" {") {
			start = i
		}
	}
	if start < 0 {
		t.Fatalf("找不到选择器 %q 的规则:\n%s", suffix, css)
	}
	var body []string
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "}" {
			return strings.Join(body, "\n")
		}
		body = append(body, lines[i])
	}
	t.Fatalf("规则 %q 没有闭合:\n%s", suffix, css)
	return ""
}
