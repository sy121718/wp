package gallery

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/storage/upload"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Visible bool

	HasLightbox bool

	IsCarousel bool

	FirstEager bool

	Items []ItemView

	CarouselAttr string

	Arrows bool

	Dots bool

	DotItems []DotItem

	Loading string

	IsEager bool

	Skeleton bool

	Class string

	PrevIcon   string
	NextIcon   string
	ShowFilter bool
	FilterCats []FilterCat
	TotalCount int
	CardStyle  string
}

type FilterCat struct {
	Name  string
	Count int
}

type DotItem struct {
	Anchor string

	// Number 是给模板取词的 1 起序号。
	Number string
}

type ItemView struct {
	AnchorID string

	URL string

	Alt string

	Caption string

	HasFigure bool

	IsLightbox bool

	IsLink bool

	Href string

	Loading string

	FetchPriority string

	IsEager bool

	Skeleton bool

	Class string

	FetchHigh     bool
	FetchLow      bool
	Category      string
	EditorialSpan string
}

var editorialSpans = []string{"7", "5", "5", "7", "4", "8"}

func BuildView(nodeID string, p *Props, content core.ContentResolver, siteLink func(string) string) (View, error) {

	if p.Mode == "" {
		p.Mode = LayoutGrid
	}
	mode := p.Mode

	items, fromAuthor, err := resolveSourceContent(p, content)
	if err != nil {
		return View{}, err
	}
	if items == nil {
		return View{}, nil
	}

	cardStyle := strings.TrimSpace(p.CardStyle)
	if mode != LayoutGrid {
		cardStyle = ""
	}
	catIndex := map[string]int{}
	var filterCats []FilterCat
	var hasLightbox bool
	views := make([]ItemView, 0, len(items))
	for i, r := range items {
		iv := buildItemView(p, r, siteLink, fromAuthor)
		if mode == LayoutCarousel {
			iv.AnchorID = "sky-gslide-" + nodeID + "-" + strconv.Itoa(i)
		}
		if cardStyle == "polaroid" && r.Caption != "" {
			iv.HasFigure = true
		}
		if cardStyle == "editorial" {
			iv.EditorialSpan = editorialSpans[i%len(editorialSpans)]
		}
		if p.ShowFilter && mode == LayoutGrid {
			cat := strings.TrimSpace(r.Category)
			if cat != "" {
				iv.Category = cat
				if idx, ok := catIndex[cat]; ok {
					filterCats[idx].Count++
				} else {
					catIndex[cat] = len(filterCats)
					filterCats = append(filterCats, FilterCat{Name: cat, Count: 1})
				}
			}
		}
		hasLightbox = hasLightbox || iv.IsLightbox
		views = append(views, iv)
	}

	v := View{Visible: true, IsCarousel: mode == LayoutCarousel, Items: views, Loading: p.Loading,
		FirstEager:  mode == LayoutCarousel && !p.Carousel.FirstEagerOff,
		CardStyle:   cardStyle,
		HasLightbox: hasLightbox,
		ShowFilter:  p.ShowFilter && mode == LayoutGrid && len(filterCats) > 0,
		FilterCats:  filterCats,
		TotalCount:  len(views)}

	if mode == LayoutCarousel && p.Carousel.Dots {
		v.DotItems = make([]DotItem, 0, len(views))
		for i := range views {
			v.DotItems = append(v.DotItems, DotItem{
				Anchor: views[i].AnchorID,
				Number: strconv.Itoa(i + 1),
			})
		}
	}
	if mode == LayoutCarousel {
		c := p.Carousel
		interval := c.Interval
		if interval == 0 {
			interval = 4000
		}
		v.CarouselAttr = fmt.Sprintf(`data-carousel='{"autoplay":%t,"interval":%d,"infinite":%t,"pauseOnHover":%t,"slidesPerView":{"desktop":%s,"tablet":%s,"mobile":%s}}'`,
			c.Autoplay, interval, c.Infinite, c.PauseOnHover,
			slideNum(c.SlidesPerView.Desktop, 1), slideNum(c.SlidesPerView.Tablet, 1), slideNum(c.SlidesPerView.Mobile, 1))
		v.Arrows = c.Arrows
		v.Dots = c.Dots
	}
	if v.Arrows {
		if svg, ok := core.IconSVGClass("chevron-left", "gallery-arrow-icon"); ok {
			v.PrevIcon = svg
		}
		if svg, ok := core.IconSVGClass("chevron-right", "gallery-arrow-icon"); ok {
			v.NextIcon = svg
		}
	}
	return v, nil
}

func buildItemView(p *Props, r Item, siteLink func(string) string, linkFromAuthor bool) ItemView {
	href := r.Link
	if href != "" && linkFromAuthor {
		href = core.SiteLinkOrSame(siteLink, href)
	}
	if href == "" && strings.TrimSpace(p.DefaultLink) != "" {

		href = core.SiteLinkOrSame(siteLink, p.DefaultLink)
	}

	iv := ItemView{URL: r.URL, Alt: r.Alt, Caption: r.Caption, Loading: r.Loading, FetchPriority: r.FetchPriority}
	switch {
	case p.ClickAction == ClickLightbox && href == "":

		iv.IsLightbox = true
	case (p.ClickAction == ClickLink || r.Link != "") && href != "":
		iv.IsLink = true
		iv.Href = href
	}

	if (p.CaptionMode == CaptionBelow || p.CaptionMode == CaptionHover) && r.Caption != "" {
		iv.HasFigure = true
	}
	return iv
}

func resolveSourceContent(p *Props, content core.ContentResolver) (items []Item, fromAuthor bool, err error) {
	if p.Binding == nil || p.Binding.Field == "" {
		return p.Items, true, nil
	}
	if content == nil {
		return nil, false, core.ErrContentResolverRequired
	}
	v, err := content.ResolveString(p.Binding.Field)
	if err != nil {
		return nil, false, fmt.Errorf("解析绑定 %q 失败: %w", p.Binding.Field, err)
	}
	if v != "" {
		items, err = parseValues(v)
		if err != nil {
			return nil, false, err
		}
		return filterUnsafeItems(items), false, nil
	}
	if p.Binding.Placeholder != "" {
		return filterUnsafeItems([]Item{{URL: p.Binding.Placeholder}}), false, nil
	}
	return nil, false, nil
}

func filterUnsafeItems(items []Item) []Item {
	out := make([]Item, 0, len(items))
	for _, it := range items {
		it.URL = upload.StorageURL(it.URL)
		if it.URL == "" || !core.IsSafeURL(it.URL) {
			continue
		}
		if it.Link != "" && !core.IsSafeURL(it.Link) {
			it.Link = ""
		}
		out = append(out, it)
	}
	return out
}

func (v *View) ApplyImageLoading(d core.ImageDefaults) bool {

	needSkeleton := false
	allEager := true
	for i := range v.Items {
		it := &v.Items[i]
		loading := it.Loading
		if loading == "" {
			loading = v.Loading
		}
		if loading == "" && v.FirstEager && i == 0 {
			loading = "off"
		}
		attrs := core.ResolveImageLoading(loading, d)
		it.IsEager, it.Skeleton = attrs.IsEager, attrs.Skeleton
		it.Class = core.ImageSkeletonClass("", attrs.Skeleton)
		fp := core.ResolveFetchPriority(it.FetchPriority)
		if it.FetchPriority == "" && v.IsCarousel {
			fp.High = i == 0 && v.FirstEager
			fp.Low = i > 0
		}
		it.FetchHigh, it.FetchLow = fp.High, fp.Low
		if attrs.Skeleton {
			needSkeleton = true
		}
		if !attrs.IsEager {
			allEager = false
		}
	}

	v.IsEager = allEager
	v.Skeleton = needSkeleton
	v.Class = core.ImageSkeletonClass("", needSkeleton)
	return needSkeleton
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if !v.Visible {
		return nil, nil
	}
	if v.CarouselAttr != "" {
		attrs = append(attrs, "data-carousel")
	}
	if v.ShowFilter {
		attrs = append(attrs, "data-gallery-filter")
	}
	if v.HasLightbox {
		attrs = append(attrs, "data-lightbox")
		classes = append(classes, "btn", "btn-ghost", "btn-icon")
	}
	return attrs, classes
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeNodeProps[Props](node)
	if err != nil {
		return nil, err
	}

	classes := []string{core.NodeClass(node.ID)}

	view, err := BuildView(ctx.DOMID(node.ID), &p, ctx.Content, ctx.ResolveSiteLink)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}

	core.DeclareViewFeatures(&view, ctx)

	// 组件基底只在不渲染时省略；可见时由 AdvancedClasses 保证「基底先、作者设置后」。
	var compileBase func(string, *Props, *core.CSSBuckets)
	if view.Visible {
		compileBase = CompileCSS
	}
	classes = core.AdvancedClasses(node, &p, ctx, compileBase)

	// 单图或画廊显式配置优先。关闭首图优先时也不自动添加 high。
	if view.FirstEager {
		view.FirstEager = len(view.Items) > 0 && view.Items[0].URL != "" &&
			view.Items[0].Loading == "" && view.Items[0].FetchPriority == "" &&
			view.Loading == "" && ctx.ClaimHeroImage(p.Advanced.HideOn)
	}
	if view.Visible && view.ApplyImageLoading(ctx.ImageDefaults) {
		core.AddImageSkeletonCSS(ctx.CSS)
	}

	return &core.NodeView{
		Type:     Type,
		Template: "gallery",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
