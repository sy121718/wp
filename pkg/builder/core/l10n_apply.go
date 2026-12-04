package core

import (
	"strings"

	"go_wp/pkg/l10n"
)

// L10nEntityPath 构造实体内节点的槽位前缀。
func L10nEntityPath(nodeID string) string {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return ""
	}
	return l10n.JoinPath("node", nodeID)
}

// ApplyL10n 用冻结快照里的生效译文覆盖节点的可译槽位。
// 只读已审值：草稿不进入渲染；无快照或实体缺失时原样返回。
func ApplyL10n(node *Node, ctx *RenderContext) (*Node, error) {
	if node == nil || ctx == nil || ctx.L10n == nil || len(node.Props) == 0 {
		return node, nil
	}
	ref := ctx.CurrentEntity()
	if ref.Empty() {
		return node, nil
	}
	ctx.RecordL10nEntity(ref.Type, ref.ID)
	propsType, ok := PropsType(node.Type)
	if !ok {
		return node, nil
	}
	nodeID := node.ID
	if ctx.InBlockEntity() {
		// 块内节点在渲染期带克隆前缀，槽位按块文档里的原始 ID 存放。
		nodeID = OriginalBlockNodeID(node.ID)
	}
	prefix := L10nEntityPath(nodeID)
	if prefix == "" {
		return node, nil
	}
	slots, err := l10n.SlotsOf(node.Type, prefix, propsType, []byte(node.Props))
	if err != nil || len(slots) == 0 {
		return node, err
	}
	bound := node.BoundPaths()
	values := make(map[string]string, len(slots))
	for _, slot := range slots {
		// 已审生效值优先：源文改动只让译文进入 stale 待复核状态，正式构建继续输出已审译文；
		// 只有没有已审值（missing）时才回退主语言原文。
		text := ctx.L10n.Text(ref.Type, ref.ID, slot.Path, ctx.Lang)
		if strings.TrimSpace(text) == "" || text == slot.Text {
			continue
		}
		rel := strings.TrimPrefix(slot.Path, prefix+string(l10n.PathSeparator))
		if rel == "" || rel == slot.Path {
			continue
		}
		if bound[rel] {
			continue
		}
		values[rel] = text
	}
	if len(values) == 0 {
		return node, nil
	}
	props, changed, err := l10n.SetSlots([]byte(node.Props), values)
	if err != nil || !changed {
		return node, err
	}
	cp := *node
	cp.Props = props
	return &cp, nil
}
