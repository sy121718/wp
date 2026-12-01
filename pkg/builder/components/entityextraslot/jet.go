package entityextraslot

import (
	"fmt"
	"html"
	"strings"

	"go_wp/pkg/builder/components/globalref"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type View struct {
	HasBlock        bool
	IsPlaceholder   bool
	ShowPlaceholder bool
	NodeID          string
	RefID           string
	Reason          string
	PlaceholderText string
}

func resolveBlockID(p Props, ctx *core.RenderContext) string {
	if ctx == nil || ctx.Content == nil {
		return ""
	}
	if field := strings.TrimSpace(p.Field); field != "" {
		v, err := ctx.Content.ResolveString(field)
		if err == nil {
			return strings.TrimSpace(v)
		}
		return ""
	}
	for _, key := range []string{"product.extraBlockId", "article.extraBlockId"} {
		v, err := ctx.Content.ResolveString(key)
		if err == nil && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func compileCSS(id string, _ *Props, b *core.CSSBuckets) {
	if b == nil {
		return
	}
	sel := "." + core.NodeClass(id)
	if err := core.ApplyComponentCSSTmpl(b, sel, entityExtraSlotCSS, nil); err != nil {
		panic(fmt.Sprintf("entityextraslot 组件样式解析失败: %v", err))
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := decodeProps(node)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	blockID := resolveBlockID(p, ctx)
	nodeEsc := html.EscapeString(node.ID)

	if blockID == "" {
		showPlaceholder := ctx != nil && (ctx.AllowIncomplete || ctx.CanvasSlotFrames)
		var classes string
		if showPlaceholder {
			classes = strings.Join(core.AdvancedClasses[Props](node, &p, ctx, compileCSS), " ")
		} else {
			classes = core.NodeClass(node.ID)
		}
		return &core.NodeView{
			Type:     node.Type,
			Template: "entityextraslot",
			NodeID:   node.ID,
			Classes:  classes,
			TopLevel: topLevel,
			V: View{
				HasBlock:        false,
				ShowPlaceholder: showPlaceholder,
				NodeID:          nodeEsc,
				PlaceholderText: "单品附加区块槽位（当前实体未挂载附加区块）",
			},
		}, nil
	}

	ctx.UseBlock(blockID)
	proxyProps, err := json.Marshal(struct {
		BlockID string `json:"blockId"`
	}{BlockID: blockID})
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	proxyNode := &core.Node{ID: node.ID, Type: node.Type, Props: proxyProps}
	frame, err := globalref.BuildReferenceView(proxyNode, topLevel, ctx, "entityextraslot", blockID, nil)
	if err != nil {
		return nil, err
	}
	gv, _ := frame.V.(globalref.View)
	if gv.IsPlaceholder {
		frame.Classes = strings.Join(core.AdvancedClasses[Props](node, &p, ctx, compileCSS), " ")
	} else {
		frame.Classes = strings.Join(core.AdvancedClasses[Props](node, &p, ctx, nil), " ")
	}
	frame.V = View{
		HasBlock:        !gv.IsPlaceholder,
		IsPlaceholder:   gv.IsPlaceholder,
		ShowPlaceholder: gv.IsPlaceholder,
		NodeID:          nodeEsc,
		RefID:           gv.RefID,
		Reason:          gv.Reason,
		PlaceholderText: "附加区块不可用（" + gv.Reason + "）",
	}
	return frame, nil
}
