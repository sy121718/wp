package pubservice

import (
	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/publish"
	"net/url"
	"slices"
	"strings"
)

const routingAuditHopLimit = 16

type routingSnapshot struct {
	origin     *url.URL
	routes     map[string]pubmodel.AuditRoute
	pages      map[string]publishedPage
	restricted map[string]bool
}
type routingTarget struct {
	path, state string
	url         *url.URL
	chain       []RoutingHop
}

func (s routingSnapshot) target(base *url.URL, raw string) (*url.URL, string) {
	if strings.TrimSpace(raw) == "" {
		return nil, "invalid"
	}
	target, err := base.Parse(strings.TrimSpace(raw))
	if err != nil || target.User != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, "invalid"
	}
	if !strings.EqualFold(target.Host, s.origin.Host) {
		return target, "external"
	}
	path, err := publish.NormalizeURL(target.Path)
	if err != nil {
		return nil, "invalid"
	}
	target.Path = path
	target.Host = strings.ToLower(target.Host)
	return target, "internal"
}
func (s routingSnapshot) walkRedirect(path string) routingTarget {
	out := routingTarget{path: path, chain: []RoutingHop{}}
	seen := map[string]bool{}
	for hops := 0; hops <= routingAuditHopLimit; hops++ {
		if seen[path] {
			out.path, out.state = path, "loop"
			return out
		}
		seen[path] = true
		route, exists := s.routes[path]
		if !exists {
			out.path, out.state = path, "missing"
			return out
		}
		if route.RouteKind == pubmodel.RouteActive {
			out.path = path
			switch {
			case s.restricted[path]:
				out.state = "restricted"
			case s.pages[path].document.Path == "":
				out.state = "unscanned"
			case s.pages[path].noindex:
				out.state = "noindex"
			default:
				out.state = "valid"
			}
			return out
		}
		if route.RouteKind != pubmodel.RouteRedirect {
			out.state = "missing"
			return out
		}
		if hops == routingAuditHopLimit {
			out.path, out.state = path, "limit"
			return out
		}
		base := *s.origin
		base.Path = path
		target, kind := s.target(&base, route.RedirectTarget)
		out.chain = append(out.chain, RoutingHop{From: path, Target: route.RedirectTarget, Kind: "redirect", Status: route.RedirectStatus})
		if route.RedirectStatus != 301 && route.RedirectStatus != 302 {
			out.path, out.state = path, "invalid_status"
			return out
		}
		if kind != "internal" {
			out.state = kind
			out.url = target
			if target != nil {
				out.path = target.String()
			}
			return out
		}
		path = target.Path
	}
	out.state = "limit"
	return out
}
func publishedRoutingAudit(pages []publishedPage, routes []pubmodel.AuditRoute, origin *url.URL, restricted map[string]bool, complete bool) RoutingAudit {
	result := RoutingAudit{Available: origin != nil && origin.Host != "" && (origin.Scheme == "http" || origin.Scheme == "https"), Complete: complete, Findings: []RoutingFinding{}}
	if !result.Available {
		result.Reason = "site_origin_missing"
		result.Complete = false
		return result
	}
	snapshot := routingSnapshot{origin: origin, routes: map[string]pubmodel.AuditRoute{}, pages: map[string]publishedPage{}, restricted: restricted}
	for _, route := range routes {
		snapshot.routes[route.Path] = route
	}
	for _, page := range pages {
		snapshot.pages[page.document.Path] = page
	}
	add := func(f RoutingFinding) {
		if f.Unknown {
			result.Unknown++
		}
		result.Findings = append(result.Findings, f)
		result.Count++
	}
	ordered := append([]pubmodel.AuditRoute(nil), routes...)
	slices.SortFunc(ordered, func(a, b pubmodel.AuditRoute) int { return strings.Compare(a.Path, b.Path) })
	for _, route := range ordered {
		if route.RouteKind != pubmodel.RouteRedirect {
			continue
		}
		result.Redirects++
		normalized, pathErr := publish.NormalizeURL(route.Path)
		if pathErr != nil || normalized != route.Path || strings.ContainsAny(route.Path, "?#\\") {
			add(RoutingFinding{Source: route.Path, Kind: "redirect", Code: "redirect_invalid_source", Target: route.RedirectTarget})
			continue
		}
		walk := snapshot.walkRedirect(route.Path)
		code := ""
		if walk.state != "valid" {
			code = "redirect_" + walk.state
		} else if len(walk.chain) > 1 {
			code = "redirect_chain"
		}
		if code != "" {
			add(RoutingFinding{Source: route.Path, Kind: "redirect", Code: code, Target: walk.path, Chain: walk.chain, Unknown: walk.state == "external" || walk.state == "unscanned" || walk.state == "limit"})
		}
	}
	orderedPages := append([]publishedPage(nil), pages...)
	slices.SortFunc(orderedPages, func(a, b publishedPage) int { return strings.Compare(a.document.Path, b.document.Path) })
	for _, page := range orderedPages {
		if page.noindex || len(page.canonicals) == 0 {
			continue
		}
		result.Canonicals++
		findings := snapshot.canonicalFindings(page)
		for _, finding := range findings {
			add(finding)
		}
	}
	return result
}
func (s routingSnapshot) canonicalFindings(page publishedPage) []RoutingFinding {
	out := []RoutingFinding{}
	baseFinding := RoutingFinding{Source: page.document.Path, Lang: page.lang, Kind: "canonical", Declared: append([]string(nil), page.canonicals...), Chain: []RoutingHop{}}
	add := func(code, target string, chain []RoutingHop, unknown bool) {
		f := baseFinding
		f.Code, f.Target, f.Unknown = code, target, unknown
		f.Chain = append([]RoutingHop(nil), chain...)
		out = append(out, f)
	}
	if len(page.canonicals) > 1 {
		values := map[string]bool{}
		for _, raw := range page.canonicals {
			target, kind := s.target(page.base, raw)
			value := raw
			if target != nil && kind != "invalid" {
				value = target.String()
			}
			values[value] = true
		}
		code := "canonical_duplicate"
		if len(values) > 1 {
			code = "canonical_conflict"
		}
		add(code, "", nil, false)
		if len(values) > 1 {
			return out
		}
	}
	current := page
	seen := map[string]bool{page.document.Path: true}
	chain := []RoutingHop{}
	canonicalEdges := 0
	redirectEdges := 0
	for range routingAuditHopLimit {
		if len(current.canonicals) == 0 {
			break
		}
		if current.document.Path != page.document.Path && len(current.canonicals) > 1 {
			add("canonical_target_conflict", current.document.Path, chain, false)
			return out
		}
		raw := current.canonicals[0]
		target, kind := s.target(current.base, raw)
		if kind == "invalid" || target != nil && target.Fragment != "" {
			chain = append(chain, RoutingHop{From: current.document.Path, Target: raw, Kind: "canonical"})
			add("canonical_invalid", raw, chain, false)
			return out
		}
		if kind == "external" {
			chain = append(chain, RoutingHop{From: current.document.Path, Target: raw, Kind: "canonical"})
			add("canonical_external", raw, chain, true)
			return out
		}
		if target.Scheme != s.origin.Scheme {
			add("canonical_scheme", target.String(), append(append([]RoutingHop(nil), chain...), RoutingHop{From: current.document.Path, Target: raw, Kind: "canonical"}), false)
		}
		if target.Path == current.document.Path {
			break
		}
		canonicalEdges++
		chain = append(chain, RoutingHop{From: current.document.Path, Target: raw, Kind: "canonical"})
		walk := s.walkRedirect(target.Path)
		chain = append(chain, walk.chain...)
		redirectEdges += len(walk.chain)
		if walk.state != "valid" {
			add("canonical_"+walk.state, walk.path, chain, walk.state == "external" || walk.state == "unscanned" || walk.state == "limit")
			return out
		}
		if seen[walk.path] {
			add("canonical_loop", walk.path, chain, false)
			return out
		}
		seen[walk.path] = true
		next := s.pages[walk.path]
		if page.lang != "" && next.lang != "" && !strings.EqualFold(page.lang, next.lang) {
			add("canonical_language", walk.path, chain, false)
		}
		current = next
		if len(seen) > routingAuditHopLimit {
			add("canonical_limit", walk.path, chain, true)
			return out
		}
	}
	if canonicalEdges >= routingAuditHopLimit {
		add("canonical_limit", current.document.Path, chain, true)
		return out
	}
	if redirectEdges > 0 {
		add("canonical_redirect", current.document.Path, chain, false)
	} else if canonicalEdges > 1 {
		add("canonical_chain", current.document.Path, chain, false)
	}
	return out
}
