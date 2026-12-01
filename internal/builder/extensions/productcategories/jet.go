package productcategories

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type CategorySubLink struct {
	Name string
	Href string
}

type CategoryCard struct {
	Name          string
	Href          string
	Image         string
	Description   string
	Count         int
	SubCategories []CategorySubLink
}

type View struct {
	Heading   string
	Style     string
	ShowDesc  bool
	ShowCount bool
	Empty     bool
	Items     []CategoryCard
}

func BuildView(p *Props, ctx *core.RenderContext) (View, error) {
	if p == nil {
		p = &Props{}
	}
	style := effectiveStyle(p)
	view := View{
		Heading:   strings.TrimSpace(p.Heading),
		Style:     style,
		ShowDesc:  p.ShowDesc && style != StylePills,
		ShowCount: p.ShowCount,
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
			var subs []CategorySubLink
			for _, part := range strings.Split(it.Subcats, ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				subName, subSlug := part, ""
				if i := strings.IndexAny(part, ":="); i > 0 {
					subName = strings.TrimSpace(part[:i])
					subSlug = strings.TrimSpace(part[i+1:])
				}
				if subName != "" {
					subs = append(subs, CategorySubLink{Name: subName, Href: linkOf(subSlug)})
				}
			}
			view.Items = append(view.Items, CategoryCard{
				Name:          name,
				Href:          linkOf(it.Slug),
				Image:         strings.TrimSpace(it.Image),
				Description:   strings.TrimSpace(it.Description),
				Count:         it.Count,
				SubCategories: subs,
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
	childrenByParent := map[string][]CategorySubLink{}
	var roots []core.CollectionFilterChoice
	for _, cat := range opts.Categories {
		slug := strings.TrimSpace(cat.Slug)
		if slug == "" {
			slug = strings.TrimSpace(cat.ID)
		}
		if pid := strings.TrimSpace(cat.ParentID); pid != "" {
			childrenByParent[pid] = append(childrenByParent[pid], CategorySubLink{
				Name: strings.TrimSpace(cat.Name),
				Href: linkOf(slug),
			})
			continue
		}
		roots = append(roots, cat)
	}
	if len(roots) == 0 {
		roots = opts.Categories
	}
	for _, cat := range roots {
		slug := strings.TrimSpace(cat.Slug)
		if slug == "" {
			slug = strings.TrimSpace(cat.ID)
		}
		view.Items = append(view.Items, CategoryCard{
			Name:          strings.TrimSpace(cat.Name),
			Href:          linkOf(slug),
			Image:         strings.TrimSpace(cat.Image),
			Description:   strings.TrimSpace(cat.Description),
			Count:         cat.Count,
			SubCategories: childrenByParent[cat.ID],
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
