package productbrands

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type BrandCard struct {
	Name string
	Logo string
	Href string
}

type View struct {
	Heading string
	Layout  string
	Empty   bool
	Items   []BrandCard
}

func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		Heading: strings.TrimSpace(p.Heading),
		Layout:  effectiveLayout(p),
	}
	lim := effectiveLimit(p)
	linkOf := func(slug string) string {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			return "#"
		}
		path := "/product_brand/" + slug
		if ctx != nil {
			return ctx.ResolveSiteLink(path)
		}
		return path
	}

	if effectiveMode(p) == ModeStatic {
		for _, it := range p.Items {
			name := strings.TrimSpace(it.Name)
			if name == "" {
				continue
			}
			view.Items = append(view.Items, BrandCard{
				Name: name,
				Logo: strings.TrimSpace(it.Logo),
				Href: linkOf(it.Slug),
			})
			if len(view.Items) >= lim {
				break
			}
		}
		view.Empty = len(view.Items) == 0
		return view, nil
	}

	provider, ok := filterProvider(ctx)
	if !ok || strings.TrimSpace(ctx.ProjectID) == "" {
		return View{}, fmt.Errorf("%w: 品牌 Logo 墙缺少品牌数据源，请切换为静态示例或在站点工程中预览", core.ErrIncompleteNode)
	}
	opts, err := provider.CollectionFilterOptions(ctx.Context, "content:product", ctx.ProjectID)
	if err != nil {
		return View{}, fmt.Errorf("读取商品品牌失败: %w", err)
	}
	for _, br := range opts.Brands {
		slug := strings.TrimSpace(br.Slug)
		if slug == "" {
			slug = strings.TrimSpace(br.ID)
		}
		view.Items = append(view.Items, BrandCard{
			Name: strings.TrimSpace(br.Name),
			Logo: strings.TrimSpace(br.Image),
			Href: linkOf(slug),
		})
		if len(view.Items) >= lim {
			break
		}
	}
	view.Empty = len(view.Items) == 0
	return view, nil
}

func filterProvider(ctx *core.RenderContext) (core.CollectionFilterOptionsProvider, bool) {
	if ctx == nil {
		return nil, false
	}
	if ctx.Product != nil {
		if p, ok := ctx.Product.(core.CollectionFilterOptionsProvider); ok {
			return p, true
		}
	}
	if ctx.Collection != nil {
		if p, ok := ctx.Collection.(core.CollectionFilterOptionsProvider); ok {
			return p, true
		}
	}
	return nil, false
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view, err := BuildView(&p, ctx)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	return &core.NodeView{
		Type:     Type,
		Template: "product_brands",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
