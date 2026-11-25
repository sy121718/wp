package image

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/upload"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Src string

	Alt string

	Title string

	Class string

	IsEager bool

	Skeleton bool

	Srcset string

	Sizes string

	FetchHigh bool
	FetchLow  bool

	IsLightbox bool

	CloseIcon  string
	CloseLabel string

	IsLink bool

	Link string

	TargetBlank bool

	RelNofollow bool

	Caption string
}

// BuildView 解析图片内容与显示选项，页面锚点及灯箱身份由 Jet 输出。
func BuildView(p *Props, class string, content core.ContentResolver, defaults core.ImageDefaults, probe func(string) []core.AssetVariant, siteLink func(string) string) (View, error) {

	src := upload.StorageURL(p.Src)
	if p.Binding != nil && p.Binding.Field != "" {
		if content == nil {
			return View{}, fmt.Errorf("%w，无法解析绑定 %q", core.ErrContentResolverRequired, p.Binding.Field)
		}
		v, err := content.ResolveString(p.Binding.Field)
		if err != nil {
			return View{}, fmt.Errorf("解析绑定 %q 失败: %w", p.Binding.Field, err)
		}
		if v != "" {
			src = v
		} else if p.Binding.Fallback != "" {
			src = p.Binding.Fallback
		}
	}
	if src == "" {
		return View{}, fmt.Errorf("图片地址为空")
	}

	src = upload.StorageURL(src)

	if !core.IsSafeURL(src) {
		src = ""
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

	if probe != nil {
		if refs := probe(src); len(refs) > 0 {
			parts := make([]string, 0, len(refs))
			for _, ref := range refs {
				if ref.URL == "" || ref.Width <= 0 {
					continue
				}
				parts = append(parts, fmt.Sprintf("%s %dw", ref.URL, ref.Width))
			}
			if len(parts) > 0 {
				v.Srcset = strings.Join(parts, ", ")
				v.Sizes = "(max-width: 640px) 100vw, 50vw"
			}
		}
	}

	switch {
	case p.ClickAction == "lightbox":
		v.IsLightbox = true
	case p.Link != "" || p.ClickAction == "link":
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

	var extraClasses []string
	var customID string
	if adv := core.AdvancedOf(&p); adv != nil {
		extraClasses, customID = core.CompileAdvanced(node.ID, adv, ctx.CSS)
	}
	classes := []string{core.NodeClass(node.ID)}
	classes = append(classes, extraClasses...)
	classStr := strings.Join(classes, " ")

	CompileCSS(node.ID, &p, ctx.CSS)

	view, err := BuildView(&p, classStr, ctx.Content, ctx.ImageDefaults, ctx.AssetProbe, ctx.ResolveSiteLink)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}

	if view.IsLightbox {
		view.CloseLabel = ctx.Text("shell.action.close", "关闭")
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
		CustomID: customID,
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
