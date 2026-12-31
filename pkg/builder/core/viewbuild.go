package core

import (
	"fmt"
	"strings"
)

// 视图构建辅助：组件骨架与业务扩展共用，纯渲染，不含业务语义。

func DeclareViewFeatures(view any, ctx *RenderContext) {
	if ctx == nil || ctx.Features == nil {
		return
	}
	declarer, ok := view.(ViewFeatureDeclarer)
	if !ok {
		return
	}
	attrs, classes := declarer.DeclareFeatures()
	ctx.UseAttr(attrs...)
	ctx.UseClass(classes...)
}

// AdvancedClasses 返回节点的类名列表，并按「组件基底 → 作者设置」的顺序编译样式。
// 保留节点标识类（sky-c-<id>）与编译器白名单中的交互标记，不允许用户自定义类名。
//
// 顺序即层叠：两者都用同一个单类名选择器，同特异度下后写者胜。组件基底常带
// `margin: 0; padding: 0` 这类重置，如果排在作者设置之后，作者在「布局」页签
// 调的外距 / 内距会被静默吃掉（页面看起来完全没反应）。所以组件样式必须先落地，
// 再由 CompileAdvanced 覆盖，作者自定义 CSS 在 CompileAdvanced 内部最后。
// 组件不再自己调 CompileCSS，把函数传进来即可。
func AdvancedClasses[P any](node *Node, p *P, ctx *RenderContext, compileCSS func(id string, p *P, b *CSSBuckets)) []string {
	classes := []string{NodeClass(node.ID)}
	if compileCSS != nil {
		compileCSS(node.ID, p, ctx.CSS)
	}
	return compileAdvancedClasses(node, AdvancedOf(p), ctx, classes)
}

func compileAdvancedClasses(node *Node, adv *AdvancedProps, ctx *RenderContext, classes []string) []string {
	if adv != nil {
		explicit := adv.Interaction.Entrance
		ctx.applyMotionDefaults(node, &adv.Interaction)
		if explicit == "" && adv.Interaction.Entrance != "" && ctx.MotionDefaults.Profile != "" {
			// 滚动时间线由进度驱动，单纯缩短时长不能让内容立即可见。
			classes = append(classes, "sky-motion-auto")
			ctx.CSS.AddLocalReducedMotion(".sky-motion-auto.sky-motion-auto", []string{"animation: none"})
		}
		CompileAdvanced(node.ID, adv, ctx.CSS)
		compileMotionParts(node, adv.Interaction, ctx.CSS)
		ctx.compileStagger(node.ID, adv.Interaction)
		if mode := adv.Interaction.PointerEffect; mode != "" && allowedPointerEffect[mode] {
			classes = append(classes, "sky-pointer", "sky-pointer-"+mode)
			ctx.UseClass("sky-pointer")
		}
	}
	return classes
}

func ContentAtomViewOf[P any, V any](
	node *Node,
	topLevel bool,
	ctx *RenderContext,
	typeName, template string,
	compileCSS func(id string, p *P, b *CSSBuckets),
	buildView func(p *P, content ContentResolver) (V, error),
) (*NodeView, error) {
	p, err := DecodeProps[P](node.Props)
	if err != nil {
		return nil, err
	}
	classes := AdvancedClasses(node, &p, ctx, compileCSS)
	view, err := buildView(&p, ctx.Content)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	DeclareViewFeatures(&view, ctx)
	return &NodeView{
		Type:     typeName,
		Template: template,
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}

func AtomViewOf[P any, V any](
	node *Node,
	topLevel bool,
	ctx *RenderContext,
	typeName, template string,
	compileCSS func(id string, p *P, b *CSSBuckets),
	buildView func(p *P) V,
) (*NodeView, error) {
	p, err := DecodeProps[P](node.Props)
	if err != nil {
		return nil, err
	}
	classes := AdvancedClasses(node, &p, ctx, compileCSS)
	view := buildView(&p)

	if aware, ok := any(&view).(ImageLoadingAware); ok && aware.ApplyImageLoading(ctx.ImageDefaults) {
		AddImageSkeletonCSS(ctx.CSS)
	}

	DeclareViewFeatures(&view, ctx)
	return &NodeView{
		Type:     typeName,
		Template: template,
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}

// DecodeNodeProps 解码渲染用的节点属性，并归一富文本媒体引用。
func DecodeNodeProps[P any](node *Node) (P, error) {
	p, err := DecodeProps[P](node.Props)
	if err != nil {
		return p, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	if err := NormalizeRichMediaProps(&p); err != nil {
		return p, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	return p, nil
}

// ApplyScrollReveal 在未显式设置入场时套用当前渲染上下文的默认值。
func (c *RenderContext) ApplyScrollReveal(inter *InteractionProps) {
	if c == nil || inter.DefaultsOff || c.RevealInherit != "on" || c.RevealDefaultEntrance == "" {
		return
	}
	if inter.Entrance != "" || inter.ScrollStory != "" || inter.ScrollReveal != "" {
		return
	}
	inter.Entrance = c.RevealDefaultEntrance
	inter.ScrollReveal = "reveal"
}
