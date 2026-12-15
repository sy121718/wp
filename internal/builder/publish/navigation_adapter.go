package pipeline

import (
	"context"
	"go_wp/pkg/publish"
	"strings"

	navigationcontract "go_wp/internal/module/navigation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
)

// NavigationTreeReader 是编译管线解析菜单树所需的最小读口。
type NavigationTreeReader interface {
	Tree(ctx context.Context, projectID, kind string) (nodes []*navigationcontract.NavigationNode, err error)
	TreeByID(ctx context.Context, projectID, navigationID string) (nodes []*navigationcontract.NavigationNode, err error)
}

type NavigationAdapter struct {
	Svc       NavigationTreeReader
	Project   projectcontract.ProjectReader
	Ctx       context.Context
	ProjectID string
	Lang      string

	Rule      *publish.LangURLRule
	SiteLangs []string

	// BaseURL 是工程站点域名基准 URL；为空时回退进程级 WP_SITE_BASE_URL。
	BaseURL string

	// Routes 是本批冻结的路由表；命中即用目标语种的本地化路径。
	Routes *publish.RouteMapSnapshot

	// OnRouteHit 在菜单链接命中冻结路由时回调，用于把被引用实体登记成构建依赖。
	// nil 表示只本地化不登记（预览、测试桩）。
	OnRouteHit func(publish.RouteEntry)

	// Translator 是菜单文案的内容译文读口（sys_localization 已审译文）；nil 表示不翻译。
	Translator l10n.SourceTranslator
	cache      map[string][]core.NavigationItem
}

func (a *NavigationAdapter) ResolveMenu(projectID, kind string) (items []core.NavigationItem, err error) {
	key := projectID + "|" + kind
	if a.cache != nil {
		if cached, ok := a.cache[key]; ok {
			return cached, nil
		}
	}
	nodes, err := a.Svc.Tree(a.Ctx, projectID, kind)
	if err != nil {
		return nil, err
	}
	items = a.itemsOf(nodes, projectID)
	a.translateLabels(items, projectID)
	if a.cache == nil {
		a.cache = map[string][]core.NavigationItem{}
	}
	a.cache[key] = items
	return items, nil
}

func (a *NavigationAdapter) ResolveNavigation(projectID, navigationID string) (items []core.NavigationItem, err error) {
	key := "nav|" + projectID + "|" + navigationID
	if a.cache != nil {
		if cached, ok := a.cache[key]; ok {
			return cached, nil
		}
	}
	nodes, err := a.Svc.TreeByID(a.Ctx, projectID, navigationID)
	if err != nil {
		return nil, err
	}
	items = a.itemsOf(nodes, projectID)
	a.translateLabels(items, projectID)
	if a.cache == nil {
		a.cache = map[string][]core.NavigationItem{}
	}
	a.cache[key] = items
	return items, nil
}

func (a *NavigationAdapter) translateLabels(items []core.NavigationItem, projectID string) {
	if a.Lang == "" || a.Translator == nil || len(items) == 0 {
		return
	}
	var sources []string
	var collect func(list []core.NavigationItem)
	collect = func(list []core.NavigationItem) {
		for i := range list {
			if l10n.ShouldTranslate(list[i].Label) {
				sources = append(sources, list[i].Label)
			}
			collect(list[i].Children)
		}
	}
	collect(items)
	if len(sources) == 0 {
		return
	}
	items2 := make([]l10n.SourceTranslation, 0, len(sources))
	for _, s := range sources {
		items2 = append(items2, l10n.SourceTranslation{Field: "label", Source: s})
	}
	hits, err := a.Translator.TranslateSources(a.Ctx, projectID, a.Lang, items2)
	if err != nil || len(hits) == 0 {
		return
	}
	var apply func(list []core.NavigationItem)
	apply = func(list []core.NavigationItem) {
		for i := range list {
			if target, ok := hits[l10n.SourceTranslation{Field: "label", Source: list[i].Label}]; ok && target != "" {
				list[i].Label = target
			}
			apply(list[i].Children)
		}
	}
	apply(items)
}

func (a *NavigationAdapter) localizeURL(projectID, raw string) string {
	if a.Rule != nil {
		localized, entry, hit := LookupLocalizedMenuURLWithBase(*a.Rule, a.SiteLangs, a.Lang, raw, a.Routes, a.BaseURL)
		if hit && a.OnRouteHit != nil {
			a.OnRouteHit(entry)
		}
		return localized
	}
	return LocalizeMenuURL(a.Ctx, a.Project, projectID, a.Lang, raw)
}

func (a *NavigationAdapter) itemsOf(nodes []*navigationcontract.NavigationNode, projectID string) []core.NavigationItem {
	out := make([]core.NavigationItem, 0, len(nodes))
	for _, n := range nodes {
		panelBlockID := ""
		if n.PanelBlockID != nil {
			panelBlockID = strings.TrimSpace(*n.PanelBlockID)
		}
		out = append(out, core.NavigationItem{
			Label:        n.Title,
			URL:          a.localizeURL(projectID, n.Path),
			Target:       n.Target,
			Children:     a.itemsOf(n.Children, projectID),
			PanelBlockID: panelBlockID,
			PanelWidth:   n.PanelWidth,
		})
	}
	return out
}
