package builder

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	jet "go_wp/pkg/view/engine"

	_ "go_wp/pkg/builder/components"
	"go_wp/pkg/builder/components/globalref"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
)

// NodeViewOf 统一构建节点视图，并把子节点接回同一条编译路径。
func NodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	if ctx == nil {
		return nil, errors.New("节点渲染上下文为空")
	}
	ctx.SetChildViewBuilder(nodeViewOf)
	return nodeViewOf(node, topLevel, ctx)
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (view *core.NodeView, err error) {
	if node == nil {
		return nil, errors.New("节点为空")
	}
	if ctx.Context != nil {
		if err := ctx.Context.Err(); err != nil {
			return nil, err
		}
	}
	if berr := ctx.NodeBudget.Take(); berr != nil {
		return nil, berr
	}
	// variantLinked 标记本节点是否绑定商品规格字段：这类节点因空值隐藏后要能被访客撤销。
	var variantLinked bool
	// 引用展开和直接调用同样补齐默认值，但不写回原始文档。
	if node, err = core.NodeWithDefaults(node); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil && ctx.AllowIncomplete && errors.Is(err, core.ErrIncompleteNode) {
			view, err = incompleteViewOf(node, topLevel, ctx), nil
		}
		if err == nil && view != nil {
			view.NodeID = ctx.DOMID(node.ID)
			bindNodeRenderFailure(node, view, ctx)
			// 隐藏节点的 HTML 仍要输出：编辑器靠 data-sky-id 与节点类定位它，
			// 全局隐藏高于组件各断点的显示规则，避免后输出的满宽样式使节点复活。
			// 绑定为空而隐藏的节点用可撤销的类：访客选了带该字段的规格后要能重新显示。
			if node.Hidden && view.Template != "_placeholder" {
				if variantLinked {
					view.Classes = strings.TrimSpace(view.Classes + " sky-hidden-empty")
					if ctx.CSS != nil {
						ctx.CSS.Add(core.BreakpointDesktop, ".sky-hidden-empty", []string{"display: none !important"})
					}
				} else if ctx.CSS != nil {
					ctx.CSS.Add(core.BreakpointDesktop, "."+core.NodeClass(node.ID), []string{"display: none !important"})
				}
			}
		}
	}()

	if ctx.IncompleteNodes[node.ID] {
		return incompleteViewOf(node, topLevel, ctx), nil
	}
	node, err = descriptionReference(node, ctx)
	if err != nil {
		return nil, fmt.Errorf("展开商品描述失败: %w", err)
	}
	buildView, ok := core.LookupViewBuilder(node.Type)
	if !ok {
		return nil, fmt.Errorf("nodeView: 不支持的组件类型 %q", node.Type)
	}
	node, err = core.ApplyL10n(node, ctx)
	if err != nil {
		return nil, err
	}
	var variants []core.VariantBinding
	node, variants, err = applyNodeBindings(node, ctx)
	if err != nil {
		return nil, err
	}
	// 循环副本共享样式类。缺字段的单行不输出该节点，不能用全局样式隐藏其他行。
	if node.Hidden && inItemScope(ctx) {
		return &core.NodeView{Type: node.Type, Template: "_placeholder", NodeID: node.ID}, nil
	}
	if node.Hidden || isLayoutSlotNode(node) {
		defer ctx.SuppressHeroImages()()
	}
	variantLinked = len(variants) > 0
	view, err = buildView(node, topLevel, ctx)
	if err == nil && ctx.CSS.Err() != nil {
		return nil, fmt.Errorf("节点 %s 组件 %q 样式编译失败: %w", node.ID, node.Type, ctx.CSS.Err())
	}
	if err == nil && view == nil {
		return nil, fmt.Errorf("节点 %s 的组件 %q 未返回视图", node.ID, node.Type)
	}
	if err == nil && view != nil {
		// 主题覆盖链在视图构建这一处收口：根节点、递归子节点、集合行与菜单面板
		// 都经这里产出，模板名统一解析，不存在只覆盖根节点的半条链。
		view.Template = ctx.ComponentTemplate(view.Template)
		// 规格联动标记与主题链同一处落地：任一组件绑定商品价格/主图都得到 data-sky-variant-*。
		view.VariantAttrs = variantAttrsOf(variants)
	}
	return view, err
}

func panelRenderer(ctx *core.RenderContext, resolve core.BlockResolver, set *jet.Set) func(string) (string, error) {
	if resolve == nil || set == nil {
		return nil
	}
	return func(blockID string) (string, error) {
		id := strings.TrimSpace(blockID)
		if id == "" {
			return "", nil
		}
		for _, stacked := range ctx.BlockStack {
			if stacked == id {
				return "", fmt.Errorf("菜单悬浮面板引用的块存在循环引用（%s）", id)
			}
		}
		if len(ctx.BlockStack) >= core.MaxBlockExpandDepth {
			return "", fmt.Errorf("菜单悬浮面板的块嵌套超过 %d 层上限", core.MaxBlockExpandDepth)
		}
		node := &core.Node{
			ID:    "navpanel-" + id,
			Props: json.RawMessage(`{"blockId":` + strconv.Quote(id) + `}`),
		}
		view, roots, err := globalref.BuildView(node, resolve)
		if err != nil {
			return "", err
		}
		if view.IsPlaceholder {
			return "", nil
		}
		if derr := core.ApplyNodeDefaultsDeep(roots); derr != nil {
			return "", derr
		}
		ctx.BlockStack = append(ctx.BlockStack, id)
		defer func() { ctx.BlockStack = ctx.BlockStack[:len(ctx.BlockStack)-1] }()
		restoreEntity := ctx.EnterEntity(l10n.EntityRef{Type: l10n.EntityBlock, ID: id})
		defer restoreEntity()
		// 悬浮面板在交互后才显示，不能把其中的商品图当作正文首图。
		defer ctx.SuppressHeroImages()()
		var buf bytes.Buffer
		for _, r := range roots {
			rv, verr := NodeViewOf(r, false, ctx)
			if verr != nil {
				return "", verr
			}
			if verr := renderView(set, ctx, rv, &buf); verr != nil {
				return "", verr
			}
		}
		return buf.String(), nil
	}
}

// bindNodeRenderFailure 为节点视图绑定唯一的渲染失败回调。
func bindNodeRenderFailure(node *core.Node, view *core.NodeView, ctx *core.RenderContext) {
	view.OnRenderFailure = func(caught any) string {
		// 内层已经携带节点身份：原样重抛，不叠加外层节点。
		if _, ok := core.RenderFailureNodeError(caught); ok {
			panic(caught)
		}
		err := core.RenderFailureError(caught)
		nodeID := node.ID
		if view.NodeID != "" {
			nodeID = view.NodeID
		}
		nodeType := node.Type
		if view.Type != "" {
			nodeType = view.Type
		}
		if ctx != nil && ctx.AllowIncomplete {
			logger.Scene("build").
				With("node_id", nodeID).
				With("type", nodeType).
				With("template", view.Template).
				Error(err, "组件渲染失败，已替换为节点占位")
			return ""
		}
		panic(&core.NodeRenderError{
			NodeID: nodeID, NodeType: nodeType, Template: view.Template, Err: err,
		})
	}
	if view.PlaceholderText == "" {
		view.PlaceholderText = "待完善内容"
		if ctx != nil {
			view.PlaceholderText = ctx.Text("wbPrevIncomp", "待完善内容")
		}
	}
}

func renderView(set *jet.Set, ctx *core.RenderContext, root *core.NodeView, w io.Writer) error {
	// 根节点、扩展集合与菜单面板都经同一包装模板，不存在绕过隔离的第二条根渲染路径。
	tpl, err := set.GetTemplate("_nodewrap")
	if err != nil {
		return fmt.Errorf("获取节点包装模板失败: %w", err)
	}
	// 组件模板的取词出口：模板只写短 key 与中文兜底，译文在这里按请求语言注入。
	// 缺词、无取词器或 ctx 为空时由 RenderContext.Text 退回兜底文案。
	vars := jet.VarMap{}
	vars.Set("t", ctx.Text)
	return tpl.ExecuteContext(ctx.Context, w, vars, root)
}
