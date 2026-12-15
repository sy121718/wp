package image

import (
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
	HasPicture   bool
	TabletSrc    string
	TabletSrcset string
	MobileSrc    string
	MobileSrcset string

	Alt string

	Title string

	Class string

	IsEager bool

	Skeleton bool

	Srcset string

	Sizes string

	// ImgSrcset 是挂在 img 上的变体：只在没有 <picture> 时才有值。
	// 有 <picture> 时桌面变体进桌面 source，避免 img 与 source 的候选集重叠。
	ImgSrcset string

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

	sizes := sizesFor(p)
	if info := probeOf(probe, src, sizes); info.Srcset != "" {
		v.Srcset, v.Sizes, v.Width, v.Height = info.Srcset, info.Sizes, info.Width, info.Height
	}

	// 三端图：只登记已设置的那几端。每端的尺寸变体各自探测，
	// 桌面变体进 img（无 source 命中时生效），窄屏变体进各自的 source。
	tablet, mobile := safeSrc(p.Src.Tablet), safeSrc(p.Src.Mobile)
	if tablet != "" || mobile != "" {
		v.HasPicture = true
		v.TabletSrc, v.TabletSrcset = tablet, tablet
		v.MobileSrc, v.MobileSrcset = mobile, mobile
		if info := probeOf(probe, tablet, sizes); info.Srcset != "" {
			v.TabletSrcset = info.Srcset
			if v.Sizes == "" {
				v.Sizes = info.Sizes
			}
			if v.Width == 0 && info.Width > 0 {
				v.Width, v.Height = info.Width, info.Height
			}
		}
		if info := probeOf(probe, mobile, sizes); info.Srcset != "" {
			v.MobileSrcset = info.Srcset
			if v.Sizes == "" {
				v.Sizes = info.Sizes
			}
			if v.Width == 0 && info.Width > 0 {
				v.Width, v.Height = info.Width, info.Height
			}
		}
	} else {
		v.ImgSrcset = v.Srcset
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

// sizesFor 按组件三端宽度语义生成 sizes：百分比换算为 vw，px/rem 原样保留。
func sizesFor(p *Props) string {
	if p == nil {
		return imageSizes
	}
	desktop := strings.TrimSpace(p.Advanced.Width.Desktop)
	tablet := strings.TrimSpace(p.Advanced.Width.Tablet)
	mobile := strings.TrimSpace(p.Advanced.Width.Mobile)
	if tablet == "" {
		tablet = desktop
	}
	if mobile == "" {
		mobile = tablet
	}
	toSize := func(raw string) string {
		v := strings.TrimSpace(raw)
		if v == "" {
			return "100vw"
		}
		if strings.HasSuffix(v, "%") {
			if v == "100%" {
				return "100vw"
			}
			return strings.TrimSuffix(v, "%") + "vw"
		}
		if core.IsSafeCSSValue(v) {
			return v
		}
		return "100vw"
	}
	m, t, d := toSize(mobile), toSize(tablet), toSize(desktop)
	if m == t && t == d {
		return d
	}
	return fmt.Sprintf("(max-width: 767px) %s, (max-width: 1024px) %s, %s", m, t, d)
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
	Srcset string
	Sizes  string
	Width  int
	Height int
}

// probeOf 探测单个 URL 的尺寸变体与原始宽高；没有变体时返回零值，调用方用裸 URL 兜底。
func probeOf(probe func(string) []core.AssetVariant, u string, sizes string) probeInfo {
	if probe == nil || u == "" {
		return probeInfo{}
	}
	refs := probe(u)
	parts := make([]string, 0, len(refs))
	info := probeInfo{Sizes: sizes}
	for _, ref := range refs {
		if ref.OriginalWidth > 0 && ref.OriginalHeight > 0 && info.Width == 0 {
			info.Width, info.Height = ref.OriginalWidth, ref.OriginalHeight
		}
		if ref.Width > info.Width {
			// 无原始尺寸时用最大候选的宽高兜底（比例一致，可消除 CLS）。
			if info.Width == 0 || ref.OriginalWidth == 0 {
				info.Width, info.Height = ref.Width, ref.Height
			}
		} else if info.Width == 0 && ref.Width > 0 {
			info.Width, info.Height = ref.Width, ref.Height
		}
		if ref.URL == "" || ref.Width <= 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %dw", ref.URL, ref.Width))
	}
	if len(parts) == 0 {
		return probeInfo{}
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
