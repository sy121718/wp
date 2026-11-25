package marquee

import (
	"fmt"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"strings"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	PauseOnHover bool

	Tracks [][]*core.NodeView
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	var p Props
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &p); err != nil {
			return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}

	view := View{PauseOnHover: p.PauseOnHover}
	for index := range 2 {
		trackCtx := ctx.RepeatedCopy(node, index)
		track, err := trackCtx.BuildChildren(node.Children)
		if err != nil {
			return nil, err
		}
		view.Tracks = append(view.Tracks, track)
	}

	classes, customID := core.AdvancedClasses(node, &p, ctx)
	CompileCSS(node.ID, &p, ctx.CSS)

	return &core.NodeView{
		Type:     Type,
		Template: "marquee",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		CustomID: customID,
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
