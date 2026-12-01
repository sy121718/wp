package productcategories

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type CategoryCard struct {
	Name        string
	Href        string
	Image       string
	Description string
}

type View struct {
	Heading  string
	Style    string
	ShowDesc bool
	Empty    bool
	Items    []CategoryCard
}

func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	if p == nil {
		p = &Props{}
	}
	style := effectiveStyle(p)
	view := View{
		Heading:  strings.TrimSpace(p.Heading),
		Style:    style,
		ShowDesc: p.ShowDesc && style != StylePills,
	}
	lim := effectiveLimit(p)
	linkOf := func(slug string) string {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			return "#"
		}
		path := "/product_category/" + slug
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
			view.Items = append(view.Items, CategoryCard{
				Name:        name,
				Href:        linkOf(it.Slug),
				Image:       strings.TrimSpace(it.Image),
				Description: strings.TrimSpace(it.Description),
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
		return View{}, fmt.Errorf("%w: 商品分类橱窗缺少商城分类数据源，请切换为静态示例或在站点工程中预览", core.ErrIncompleteNode)
	}
	opts, err := provider.CollectionFilterOptions(ctx.Context, "content:product", ctx.ProjectID)
	if err != nil {
		return View{}, fmt.Errorf("读取商品分类失败: %w", err)
	}
	for _, cat := range opts.Categories {
		slug := strings.TrimSpace(cat.Slug)
		if slug == "" {
			slug = strings.TrimSpace(cat.ID)
		}
		view.Items = append(view.Items, CategoryCard{
			Name:        strings.TrimSpace(cat.Name),
			Href:        linkOf(slug),
			Image:       strings.TrimSpace(cat.Image),
			Description: strings.TrimSpace(cat.Description),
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
		Template: "product_categories",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
