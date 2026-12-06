package pipeline

import (
	pubcontract "go_wp/internal/module/publication/contract"
	"strings"

	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

// RouteEntriesOfActive 把激活路由表转成冻结用的 RouteEntry。
//
// 语言归属用站点语言规则判定：带前缀的路径归属该语言，无前缀的归默认语言。
// 只有能反查到实体的路由才进快照 —— reserved/redirect 不参与本地化链接解析，
// 调用方传入的本来就是 route_kind = active 的行。
func RouteEntriesOfActive(rule publish.LangURLRule, langs []string, routes []pubcontract.ActiveRoute) []publish.RouteEntry {
	out := make([]publish.RouteEntry, 0, len(routes))
	for _, r := range routes {
		path := strings.TrimSpace(r.Path)
		if path == "" {
			continue
		}
		lang, _, ok := rule.Locate(path, langs)
		if !ok {
			lang = rule.DefaultLang
		}
		switch {
		case strings.TrimSpace(r.PageID) != "":
			out = append(out, publish.RouteEntry{
				EntityType: l10n.EntityPage, EntityID: strings.TrimSpace(r.PageID), Lang: lang, Path: path,
			})
		case strings.TrimSpace(r.PresentationID) != "":
			out = append(out, publish.RouteEntry{
				EntityType: l10n.EntityPresentation, EntityID: strings.TrimSpace(r.PresentationID), Lang: lang, Path: path,
			})
		}
	}
	return out
}
