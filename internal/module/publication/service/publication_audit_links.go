package pubservice

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"go_wp/pkg/publish"
)

// URL 按文档 base 解析一次。Path 与 Fragment 已百分号解码，保留大小写和加号。
func auditInternalPath(base *url.URL, href, siteHost string) (*url.URL, bool) {
	if strings.TrimSpace(href) == "" || strings.ContainsAny(href, "{}") {
		return nil, false
	}
	target, err := base.Parse(href)
	if err != nil || target.User != nil || target.Scheme != "" && target.Scheme != "http" && target.Scheme != "https" || !strings.EqualFold(target.Host, siteHost) {
		return nil, false
	}
	if target.Path == "" {
		target.Path = "/"
	}
	target.Path, err = publish.NormalizeURL(target.Path)
	return target, err == nil
}

// 重定向不含 # 时保留来源片段，显式空片段清除来源片段。循环或站外跳转不推断落点。
func resolveAuditRedirect(target *url.URL, redirects map[string]string, origin *url.URL) (*url.URL, bool) {
	seen := map[string]bool{}
	for hop := 0; hop <= routingAuditHopLimit; hop++ {
		path := target.Path
		raw, ok := redirects[path]
		if !ok {
			return target, true
		}
		if seen[path] {
			return nil, false
		}
		seen[path] = true
		base := *origin
		base.Path = path
		next, ok := auditInternalPath(&base, raw, origin.Host)
		if !ok {
			return nil, false
		}
		if !strings.Contains(raw, "#") {
			next.Fragment, next.RawFragment = target.Fragment, target.RawFragment
		}
		target = next
	}
	return nil, false
}

func missingStaticAnchor(target *url.URL, page *publishedPage) bool {
	if page.dynamicAnchors {
		return false
	}
	fragment, _, _ := strings.Cut(target.Fragment, ":~:")
	if fragment == "" || strings.EqualFold(fragment, "top") || strings.HasPrefix(fragment, "/") || strings.HasPrefix(fragment, "!") || !utf8.ValidString(fragment) {
		return false
	}
	return !page.anchors[fragment] && !page.anchors[target.EscapedFragment()]
}

type auditLinkGraph struct {
	in  map[string]map[string]bool
	out map[string][]string
}

// 多个语言首页同时入队，第一次到达某页就是可跟随内链的最短路径。
func (g auditLinkGraph) distances(roots map[string]bool) map[string]int {
	depth := map[string]int{}
	queue := make([]string, 0, len(g.in))
	for root := range roots {
		depth[root] = 0
		queue = append(queue, root)
	}
	for i := 0; i < len(queue); i++ {
		source := queue[i]
		for _, child := range g.out[source] {
			if _, seen := depth[child]; !seen {
				depth[child] = depth[source] + 1
				queue = append(queue, child)
			}
		}
	}
	return depth
}

// 在不可达子图上按完成序反向搜索强连通分量。只把多页互达的分量判为互链孤岛，
// 不把孤岛单向指向的下游页面归入同一环。
func (g auditLinkGraph) islands(depth map[string]int) map[string]bool {
	seen := map[string]bool{}
	var order []string
	var visit func(string)
	visit = func(path string) {
		if _, reachable := depth[path]; reachable || seen[path] {
			return
		}
		seen[path] = true
		for _, next := range g.out[path] {
			visit(next)
		}
		order = append(order, path)
	}
	for path := range g.in {
		visit(path)
	}
	out := map[string]bool{}
	for i := len(order) - 1; i >= 0; i-- {
		root := order[i]
		if !seen[root] {
			continue
		}
		delete(seen, root)
		component := []string{root}
		for j := 0; j < len(component); j++ {
			for prev := range g.in[component[j]] {
				if seen[prev] {
					delete(seen, prev)
					component = append(component, prev)
				}
			}
		}
		if len(component) > 1 {
			for _, path := range component {
				out[path] = true
			}
		}
	}
	return out
}

func publishedInbound(pages []publishedPage, redirects map[string]string, origin *url.URL, homes map[string]bool, complete bool) ([]InboundPage, []AuditIssue) {
	byPath := make(map[string]*publishedPage, len(pages))
	graph := auditLinkGraph{in: map[string]map[string]bool{}, out: map[string][]string{}}
	for i := range pages {
		page := &pages[i]
		path := page.document.Path
		byPath[path] = page
		if !page.noindex {
			graph.in[path] = map[string]bool{}
		}
	}
	roots := map[string]bool{}
	for path, home := range homes {
		if !home {
			continue
		}
		if target, ok := resolveAuditRedirect(&url.URL{Path: path}, redirects, origin); ok && graph.in[target.Path] != nil {
			roots[target.Path] = true
		}
	}
	var issues []AuditIssue
	for _, page := range pages {
		source := page.document.Path
		reported := map[string]bool{}
		for _, link := range page.links {
			target, ok := auditInternalPath(page.base, link.href, origin.Host)
			if !ok {
				continue
			}
			target, ok = resolveAuditRedirect(target, redirects, origin)
			if !ok || byPath[target.Path] == nil {
				continue
			}
			path := target.Path
			// 落点检查面向实际访问者，自链接和 nofollow 仍可点击。只报告已读取的公开静态目标。
			if !link.dynamic && missingStaticAnchor(target, byPath[path]) {
				location := path + "#" + target.Fragment
				if !reported[location] {
					reported[location] = true
					issues = append(issues, AuditIssue{Path: source, Item: AuditAnchorMissing, Level: AuditLevelWarning, Params: AuditIssueParams{Href: location}})
				}
			}
			if page.noindex || page.nofollow || link.nofollow || source == path || graph.in[path] == nil || graph.in[path][source] {
				continue
			}
			graph.in[path][source] = true
			graph.out[source] = append(graph.out[source], path)
		}
	}
	depth := graph.distances(roots)
	known := complete && len(roots) > 0
	var islands map[string]bool
	if known {
		islands = graph.islands(depth)
	}
	out := make([]InboundPage, 0, len(graph.in))
	for _, page := range pages {
		path := page.document.Path
		sources := graph.in[path]
		if sources == nil {
			continue
		}
		from := make([]string, 0, len(sources))
		for source := range sources {
			from = append(from, source)
		}
		slices.Sort(from)
		distance, reachable := depth[path]
		out = append(out, InboundPage{Path: path, Title: page.document.Title, Inbound: len(from), InboundKnown: complete, Home: roots[path], Orphan: complete && !roots[path] && len(from) == 0, Sources: from,
			Depth: distance, DepthKnown: roots[path] || known && reachable, Unreachable: known && !reachable, Island: islands[path]})
	}
	return out, issues
}
