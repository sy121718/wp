package brandlogo

import (
	"fmt"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

type View struct {
	IsImage  bool
	ImageSrc string
	Alt      string
	Text     string
	Subtitle string
	HasSub   bool
	Href     string
	IsLink   bool
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

func BuildView(p *Props) View {
	href := strings.TrimSpace(p.Href)
	text := strings.TrimSpace(p.Text)
	alt := strings.TrimSpace(p.ImageAlt)
	if alt == "" {
		alt = text
	}
	if text == "" {
		text = alt
	}
	sub := strings.TrimSpace(p.Subtitle)
	return View{
		IsImage: modeOf(p.Mode) == "image", ImageSrc: strings.TrimSpace(p.ImageSrc), Alt: alt,
		Text: text, Subtitle: sub, HasSub: sub != "",
		Href: href, IsLink: href != "",
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := BuildView(&p)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "brandlogo", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
