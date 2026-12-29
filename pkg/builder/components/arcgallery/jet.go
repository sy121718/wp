package arcgallery

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

// CompileCSS 是对外入口（AdvancedClasses 与测试都用它）。
func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type ItemView struct {
	// Pos 是过滤后的连续位置：弧排角度按它算，必须从 0 起无空洞。
	Pos int

	URL   string
	Image core.ImageCandidates

	Alt string

	Caption string

	HasCaption bool

	IsLink bool

	Href string

	Loading string

	FetchHigh bool
}

type View struct {
	Visible bool

	// InstanceID 是 DOMID 结果：增强脚本用它在同一页里区分多个实例。
	InstanceID string

	Items []ItemView
	Sizes string

	Total int

	// Autoplay 是秒的数字串；空表示不自动播放。
	Autoplay string

	ShowArrows bool

	// DragLabel 是拖动区的无障碍名称（作者内容，空时不输出 aria-label）。
	DragLabel string
}

// BuildView 归一渲染数据。
//
// 空内容有两条路径，分工不同：
//   - 作者没配 items：validateExtra 报 ErrIncompleteNode，预览出占位、发布被挡住；
//   - 运行期过滤后没有可渲染项（例如图片地址失效）：Visible 为假，整块不输出。
func BuildView(nodeID string, p *Props, ctx *core.RenderContext) View {
	v := View{Visible: true, InstanceID: nodeID, ShowArrows: p.ShowArrows, DragLabel: strings.TrimSpace(p.Label)}
	for i := range p.Items {
		it := p.Items[i]
		// URL 原样输出（与 core.imagecarousel 同口径）：安全校验在 validateExtra，
		// 这里只兜住运行期过滤后仍不可用的值。
		if it.URL == "" || !core.IsSafeURL(it.URL) {
			continue
		}
		iv := ItemView{
			Pos:     len(v.Items),
			URL:     it.URL,
			Alt:     it.Alt,
			Caption: it.Caption,
			Loading: "lazy",
		}
		// 显式设置优先级的主图不会消耗自动提名，后续正文区的画廊仍应延迟加载。
		if len(v.Items) == 0 && (ctx == nil || ctx.FirstContentRoot || ctx.HeroImageClaimed == nil) && ctx.ClaimHeroImage(p.Advanced.HideOn) {
			iv.Loading = "eager"
			iv.FetchHigh = true
		}
		iv.HasCaption = strings.TrimSpace(it.Caption) != ""
		if it.Link != "" && core.IsSafeURL(it.Link) {
			iv.IsLink = true
			iv.Href = ctx.ResolveSiteLink(it.Link)
		}
		// 作者没填 alt 时给图注兜底，保证每张图都有可读名称（a11y 硬要求）。
		if strings.TrimSpace(iv.Alt) == "" {
			iv.Alt = strings.TrimSpace(it.Caption)
		}
		v.Items = append(v.Items, iv)
	}
	if len(v.Items) == 0 {
		return View{}
	}
	v.Total = len(v.Items)
	if p.Autoplay > 0 {
		v.Autoplay = strconv.FormatFloat(p.Autoplay, 'f', -1, 64)
	}
	return v
}

// 卡片在手机端由 arcgallery.css 限制到 64vw。相对容器的百分比在 sizes 中按视口估算。
func cardSizes(width string) string {
	width = strings.TrimSpace(cssLength(width, strconv.Itoa(defaultCardWidth)+"px"))
	if n, unit, ok := core.ParseGeometryLength(width); !ok || n <= 0 {
		return core.ImageSizes("100vw", "100vw", "64vw")
	} else if unit == "%" {
		width = strings.TrimSuffix(width, "%") + "vw"
	}
	return core.ImageSizes(width, width, "min(64vw, "+width+")")
}

func (v *View) prepareImages(p *Props, ctx *core.RenderContext) error {
	// 图集长度不定，只调用批量探测器。没有媒体服务或衍生图时保留原图。
	if len(v.Items) == 0 || ctx.AssetBatchProbe == nil {
		return nil
	}
	urls := make([]string, len(v.Items))
	for i := range v.Items {
		urls[i] = v.Items[i].URL
	}
	images, err := ctx.AssetBatchProbe(urls)
	if err != nil {
		return err
	}
	v.Sizes = cardSizes(p.CardWidth)
	for i := range v.Items {
		v.Items[i].Image = images[v.Items[i].URL]
	}
	return nil
}

// DeclareFeatures 声明的属性决定构建期注入哪份增强脚本：data-arcgallery 命中
// 本包登记的 block，其余属性供脚本自身读配置。
func (v View) DeclareFeatures() (attrs, classes []string) {
	if !v.Visible {
		return nil, nil
	}
	attrs = append(attrs, "data-arcgallery")
	if v.Autoplay != "" {
		attrs = append(attrs, "data-ag-autoplay")
	}
	return attrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	// 图集字段优先：填了 itemsField 就按当前实体的图集渲染，手填 items 只作编辑器占位。
	patched, perr := withItemsField(node, ctx)
	if perr != nil {
		return nil, perr
	}
	p, err := core.DecodeNodeProps[Props](patched)
	if err != nil {
		return nil, err
	}

	classes := []string{core.NodeClass(node.ID)}

	view := BuildView(ctx.DOMID(node.ID), &p, ctx)
	if err := view.prepareImages(&p, ctx); err != nil {
		return nil, fmt.Errorf("节点 %s 弧面画廊图片候选: %w", node.ID, err)
	}

	// 先算几何再声明特征：AdvancedClasses 之前落样式，保证「基底先、作者设置后」。
	var compileBase func(string, *Props, *core.CSSBuckets)
	if view.Visible {
		compileBase = CompileCSS
	}
	classes = core.AdvancedClasses(node, &p, ctx, compileBase)

	core.DeclareViewFeatures(&view, ctx)

	if topLevel {
		classes = append(classes, core.SectionClass)
	}

	return &core.NodeView{
		Type:     Type,
		Template: "arcgallery",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}

// withItemsField 在渲染前把「当前实体数组字段」解析成弧面图集项。
//
// 只在构建期改克隆节点：原文档保持作者手填的 items。
func withItemsField(node *core.Node, ctx *core.RenderContext) (*core.Node, error) {
	if node == nil || ctx == nil || ctx.Content == nil || len(node.Props) == 0 {
		return node, nil
	}
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, err
	}
	field := strings.TrimSpace(p.ItemsField)
	if field == "" {
		return node, nil
	}
	raw, err := ctx.Content.ResolveString(field)
	if err != nil {
		return nil, err
	}
	media := core.ParseMediaURLs(raw)
	if len(media) == 0 {
		return node, nil
	}
	items := make([]Item, 0, len(media))
	for _, m := range media {
		items = append(items, Item{URL: m.URL, Alt: m.Alt, Caption: m.Caption})
	}
	return core.WithMediaItems(node, items)
}
