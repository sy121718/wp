package image

import (
	"cmp"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/storage/upload"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	// Src 是桌面图，也是没有 source 命中时的兜底。
	Src string

	// 平板 / 手机各自的替代图；为空即不输出该 <source>，由 img 兜底。
	// Srcset 是该端自己的尺寸变体（含裸 URL 兜底），不跨端合并。
	HasPicture                bool
	TabletSrc                 string
	TabletSrcset              string
	TabletSizes               string
	TabletWidth, TabletHeight int
	MobileSrc                 string
	MobileSrcset              string
	MobileSizes               string
	MobileWidth, MobileHeight int

	Alt string

	Title string

	Class string

	IsEager bool

	Skeleton bool

	Srcset string

	Sizes string

	// 有窄屏替代图时桌面候选放在 source。其余情况都由 img 保留完整的 JPEG 回退。
	ImgSrcset string
	WebPURL   string

	FetchHigh bool
	FetchLow  bool

	// Width/Height 是原图固有尺寸（来自 AssetProbe）：输出 <img width height> 消除 CLS。
	Width  int
	Height int

	IsLightbox bool

	CloseIcon  string
	CloseLabel string

	IsLink bool

	Link string

	TargetBlank bool

	RelNofollow bool

	Caption string
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.IsLightbox {
		attrs = append(attrs, "data-sky-lightbox-open", "data-sky-lightbox-close")
	}
	return attrs, nil
}

// BuildView 解析图片内容与显示选项，页面锚点及灯箱身份由 Jet 输出。
func BuildView(p *Props, class string, content core.ContentResolver, defaults core.ImageDefaults, probe func(string) []core.AssetVariant, siteLink func(string) string) (View, error) {

	// 桌面图同时是回退：CMS 绑定覆盖桌面端，只设了窄屏图时由 Base 兜底。
	desktop := p.Src.Desktop
	if p.Binding != nil && p.Binding.Field != "" {
		if content == nil {
			return View{}, fmt.Errorf("%w，无法解析绑定 %q", core.ErrContentResolverRequired, p.Binding.Field)
		}
		v, err := content.ResolveString(p.Binding.Field)
		if err != nil {
			return View{}, fmt.Errorf("解析绑定 %q 失败: %w", p.Binding.Field, err)
		}
		if v != "" {
			desktop = v
		} else if p.Binding.Fallback != "" {
			desktop = p.Binding.Fallback
		}
	}
	raw := desktop
	if strings.TrimSpace(raw) == "" {
		raw = p.Src.Base()
	}
	src := safeSrc(raw)
	if src == "" {
		if strings.TrimSpace(raw) != "" {
			return View{}, fmt.Errorf("图片地址必须提供完整 HTTP(S) 地址；本地媒体需配置媒体基址")
		}
		return View{}, fmt.Errorf("图片地址为空")
	}

	attrs := core.ResolveImageLoading(p.Loading, defaults)
	fp := core.ResolveFetchPriority(p.FetchPriority)

	v := View{
		Src:       src,
		Alt:       resolveImageAlt(p, content),
		Title:     p.Title,
		Class:     class,
		IsEager:   attrs.IsEager,
		Skeleton:  attrs.Skeleton,
		FetchHigh: fp.High,
		FetchLow:  fp.Low,
		Caption:   p.Caption,
	}

	// 只有宽度描述符候选才需要 sizes。各端构图可以不同，不能借用其他端的比例。
	main := probeOf(probe, src)
	v.Srcset, v.Width, v.Height = main.Srcset, main.Width, main.Height
	v.TabletSrc, v.MobileSrc = safeSrc(p.Src.Tablet), safeSrc(p.Src.Mobile)
	v.HasPicture = v.TabletSrc != "" || v.MobileSrc != ""
	tablet, mobile := probeOf(probe, v.TabletSrc), probeOf(probe, v.MobileSrc)
	v.TabletSrcset, v.TabletWidth, v.TabletHeight = cmp.Or(tablet.Srcset, v.TabletSrc), tablet.Width, tablet.Height
	v.MobileSrcset, v.MobileWidth, v.MobileHeight = cmp.Or(mobile.Srcset, v.MobileSrc), mobile.Width, mobile.Height
	if main.Srcset != "" || tablet.Srcset != "" || mobile.Srcset != "" {
		sizes := sizesFor(p)
		if main.Srcset != "" {
			v.Sizes = sizes
		}
		if tablet.Srcset != "" {
			v.TabletSizes = sizes
		}
		if mobile.Srcset != "" {
			v.MobileSizes = sizes
		}
	}
	if !v.HasPicture {
		v.ImgSrcset = v.Srcset
		if main.WebPURL != "" && v.Sizes == imageSizes && fullWidthImage(p) {
			v.WebPURL = main.WebPURL
		}
	}

	switch {
	case p.ClickAction == "lightbox":
		v.IsLightbox = true
	case p.ClickAction == "link" && p.Link != "":
		v.IsLink = true

		v.Link = core.SiteLinkOrSame(siteLink, p.Link)
		v.TargetBlank = p.LinkTarget == "blank"
		v.RelNofollow = p.LinkRel == "nofollow"
	}

	if v.IsLightbox {
		if svg, ok := core.IconSVGClass("x", "sky-lightbox-close-icon"); ok {
			v.CloseIcon = svg
		}
	}
	return v, nil
}

// imageSizes 是未配置响应式宽度时的缺省 sizes（容器满宽）。
const imageSizes = "100vw"

// 未知宽度也会估算为 100vw，不能据此强制选用最大档。
func fullWidthImage(p *Props) bool {
	for i := range 3 {
		switch p.Advanced.Width.Effective(i) {
		case "", "100%", imageSizes:
		default:
			return false
		}
		if limit := p.Advanced.MaxWidth.Effective(i); limit != "" && limit != "none" {
			return false
		}
	}
	return true
}

// 父容器尺寸未知时，百分比按视口估计。不能把内容关键字直接交给 sizes。
type slotLength struct {
	number     float64
	unit, text string
}

func slotSize(value string) slotLength {
	n, unit, ok := core.ParseGeometryLength(value)
	if !ok || n < 0 {
		return slotLength{}
	}
	if unit == "%" {
		unit, value = "vw", strings.TrimSuffix(value, "%")+"vw"
	}
	return slotLength{n, unit, value}
}

func smallerSize(width, limit slotLength) slotLength {
	if limit.text == "" {
		return width
	}
	if width.unit == limit.unit {
		if width.number < limit.number {
			return width
		}
		return limit
	}
	return slotLength{text: "min(" + width.text + ", " + limit.text + ")"}
}

// width 和 max-width 分别级联；像素宽度还受 core.geometryDeclarations 的 100% 封顶。
func sizesFor(p *Props) string {
	if p == nil {
		return imageSizes
	}
	viewport := slotLength{100, "vw", imageSizes}
	size := func(i int) string {
		width := slotSize(p.Advanced.Width.Effective(i))
		limit := slotSize(p.Advanced.MaxWidth.Effective(i))
		if width.text == "" {
			width = viewport
		} else if width.unit == "px" {
			width, limit = viewport, smallerSize(width, limit)
		}
		slot := smallerSize(width, limit).text
		if floor := slotSize(p.Advanced.MinWidth.Effective(i)); floor.number > 0 {
			if floor.unit == "px" {
				floor = smallerSize(viewport, floor)
			}
			slot = "max(" + floor.text + ", " + slot + ")"
		}
		return slot
	}
	d, t, m := size(0), size(1), size(2)
	out := d
	if t != d {
		out = "(max-width: 1024px) " + t + ", " + out
	}
	if m != t {
		out = "(max-width: 767px) " + m + ", " + out
	}
	return out
}

// safeSrc 归一媒体地址并拒绝危险协议：手填值不能进 src。
func safeSrc(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u := upload.StorageURL(raw)
	if !core.IsSafeURL(u) {
		return ""
	}
	return u
}

type probeInfo struct {
	Srcset  string
	WebPURL string
	Width   int
	Height  int
}

// 原图尺寸优先。没有完整的原图宽高时，退到同一端最大的完整候选。
func probeOf(probe func(string) []core.AssetVariant, u string) probeInfo {
	if probe == nil || u == "" {
		return probeInfo{}
	}
	refs := probe(u)
	parts := make([]string, 0, len(refs))
	seen := make(map[int]bool, len(refs))
	var info probeInfo
	var largest core.AssetVariant
	var originalWidth, originalHeight int
	for _, ref := range refs {
		if originalWidth == 0 && ref.OriginalWidth > 0 && ref.OriginalHeight > 0 {
			originalWidth, originalHeight = ref.OriginalWidth, ref.OriginalHeight
		}
		if ref.Width <= 0 || seen[ref.Width] {
			continue
		}
		src := safeSrc(ref.URL)
		if src == "" {
			continue
		}
		seen[ref.Width] = true
		if ref.Width > largest.Width {
			largest = ref
		}
		if ref.Width > info.Width && ref.Height > 0 {
			info.Width, info.Height = ref.Width, ref.Height
		}
		parts = append(parts, fmt.Sprintf("%s %dw", src, ref.Width))
	}
	if originalWidth > 0 {
		info.Width, info.Height = originalWidth, originalHeight
	}
	if largest.Width == info.Width && largest.Height == info.Height &&
		strings.HasSuffix(largest.WebPURL, ".webp") && core.IsSafeMediaURL(largest.WebPURL) {
		info.WebPURL = safeSrc(largest.WebPURL)
	}
	info.Srcset = strings.Join(parts, ", ")
	return info
}

func resolveImageAlt(p *Props, content core.ContentResolver) string {
	if p == nil {
		return ""
	}
	if alt := strings.TrimSpace(p.Alt); alt != "" {
		return alt
	}
	if p.AltBinding == nil || strings.TrimSpace(p.AltBinding.Field) == "" || content == nil {
		return ""
	}
	v, err := content.ResolveString(p.AltBinding.Field)
	if err != nil {
		return ""
	}
	if s := strings.TrimSpace(v); s != "" {
		return s
	}
	return strings.TrimSpace(p.AltBinding.Fallback)
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeNodeProps[Props](node)
	if err != nil {
		return nil, err
	}

	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	classStr := strings.Join(classes, " ")

	view, err := BuildView(&p, classStr, ctx.Content, ctx.ImageDefaults, ctx.AssetProbe, ctx.ResolveSiteLink)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	// 页面首个足够大的首屏图自动 eager + fetchpriority=high（作者显式配置优先）。
	if ctx != nil && ctx.HeroImageClaimed != nil && !*ctx.HeroImageClaimed && view.Width >= 600 &&
		strings.TrimSpace(p.Loading) == "" && strings.TrimSpace(p.FetchPriority) == "" {
		view.IsEager = true
		view.FetchHigh = true
		view.Skeleton = false
		*ctx.HeroImageClaimed = true
	}

	core.DeclareViewFeatures(&view, ctx)
	if view.IsLightbox {
		view.CloseLabel = ctx.Text("navActClose", "关闭")
	}
	if view.Skeleton {
		view.Class = core.ImageSkeletonClass(classStr, true)
		core.AddImageSkeletonCSS(ctx.CSS)
	}

	return &core.NodeView{
		Type:     Type,
		Template: "image",
		NodeID:   node.ID,
		Classes:  classStr,
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
