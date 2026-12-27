package pubservice

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/evanw/esbuild/pkg/api"
)

const auditAssetLimit = 1000
const auditParseBytes = 8 << 20

type assetDependencies struct {
	refs     []PerformanceAsset
	complete bool
}
type inspectedAsset struct {
	fact PerformanceAsset
	deps assetDependencies
}

func parseAuditDependencies(raw, kind string) assetDependencies {
	loader := api.LoaderJS
	if kind == "style" {
		loader = api.LoaderCSS
	}
	var mu sync.Mutex
	dependencies := assetDependencies{complete: true}
	result := api.Build(api.BuildOptions{
		Stdin:  &api.StdinOptions{Contents: raw, Loader: loader, Sourcefile: "published-asset"},
		Bundle: true, Write: false, LogLevel: api.LogLevelSilent,
		LogOverride: map[string]api.LogLevel{"unsupported-dynamic-import": api.LogLevelWarning, "unsupported-require-call": api.LogLevelWarning},
		Plugins: []api.Plugin{{Name: "audit-dependencies", Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: ".*"}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				ref := PerformanceAsset{URL: args.Path, Kind: "script", Loading: "import"}
				if args.Kind == api.ResolveJSImportStatement || args.Kind == api.ResolveJSDynamicImport || args.Kind == api.ResolveJSRequireCall || args.Kind == api.ResolveJSRequireResolve {
					if !strings.HasPrefix(args.Path, ".") && !strings.HasPrefix(args.Path, "/") && !strings.Contains(args.Path, ":") {
						ref.State = "unresolved"
					}
				}
				switch args.Kind {
				case api.ResolveCSSImportRule, api.ResolveCSSComposesFrom:
					ref.Kind = "style"
				case api.ResolveCSSURLToken:
					ref.Kind = assetKind(args.Path)
				case api.ResolveJSDynamicImport:
					ref.Loading = "dynamic"
				}
				mu.Lock()
				dependencies.refs = append(dependencies.refs, ref)
				mu.Unlock()
				return api.OnResolveResult{Path: args.Path, External: true}, nil
			})
		}}},
	})
	dependencies.complete = len(result.Errors) == 0 && len(result.Warnings) == 0
	slices.SortFunc(dependencies.refs, func(a, b PerformanceAsset) int {
		return strings.Compare(a.URL+"\x00"+a.Loading, b.URL+"\x00"+b.Loading)
	})
	return dependencies
}

func assetKind(raw string) string {
	target, err := url.Parse(raw)
	if err != nil {
		return "other"
	}
	switch strings.ToLower(filepath.Ext(target.Path)) {
	case ".js", ".mjs", ".cjs":
		return "script"
	case ".css":
		return "style"
	case ".jpg", ".jpeg", ".png", ".webp", ".avif", ".gif", ".svg", ".ico":
		return "image"
	default:
		return "other"
	}
}

func inspectAuditAsset(dir string, asset PerformanceAsset, origin *url.URL, active map[string]bool, parseBudget *int64) inspectedAsset {
	out := inspectedAsset{fact: asset, deps: assetDependencies{complete: true}}
	if asset.State == "unresolved" {
		out.deps.complete = false
		return out
	}
	u, err := url.Parse(asset.URL)
	if err != nil {
		out.fact.State = "invalid"
		out.deps.complete = false
		return out
	}
	if u.Scheme == "data" {
		out.fact.State = "inline"
		out.deps.complete = asset.Kind != "script" && asset.Kind != "style"
		return out
	}
	if u.User != nil || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" || !strings.EqualFold(u.Host, origin.Host) {
		out.fact.State = "external"
		out.deps.complete = false
		return out
	}
	file := auditAssetFile(dir, u, active)
	if file == "" {
		out.fact.State = "unavailable"
		out.deps.complete = false
		return out
	}
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		out.fact.State = "missing"
		out.deps.complete = false
		return out
	}
	out.fact.SizeKnown, out.fact.Bytes, out.fact.State = true, info.Size(), "known"
	if asset.Kind != "script" && asset.Kind != "style" {
		return out
	}
	if info.Size() > auditParseBytes || info.Size() > *parseBudget {
		out.fact.State = "parse_limit"
		out.deps.complete = false
		return out
	}
	*parseBudget -= info.Size()
	raw, err := readAuditHTML(file)
	if err != nil {
		out.fact.State = "unreadable"
		out.deps.complete = false
		return out
	}
	out.deps = parseAuditDependencies(string(raw), asset.Kind)
	if !out.deps.complete {
		out.fact.State = "parse_incomplete"
	}
	return out
}

func resolveAuditResource(base *url.URL, ref PerformanceAsset, parent string) (PerformanceAsset, bool) {
	if strings.TrimSpace(ref.URL) == "" {
		return PerformanceAsset{}, false
	}
	if ref.State == "unresolved" {
		ref.Parent = parent
		return ref, true
	}
	u, err := base.Parse(ref.URL)
	if err != nil {
		ref.State = "invalid"
		return ref, true
	}
	u.Fragment = ""
	ref.URL, ref.Parent = u.String(), parent
	return ref, true
}

func addPerformanceBytes(js, css, images *int64, asset PerformanceAsset) {
	if !asset.SizeKnown {
		return
	}
	switch asset.Kind {
	case "script":
		*js += asset.Bytes
	case "style":
		*css += asset.Bytes
	case "image":
		*images += asset.Bytes
	}
}

// publishedPerformance 只读实际发布文件；外部资源与运行时请求不发起网络访问。
func publishedPerformance(ctx context.Context, dir string, pages []publishedPage, origin *url.URL, active map[string]bool) PerformanceReport {
	report := PerformanceReport{DependenciesComplete: true, Pages: []PerformancePage{}, Assets: []PerformanceAsset{}}
	parseBudget := int64(32 << 20)
	cache := map[string]inspectedAsset{}
	siteAssets := map[string]PerformanceAsset{}
	for _, page := range pages {
		facts := page.performance
		facts.Assets = []PerformanceAsset{}
		queue := []PerformanceAsset{}
		initialRoots := []string{}
		edges := map[string][]PerformanceAsset{}
		for _, ref := range page.resources {
			if resolved, ok := resolveAuditResource(page.base, ref, page.document.Path); ok {
				queue = append(queue, resolved)
				initialRoots = append(initialRoots, resolved.URL)
			}
		}
		for _, group := range []struct {
			kind   string
			values []string
		}{{"script", page.inlineJS}, {"style", page.inlineCSS}} {
			for _, raw := range group.values {
				if group.kind == "script" {
					facts.JSBytes += int64(len(raw))
					report.JSBytes += int64(len(raw))
				} else {
					facts.CSSBytes += int64(len(raw))
					report.CSSBytes += int64(len(raw))
				}
				if int64(len(raw)) > parseBudget {
					facts.DependenciesComplete = false
					continue
				}
				parseBudget -= int64(len(raw))
				deps := parseAuditDependencies(raw, group.kind)
				facts.DependenciesComplete = facts.DependenciesComplete && deps.complete
				for _, ref := range deps.refs {
					if ref.Loading == "dynamic" {
						facts.DynamicImports++
					}
					if resolved, ok := resolveAuditResource(page.base, ref, page.document.Path); ok {
						queue = append(queue, resolved)
						if ref.Loading != "dynamic" {
							initialRoots = append(initialRoots, resolved.URL)
						}
					}
				}
			}
		}
		seen := map[string]bool{}
		for len(queue) > 0 {
			asset := queue[0]
			queue = queue[1:]
			if seen[asset.URL] {
				continue
			}
			seen[asset.URL] = true
			if len(seen) > auditAssetLimit || ctx.Err() != nil {
				facts.DependenciesComplete = false
				omitted := map[string]bool{asset.URL: true}
				for _, pending := range queue {
					if !seen[pending.URL] {
						omitted[pending.URL] = true
					}
				}
				facts.OmittedResources = len(omitted)
				break
			}
			inspected, ok := cache[asset.URL]
			if !ok {
				inspected = inspectAuditAsset(dir, asset, origin, active, &parseBudget)
				cache[asset.URL] = inspected
			}
			asset.Bytes, asset.SizeKnown, asset.State = inspected.fact.Bytes, inspected.fact.SizeKnown, inspected.fact.State
			asset.DependenciesComplete = inspected.deps.complete
			facts.Assets = append(facts.Assets, asset)
			if asset.State == "inline" {
				facts.InlineResources++
			} else if !asset.SizeKnown {
				facts.Unknown++
			}
			addPerformanceBytes(&facts.JSBytes, &facts.CSSBytes, &facts.ImageBytes, asset)
			facts.DependenciesComplete = facts.DependenciesComplete && inspected.deps.complete
			base, err := url.Parse(asset.URL)
			if err != nil {
				facts.DependenciesComplete = false
				continue
			}
			for _, ref := range inspected.deps.refs {
				if ref.Loading == "dynamic" {
					facts.DynamicImports++
				}
				if resolved, ok := resolveAuditResource(base, ref, asset.URL); ok {
					queue = append(queue, resolved)
					edges[asset.URL] = append(edges[asset.URL], resolved)
				}
			}
		}
		initial := map[string]bool{}
		for len(initialRoots) > 0 {
			current := initialRoots[0]
			initialRoots = initialRoots[1:]
			if initial[current] {
				continue
			}
			initial[current] = true
			for _, edge := range edges[current] {
				if edge.Loading != "dynamic" {
					initialRoots = append(initialRoots, edge.URL)
				}
			}
		}
		for i := range facts.Assets {
			facts.Assets[i].DynamicCandidate = !initial[facts.Assets[i].URL]
			asset := facts.Assets[i]
			if earlier, exists := siteAssets[asset.URL]; exists && !earlier.DynamicCandidate {
				asset.DynamicCandidate = false
			}
			siteAssets[asset.URL] = asset
		}
		report.ResponsiveSets += facts.ResponsiveSets
		report.DependenciesComplete = report.DependenciesComplete && facts.DependenciesComplete
		report.Pages = append(report.Pages, facts)
	}
	for _, asset := range siteAssets {
		report.Assets = append(report.Assets, asset)
		if asset.State == "inline" {
			report.InlineResources++
		} else if !asset.SizeKnown {
			report.Unknown++
		}
		addPerformanceBytes(&report.JSBytes, &report.CSSBytes, &report.ImageBytes, asset)
	}
	slices.SortFunc(report.Assets, func(a, b PerformanceAsset) int { return strings.Compare(a.URL, b.URL) })
	return report
}
