package productgallery

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/internal/builder/productkit"
	"go_wp/pkg/builder/core"
)

type View struct {
	ProductID      string
	HasImages      bool
	Empty          bool
	ThumbPos       string
	ShowThumbs     bool
	EnableZoom     bool
	EnableLightbox bool
	BadgeText      string
	Main           productkit.Image
	Images         []productkit.Image
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		ThumbPos:       effectiveThumbPos(p),
		EnableZoom:     p.EnableZoom,
		EnableLightbox: p.EnableLightbox,
		BadgeText:      strings.TrimSpace(p.BadgeText),
	}
	var imgs []productkit.Image
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将商品画廊放在商品详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		productID, _ := content.ResolveString("product.id")
		view.ProductID = strings.TrimSpace(productID)
		productName, _ := content.ResolveString("product.name")
		defaultImg, _ := content.ResolveString("product.defaultImage")
		galleryRaw, err := content.ResolveString("product.images")
		if err != nil {
			return View{}, fmt.Errorf("解析商品图库字段失败: %w", err)
		}
		imgs = buildGallery(strings.TrimSpace(defaultImg), strings.TrimSpace(galleryRaw), strings.TrimSpace(productName))
	} else {
		for i, item := range p.DemoImages {
			u := strings.TrimSpace(item.URL)
			if u == "" {
				continue
			}
			alt := strings.TrimSpace(item.Alt)
			if alt == "" {
				alt = "商品展示图"
			}
			imgs = append(imgs, productkit.Image{URL: u, Alt: alt, Eager: i == 0})
		}
	}
	if len(imgs) == 0 {
		view.Empty = true
		return view, nil
	}
	view.HasImages = true
	view.Main = imgs[0]
	view.Images = imgs
	view.ShowThumbs = (view.ThumbPos == ThumbBottom || view.ThumbPos == ThumbLeft) && len(imgs) > 1
	return view, nil
}

func buildGallery(defaultImg, galleryRaw, fallbackAlt string) []productkit.Image {
	seen := map[string]bool{}
	var out []productkit.Image
	add := func(u, alt string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		alt = strings.TrimSpace(alt)
		if alt == "" {
			alt = fallbackAlt
		}
		out = append(out, productkit.Image{URL: u, Alt: alt, Eager: len(out) == 0})
	}
	if defaultImg != "" {
		add(defaultImg, fallbackAlt)
	}
	if galleryRaw != "" {
		var objs []struct {
			URL string `json:"url"`
			Alt string `json:"alt"`
		}
		if err := json.Unmarshal([]byte(galleryRaw), &objs); err == nil {
			for _, it := range objs {
				add(it.URL, it.Alt)
			}
		} else {
			var strs []string
			if err := json.Unmarshal([]byte(galleryRaw), &strs); err == nil {
				for _, u := range strs {
					add(u, fallbackAlt)
				}
			}
		}
	}
	return out
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if !v.HasImages {
		return nil, nil
	}
	return []string{"data-product-gallery"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "product_gallery", CompileCSS, func(p *Props, content core.ContentResolver) (View, error) {
		v, err := BuildView(p, content)
		if err != nil || !v.HasImages {
			return v, err
		}
		if ctx.AssetBatchProbe != nil {
			urls := make([]string, len(v.Images))
			for i, img := range v.Images {
				urls[i] = img.URL
			}
			candidates, err := ctx.AssetBatchProbe(urls)
			if err != nil {
				return View{}, fmt.Errorf("商品画廊候选读取失败: %w", err)
			}
			for i := range v.Images {
				v.Images[i].Candidates = candidates[v.Images[i].URL]
			}
		}
		v.Images[0].Eager = ctx.ClaimHeroImage(p.Advanced.HideOn)
		v.Main = v.Images[0]
		return v, nil
	})
}
