package scramble

import (
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type View struct {
	Tag         string
	Initial     string
	PhrasesJSON string
	SpeedMs     int
	IntervalMs  int
	Loop        bool
	ShowCursor  bool
	Mode        string
}

func BuildView(p *Props) View {
	tag := strings.TrimSpace(p.Tag)
	if tag == "" {
		tag = "h2"
	}
	phrases := splitPhrases(p.Phrases)
	if len(phrases) == 0 {
		phrases = []string{"文字解码"}
	}
	speed := p.SpeedMs
	if speed < 200 {
		speed = 700
	}
	interval := p.IntervalMs
	if interval < 800 {
		interval = 2800
	}
	rawJSON, err := json.Marshal(phrases)
	phrasesJSON := "[]"
	if err == nil {
		phrasesJSON = string(rawJSON)
	}

	mode := strings.TrimSpace(p.Mode)
	if mode == "scramble" {
		mode = ""
	}
	return View{
		Tag:         tag,
		Initial:     phrases[0],
		PhrasesJSON: phrasesJSON,
		SpeedMs:     speed,
		IntervalMs:  interval,
		Loop:        p.Loop,
		ShowCursor:  p.ShowCursor,
		Mode:        mode,
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-scramble"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "scramble", CompileCSS, BuildView)
}
