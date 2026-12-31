package core

import "regexp"

var cardTint = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// 只包裹编译器内置的媒体条件和已过校验的动效声明。保留局部样式的去重与增量编译行为。
func (b *CSSBuckets) motionRule(condition, sel string, decls []string) {
	b.scopedMotionRule("", condition, sel, decls)
}

func (b *CSSBuckets) scopedMotionRule(media, condition, sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	rule := condition + " {\n" + sel + " {\n" + indentDecl(decls) + "}\n}"
	if condition == stageActive {
		rule = "@supports (animation-timeline: view()) {\n" + rule + "\n}"
	}
	if media != "" {
		rule = media + " {\n" + rule + "\n}"
	}
	if !b.seenRule("local\x00"+BreakpointDesktop, rule) {
		b.local.desktop = append(b.local.desktop, rule)
	}
}

// AddLocalReducedMotion 为需要静态布局的动效提供组件局部降级。
func (b *CSSBuckets) AddLocalReducedMotion(sel string, decls []string) {
	b.motionRule("@media (prefers-reduced-motion: reduce)", sel, decls)
}

const motionPreference = "(prefers-reduced-motion: no-preference)"
const fullMotion = "@media " + motionPreference
const hoverMotion = "@media (hover: hover) and " + motionPreference
const stageActive = "@container style(--sky-scroll-stage: 1)"

// 舞台只作用于单个内容容器。布局与轨道都依赖同一个祖先标记，取消舞台或缺少时间线支持时正文回到普通文档流。
func compileScrollStage(sel string, b *CSSBuckets) {
	b.motionRule(fullMotion, sel, []string{"view-timeline-name: --sky-section", "--sky-scroll-stage: 1"})
	b.AddLocalReducedMotion(sel+sel, []string{"min-height: auto"})
	stage := sel + " > :only-child"
	b.motionRule(stageActive, stage, []string{"display: grid", "grid-template-columns: minmax(0, 1fr)", "position: sticky", "top: 0", "min-height: 100vh", "overflow: clip", "isolation: isolate", "align-items: center", "justify-items: center"})
	b.motionRule(stageActive, stage+" > :not(.sky-bg-layer)", []string{"grid-area: 1 / 1"})
	// 键盘移入未滚到的正文时立即露出目标，避免聚焦在透明层内。
	b.motionRule(stageActive, stage+" > :focus-within", []string{"animation: none", "opacity: 1", "transform: none", "z-index: 3"})
}

func compileCardGlow(sel string, p InteractionProps, b *CSSBuckets) {
	tint := "var(--sky-c-primary, " + glowColorFallback + ")"
	if cardTint.MatchString(p.HoverTint) {
		tint = p.HoverTint
	}
	active := sel + ":has(:focus-visible)"
	b.AddLocal(BreakpointDesktop, sel, []string{"--sky-card-light: " + tint, "isolation: isolate"})
	b.AddLocal(BreakpointDesktop, sel+"::after", []string{"content: ''", "position: absolute", "inset: 0", "z-index: 1", "pointer-events: none", "border-radius: inherit", "opacity: 0", "background: radial-gradient(ellipse at 50% 0%, color-mix(in srgb, var(--sky-card-light) 34%, transparent), transparent 70%)"})
	light := []string{"outline: 1px solid var(--sky-card-light)", "box-shadow: 0 26px 70px -28px color-mix(in srgb, var(--sky-card-light) 85%, transparent)"}
	b.AddLocal(BreakpointDesktop, active, light)
	b.AddLocalHover(sel+":hover", light)
	b.AddLocalHover(sel+":hover::after", []string{"opacity: 1"})
	b.AddLocal(BreakpointDesktop, active+"::after", []string{"opacity: 1"})
	b.motionRule(fullMotion, sel+"::after", []string{"transition: opacity .35s ease-out"})
	if p.HoverEffect == "card-glow" {
		b.motionRule(fullMotion, sel+" > .sky-bg-media img", []string{"transition: transform .7s cubic-bezier(.22,.61,.36,1)"})
		b.motionRule(hoverMotion, sel+":hover > .sky-bg-media img", []string{"transform: scale(1.05)"})
		b.motionRule(fullMotion, active+" > .sky-bg-media img", []string{"transform: scale(1.05)"})
	}
}
