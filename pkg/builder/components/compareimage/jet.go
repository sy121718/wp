package compareimage

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	// Before/After 是归一后的图片地址；两者都可用才产出视图。
	BeforeSrc, AfterSrc   string
	Before, After         core.ImageCandidates
	BeforeHigh, AfterHigh bool
	Sizes                 string

	BeforeAlt, AfterAlt     string
	BeforeLabel, AfterLabel string

	// Pos 是夹紧后的初始分隔位置（0~100 的整数串）：
	// 模板用它同时写 range 的 value 与根节点的 --sky-ci-pos。
	Pos string
}

// BuildView 归一渲染数据，并把初始位置夹紧到 0~100。
//
// 缺图与坏地址都返回 core.ErrIncompleteNode：预览按未完成占位、发布被挡住。
// 校验路径（Validate）已经拦在前面，这里兜住「不经过 Validate 的渲染入口」——
// 绑定结果、扩展注入的节点同样会走到这条路径。
func BuildView(p *Props) (View, error) {
	before, after := strings.TrimSpace(p.BeforeSrc), strings.TrimSpace(p.AfterSrc)
	for _, s := range []struct{ name, url string }{
		{"处理前图片", before},
		{"处理后图片", after},
	} {
		if s.url == "" {
			return View{}, fmt.Errorf("%w: 前后对比需要处理前与处理后两张图片", core.ErrIncompleteNode)
		}
		if !core.IsSafeURL(s.url) {
			return View{}, fmt.Errorf("%w: %s地址不可用: %q", core.ErrIncompleteNode, s.name, s.url)
		}
	}
	return View{
		BeforeSrc:   before,
		AfterSrc:    after,
		BeforeAlt:   strings.TrimSpace(p.BeforeAlt),
		AfterAlt:    strings.TrimSpace(p.AfterAlt),
		BeforeLabel: strings.TrimSpace(p.BeforeLabel),
		AfterLabel:  strings.TrimSpace(p.AfterLabel),
		Pos:         strconv.Itoa(clampPos(p.InitialPos)),
	}, nil
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 登记增强脚本的触发属性。
func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-compare-image"}, nil
}

// 两张图都铺满整个组件。懒加载时浏览器取实际布局宽度，首屏和不支持 auto 的浏览器用这里的估计值。
func compareSizes(p *Props) string {
	slot := func(index int) string {
		width := strings.TrimSpace(p.Advanced.Width.Effective(index))
		if width == "" {
			width = strings.TrimSpace(p.MaxWidth)
		}
		if width == "" {
			width = defaultMaxWidth
		}
		n, unit, ok := core.ParseGeometryLength(width)
		if !ok || n <= 0 {
			return "100vw"
		}
		if unit == "%" {
			return strings.TrimSuffix(width, "%") + "vw"
		}
		if unit == "vw" {
			return width
		}
		return "min(100vw, " + width + ")"
	}
	return core.ImageSizes(slot(0), slot(1), slot(2))
}

func (v *View) prepareImages(p *Props, ctx *core.RenderContext) error {
	if ctx.AssetBatchProbe != nil {
		images, err := ctx.AssetBatchProbe([]string{v.BeforeSrc, v.AfterSrc})
		if err != nil {
			return err
		}
		v.Before, v.After = images[v.BeforeSrc], images[v.AfterSrc]
	} else {
		v.Before = core.ProbeImage(ctx.AssetProbe, v.BeforeSrc)
		v.After = core.ProbeImage(ctx.AssetProbe, v.AfterSrc)
	}
	if v.Before.Srcset != "" || v.After.Srcset != "" {
		v.Sizes = compareSizes(p)
	}
	// 首屏仅让分隔线初始位置下露出更多的那张图竞争全页唯一的优先名额。
	if (ctx.FirstContentRoot || ctx.HeroImageClaimed == nil) && ctx.ClaimHeroImage(p.Advanced.HideOn) {
		v.BeforeHigh = p.InitialPos >= 50
		v.AfterHigh = !v.BeforeHigh
	}
	return nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view, err := BuildView(&p)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	if err := view.prepareImages(&p, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s 对比图候选: %w", node.ID, err)
	}
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "compareimage", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
