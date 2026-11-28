package video

import (
	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	IsEmbed bool

	EmbedSrc string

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

	// Title 是 iframe 的无障碍标题；词库缺词时为空，模板里的中文兜底文案接管。
	Title string
}

// KeyTitle 是 iframe 标题的词条 key：短 key、无层级分隔符。
const KeyTitle = "videoembed"

// ApplyI18n 只在词库给出译文时填充 Title。项目里的取词函数缺词时会回退到
// key 或空串，两种情况都保持 Title 为空，由模板的中文兜底输出。
func (v *View) ApplyI18n(text func(key, fallback string) string) {
	if v == nil || text == nil {
		return
	}
	if label := text(KeyTitle, ""); label != "" && label != KeyTitle {
		v.Title = label
	}
}

func BuildView(p *Props) View {
	v := View{
		Poster:        p.Poster,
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
