package voicepulse

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Title      string
	ActiveText string
	PausedText string
	AutoActive bool
	Bars       []int
}

func BuildView(p *Props) View {
	activeText := strings.TrimSpace(p.ActiveText)
	if activeText == "" {
		activeText = "正在拾音 · 点击暂停"
	}
	pausedText := strings.TrimSpace(p.PausedText)
	if pausedText == "" {
		pausedText = "已暂停 · 点击继续"
	}
	bars := make([]int, 15)
	for i := range bars {
		bars[i] = i + 1
	}
	return View{
		Title:      strings.TrimSpace(p.Title),
		ActiveText: activeText,
		PausedText: pausedText,
		AutoActive: p.AutoActive,
		Bars:       bars,
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-voicepulse"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "voicepulse", CompileCSS, BuildView)
}
