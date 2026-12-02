package video

import (
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	IsEmbed  bool
	IsFacade bool

	EmbedSrc     string
	EmbedPlaySrc string

	Poster string

	Autoplay bool
	Loop     bool
	Muted    bool
	Controls bool

	Preload string

	CaptionsSrc   string
	CaptionsLabel string
	CaptionsLang  string

	Src string
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.IsFacade {
		attrs = append(attrs, "data-video-embed")
	}
	return attrs, nil
}

func BuildView(p *Props) View {
	poster := strings.TrimSpace(p.Poster)
	v := View{
		Poster:        poster,
		Autoplay:      p.Autoplay,
		Loop:          p.Loop,
		Muted:         p.Muted || p.Autoplay,
		Controls:      p.ControlsOrDefault(),
		CaptionsSrc:   p.CaptionsSrc,
		CaptionsLabel: p.CaptionsLabel,
		CaptionsLang:  p.CaptionsLang,
	}

	videoURL := p.URL
	if embedSrc, ok := embedURL(videoURL); ok {
		v.IsEmbed = true
		v.EmbedSrc = embedSrc
		if v.Poster == "" && p.LazyFacade {
			v.Poster = youtubePosterURL(videoURL)
		}
		if v.Poster != "" {
			v.IsFacade = true
			v.EmbedPlaySrc = embedPlayURL(embedSrc)
		}
		return v
	}

	preload := p.Preload
	if preload == "" {
		preload = "metadata"
	}
	v.Preload = preload
	v.Src = videoURL
	return v
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "video", CompileCSS, BuildView)
}
