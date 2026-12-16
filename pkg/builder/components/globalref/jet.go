package globalref

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/components/slot"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
)

func CompileCSS(id string, b *core.CSSBuckets) {}

type View struct {
	IsPlaceholder bool

	NodeID string

	Reason string

	RefID string

	Slot string
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	blockID, err := BlockIDOf(node)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	ctx.UseBlock(blockID)
	frame, err := BuildReferenceView(node, topLevel, ctx, "globalref", blockID, nil)
	if err != nil {
		return nil, err
	}
	p, err := decodeProps(node)
	if err != nil {
		return nil, err
	}
	frame.Classes = strings.Join(core.AdvancedClasses[globalrefProps](node, &p, ctx, nil), " ")
	return frame, nil
}

// BuildReferenceView 共用引用块的展开、降级和节点包装；结构槽位另给画布标记。
func BuildReferenceView(node *core.Node, topLevel bool, ctx *core.RenderContext, template, blockID string, slot *core.SlotFrame) (*core.NodeView, error) {
	for _, id := range ctx.BlockStack {
		if id == blockID {
			return nil, fmt.Errorf("节点 %s: 全局块循环引用（%s → %s）", node.ID, strings.Join(ctx.BlockStack, " → "), blockID)
		}
	}
	if len(ctx.BlockStack) >= core.MaxBlockExpandDepth {
		return nil, fmt.Errorf("节点 %s: 全局块嵌套超过 %d 层上限", node.ID, core.MaxBlockExpandDepth)
	}

	view, roots, removed, err := buildView(node, ctx.Block, ctx)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	// 被接口显隐剔除的节点不计入输出树，但展开工作量仍记入节点预算，
	// 避免「隐藏分支」成为绕过 MaxExpandedNodes 的放大器。
	if ctx != nil && ctx.NodeBudget != nil {
		for i := 0; i < removed; i++ {
			if berr := ctx.NodeBudget.Take(); berr != nil {
				return nil, fmt.Errorf("节点 %s: %w", node.ID, berr)
			}
		}
	}
	frame := &core.NodeView{
		Type: node.Type, Template: template, NodeID: node.ID,
		Classes: core.NodeClass(node.ID), TopLevel: topLevel,
	}
	if view.IsPlaceholder {
		if slot != nil {
			view.Slot = slot.Slot
		}
		if err := ctx.RefFailed(core.RefFailure{
			NodeID: node.ID, NodeType: node.Type, BlockID: blockID, Slot: view.Slot, Reason: view.Reason,
		}); err != nil {
			return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
		}
		frame.V = view
		return frame, nil
	}

	// BuildView 已克隆解析器返回的树，默认值只补到副本上。
	if err := core.ApplyNodeDefaultsDeep(roots); err != nil {
		return nil, err
	}
	ctx.BlockStack = append(ctx.BlockStack, blockID)
	defer func() { ctx.BlockStack = ctx.BlockStack[:len(ctx.BlockStack)-1] }()
	// 展开后的节点属于块实体：组件槽位按块 ID 寻址，不与宿主页面混淆。
	restoreEntity := ctx.EnterEntity(l10n.EntityRef{Type: l10n.EntityBlock, ID: blockID})
	defer restoreEntity()
	frame.Children, err = ctx.BuildChildren(roots)
	if err != nil {
		return nil, err
	}
	frame.V = view
	if ctx.CanvasSlotFrames {
		frame.SlotFrame = slot
	}
	return frame, nil
}

// 覆盖形状边界常量在 globalref.go（校验与渲染共用一份）。

// BuildView 解析引用块并克隆展开。
//
// 实例覆盖（overrides）：引用节点可携带「块内原始节点 ID → 字段名 → 文本」的覆盖表，
// 克隆后仅对目标组件 Translatable 白名单内的字段生效 —— 引用方改文案不改主块，
// 主块升级后非覆盖字段自动跟随。字段不在白名单或节点不存在的条目静默丢弃
// （编辑器只暴露合法覆盖点，越界值多半来自改版后的旧文档），渲染不中断。
func BuildView(node *core.Node, block core.BlockResolver) (View, []*core.Node, error) {
	view, roots, _, err := buildView(node, block, nil)
	return view, roots, err
}

// buildView 是 BuildView 的内部形态：额外拿到 ctx 以记录被显隐剔除节点的预算。
func buildView(node *core.Node, block core.BlockResolver, ctx *core.RenderContext) (View, []*core.Node, int, error) {
	props, err := decode(node)
	if err != nil {
		return View{}, nil, 0, err
	}

	placeholder := View{IsPlaceholder: true, NodeID: html.EscapeString(node.ID), RefID: props.BlockID}

	if block == nil {
		placeholder.Reason = core.RefReasonResolverMissing
		return placeholder, nil, 0, nil
	}
	roots, err := block.ResolveBlockRoot(props.BlockID)
	if err != nil {

		placeholder.Reason = core.RefDegradeReason(err, core.RefReasonUnavailable)
		return placeholder, nil, 0, nil
	}
	if len(roots) == 0 {

		placeholder.Reason = core.RefReasonEmpty
		return placeholder, nil, 0, nil
	}

	prefix := node.ID + "-b-"
	ids := map[string]string{}
	out := core.CloneNodes(roots, func(id string) string {
		mapped := prefix + id
		ids[id] = mapped
		return mapped
	})

	// 组件接口：始终先从克隆树里摘掉承载节点（块服务保存的块文档都会带一份），
	// 取到定义就用它；没有承载节点时才向解析器询问可选接口。
	extracted, cleaned, xerr := core.ExtractComponentInterface(out)
	if xerr != nil {
		return View{}, nil, 0, xerr
	}
	out = cleaned
	iface := extracted
	if iface == nil {
		if resolver, ok := block.(core.BlockComponentInterfaceResolver); ok {
			if provided, ierr := resolver.ResolveComponentInterface(props.BlockID); ierr != nil {
				return View{}, nil, 0, ierr
			} else {
				iface = provided
			}
		}
	}
	if iface != nil {
		if verr := core.ValidateComponentInterface(iface); verr != nil {
			return View{}, nil, 0, verr
		}
	}

	removed := 0
	if iface != nil {
		out, removed = applyInterfaceParams(out, ids, iface, props.Variant, props.Params)
	}
	// 实例级 Overrides 仍按白名单语义最后叠加，保持旧文档兼容。
	applyOverrides(out, ids, props.Overrides)
	out = injectSlots(out, node.Children, node.ID)
	return View{}, out, removed, nil
}

// injectSlots 把引用实例的子节点树注入全局块内的 core.slot 占位：
// 未命名的子节点进入 default 插槽，Name 命中的子节点进入同名具名插槽。
//
// 每个注入副本都按「引用节点 ID + 插槽序号」换新 ID：页面原节点仍留在动作图里，
// 不换 ID 会被展开文档判成重复 ID；块内可出现多个同名插槽，各自拿到一份独立副本。
func injectSlots(roots []*core.Node, children []*core.Node, refID string) []*core.Node {
	if len(children) == 0 {
		return roots
	}
	byName := map[string][]*core.Node{}
	for _, child := range children {
		if child == nil {
			continue
		}
		name := strings.TrimSpace(child.Name)
		if name == "" {
			name = "default"
		}
		byName[name] = append(byName[name], child)
	}
	occurrence := 0
	var walk func(nodes []*core.Node) []*core.Node
	walk = func(nodes []*core.Node) []*core.Node {
		out := make([]*core.Node, 0, len(nodes))
		for _, n := range nodes {
			if n == nil {
				continue
			}
			name, isSlot, err := slot.NameOf(n)
			if err == nil && isSlot {
				if matches := byName[name]; len(matches) > 0 {
					prefix := refID + "-s" + strconv.Itoa(occurrence) + "-"
					occurrence++
					out = append(out, cloneSlotChildren(matches, prefix)...)
					continue
				}
			}
			if len(n.Children) > 0 {
				n.Children = walk(n.Children)
			}
			out = append(out, n)
		}
		return out
	}
	return walk(roots)
}

// cloneSlotChildren 给注入的插槽子树换一份唯一 ID（节点 ID 上限 64 字符）。
func cloneSlotChildren(children []*core.Node, prefix string) []*core.Node {
	return core.CloneNodes(children, func(id string) string {
		candidate := prefix + id
		if len(candidate) <= 64 {
			return candidate
		}
		keep := 64 - len(prefix)
		if keep < 1 {
			keep = 1
		}
		return prefix + id[:keep]
	})
}

// applyOverrides 把实例覆盖写进克隆树：键是块内**原始**节点 ID，经 ids 映射定位副本；
// 只写目标组件 Translatable 白名单内的文本字段；空值条目 = 显式清除覆盖回主块原文。
func applyOverrides(roots []*core.Node, ids map[string]string, overrides map[string]map[string]string) {
	if len(overrides) == 0 || len(ids) == 0 {
		return
	}
	targets := make(map[*core.Node]map[string]string, len(overrides))
	for _, root := range roots {
		collectOverrideTargets(root, ids, overrides, targets)
	}
	for node, fields := range targets {
		applyFieldOverrides(node, fields)
	}
}

func collectOverrideTargets(node *core.Node, ids map[string]string, overrides map[string]map[string]string, targets map[*core.Node]map[string]string) {
	if node == nil {
		return
	}
	for rawID, fields := range overrides {
		if cloneID, ok := ids[rawID]; ok && cloneID == node.ID {
			targets[node] = fields
		}
	}
	for _, child := range node.Children {
		collectOverrideTargets(child, ids, overrides, targets)
	}
}

func applyFieldOverrides(node *core.Node, fields map[string]string) {
	var props map[string]any
	if len(node.Props) == 0 {
		props = map[string]any{}
	} else if decoded, derr := core.DecodeProps[map[string]any](node.Props); derr != nil {
		return // props 形状异常：丢弃覆盖，主块原文照常渲染。
	} else {
		props = decoded
	}
	changed := false
	for field, value := range fields {
		if _, ok := core.TranslatableFieldMeta(node.Type, field); !ok {
			continue // 白名单外字段：静默丢弃，不注入任意 props。
		}
		if value == "" {
			delete(props, field) // 空值 = 显式清除覆盖。
			changed = true
			continue
		}
		props[field] = value
		changed = true
	}
	if changed {
		if raw, err := json.Marshal(props); err == nil {
			node.Props = raw
		}
	}
}
