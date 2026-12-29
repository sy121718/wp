package core

// NodeView 是组件渲染后的中立视图，供模板组合使用。
//
// 它只承载展示事实，不引用工具私有类型；通用组件与业务扩展都返回它。
// BgLayer 是容器的一层背景（图片/轮播/视频）。放 core 是为了让模板能直接
// 读 NodeView 的扁平字段，不依赖具体组件的 View 类型。
type BgLayer struct {
	IsEager, FetchHigh, FetchLow bool
	Device                       string
	Kind                         string

	Image string

	Slides []string

	Video  string
	Poster string

	Interval string
}

type NodeView struct {
	Type     string
	Template string
	NodeID   string
	Classes  string
	TopLevel bool
	Props    any
	Children []*NodeView

	V any

	Tag   string
	Attrs string

	// VariantAttrs 是商品规格联动用的 data-sky-variant-* 属性串（已转义，模板直接输出）。
	VariantAttrs string
	Text         string
	IconPrefix   string
	IconSuffix   string
	ShapeTop     string
	ShapeBottom  string
	BgLayers     []BgLayer

	SlotFrame *SlotFrame

	// OnRenderFailure 是组件模板执行失败时的唯一错误桥接点。
	//
	// 预览模式记录错误并返回空串，由包装模板继续渲染安全占位；
	// 严格模式抛出 *NodeRenderError。模板不得直接输出内部错误原文。
	OnRenderFailure func(any) string

	// PlaceholderText 是渲染失败占位文案，构建期按当前语言取词后传入模板。
	PlaceholderText string
}

// SlotFrame 是结构槽位的展示事实（画布槽位帧用）。
type SlotFrame struct {
	Slot    string
	Ref     string
	RefKind string
	NodeID  string
}

// NodeViewFunc 是内置组件与应用扩展共用的视图构建签名。
type NodeViewFunc func(node *Node, topLevel bool, ctx *RenderContext) (*NodeView, error)
