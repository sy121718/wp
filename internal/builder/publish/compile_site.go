package pipeline

import (
	"context"
	"fmt"
	"strings"

	"go_wp/internal/builder/commerceport"
	mediacontract "go_wp/internal/module/media/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo"
)

type SiteCompilePorts struct {
	Project    projectcontract.ProjectReader
	Navigation NavigationTreeReader

	RoutePublished func(accessPath string) bool

	MediaProbe      func(ctx context.Context, url string) []mediacontract.VariantRef
	MediaBatchProbe mediacontract.ImageBatchProbe

	// Translator 是菜单文案与内容数据的内容译文读口（sys_localization 已审译文）。
	Translator l10n.SourceTranslator
}

type SiteCompileParams struct {
	Ctx         context.Context
	ProjectID   string
	Site        *projectcontract.SiteResp
	Lang        string
	LogicalPath string
	CurrentPath string

	TargetLangs []string

	Plan *publish.PublicationPlan

	// Routes 是本批冻结的路由表（不含完整计划的调用方用它）；Plan.Routes 优先于它。
	Routes *publish.RouteMapSnapshot

	// L10nEntity 是本次编译的主体实体；组件槽位按它寻址。
	L10nEntity l10n.EntityRef
}

func siteLangInputsFor(ports SiteCompilePorts, p SiteCompileParams) (inputs SiteLangInputs, policy LangFallback, publishFact bool, err error) {
	if in, ok := SiteLangInputsOfPlan(p.Plan); ok {
		return in, LangFallbackForbidden, true, nil
	}
	if publishLangScope(ports, p) {
		policy = LangFallbackForbidden
	}
	in, rerr := ResolveSiteLangInputs(p.Ctx, ports.Project, p.ProjectID, policy)
	if rerr != nil {
		return SiteLangInputs{}, policy, false, rerr
	}
	return in, policy, policy == LangFallbackForbidden, nil
}

// routesOfPlan 取冻结路由表：计划里的优先，其次调用方直传的快照；都没有则回退规则拼路径。
func routesOfPlan(p SiteCompileParams) *publish.RouteMapSnapshot {
	if p.Plan != nil && p.Plan.Routes != nil {
		return p.Plan.Routes
	}
	return p.Routes
}

func publishLangScope(ports SiteCompilePorts, p SiteCompileParams) bool {
	return ports.RoutePublished != nil &&
		strings.TrimSpace(p.LogicalPath) != "" &&
		strings.TrimSpace(p.ProjectID) != ""
}

// ResolveCompileSite 只读一次目标站点，外观、元数据和站内链接共享同一份快照。
// 未选站点的工程预览没有站点覆盖项。
func ResolveCompileSite(ctx context.Context, sites projectcontract.SiteReader, projectID, siteID string) (*projectcontract.SiteResp, error) {
	if siteID == "" {
		return &projectcontract.SiteResp{}, nil
	}
	if sites == nil || strings.TrimSpace(projectID) == "" {
		return nil, fmt.Errorf("构建站点 %s 缺少工程或站点读取服务", siteID)
	}
	site, err := sites.GetSite(ctx, projectID, siteID)
	if err != nil {
		return nil, fmt.Errorf("读取构建站点 %s: %w", siteID, err)
	}
	if site == nil || site.ProjectID != projectID || site.ID != siteID {
		return nil, fmt.Errorf("构建站点与工程或目标站点不匹配")
	}
	return site, nil
}

// SiteBaseURL 统一页面、展示实例和站点地图的域名优先级。
func SiteBaseURL(primary, configured, projectBase string) string {
	if base := NormalizeSiteBaseURL(primary); base != "" {
		return base
	}
	if base := NormalizeSiteBaseURL(configured); base != "" {
		return base
	}
	return projectBase
}

// 只为已核验的目标站点提供缓存。构建器进一步限制为严格发布中的纯静态根，
// 每条产物最多 64 KiB，进程内最多保留 256 条。
var siteNodeCache = builder.NewMemoryNodeCache(256)

func SiteCompileOptions(ports SiteCompilePorts, p SiteCompileParams) (opts []builder.CompileOption, err error) {
	opts = append(opts, builder.WithProjectID(p.ProjectID))
	if cp := p.CurrentPath; cp != "" {
		opts = append(opts, builder.WithCurrentPath(cp))
	}
	var siteName, siteBaseURL string
	if site := p.Site; site != nil && site.ID != "" {
		if site.ProjectID != p.ProjectID || p.ProjectID == "" {
			return nil, fmt.Errorf("编译站点不属于当前工程")
		}
		opts = append(opts, builder.WithSiteID(site.ID), builder.WithNodeCache(siteNodeCache))
		if ports.RoutePublished != nil {
			opts = append(opts, builder.WithRenderAttachment(func(ctx *core.RenderContext) {
				ctx.RoutePublished = ports.RoutePublished
			}))
		}
		if features, ok := ports.Project.(projectcontract.FeatureReader); ok {
			opts = append(opts, builder.WithRenderAttachment(commerceport.FeatureOption(features.Features(p.ProjectID, site.ID))))
		}
		cfg := projectcontract.ParseSiteSettings(site.Settings)
		siteName = strings.TrimSpace(cfg.SiteName)
		if siteName == "" {
			siteName = strings.TrimSpace(site.Name)
		}
		siteBaseURL = SiteBaseURL(site.PrimaryDomain, cfg.Domain, "")
	}
	if (siteBaseURL == "" || siteName == "") && ports.Project != nil && strings.TrimSpace(p.ProjectID) != "" {
		proj, err := ports.Project.Detail(p.Ctx, &projectcontract.DetailReq{ID: p.ProjectID})
		if err != nil {
			return nil, fmt.Errorf("读取编译工程 %s: %w", p.ProjectID, err)
		}
		if proj == nil {
			return nil, fmt.Errorf("编译工程 %s 不存在", p.ProjectID)
		}
		cfg := projectcontract.ParseSiteSettings(proj.Settings)
		if siteName == "" {
			siteName = strings.TrimSpace(cfg.SiteName)
			if siteName == "" {
				siteName = strings.TrimSpace(proj.Name)
			}
		}
		if siteBaseURL == "" {
			siteBaseURL = NormalizeSiteBaseURL(cfg.Domain)
		}
	}
	if siteName != "" {
		opts = append(opts, builder.WithSiteName(siteName))
	}
	if siteBaseURL != "" {
		opts = append(opts, builder.WithSiteBaseURL(siteBaseURL))
	}
	if !p.L10nEntity.Empty() {
		opts = append(opts, builder.WithL10nEntity(p.L10nEntity))
	}
	if p.Plan != nil && p.Plan.L10n != nil {
		opts = append(opts, builder.WithL10nSnapshot(p.Plan.L10n))
	}

	inputs, policy, publishFact, lerr := siteLangInputsFor(ports, p)
	if lerr != nil {
		return nil, lerr
	}

	mode := SiteLangURLModeOf(p.Ctx, ports.Project, p.ProjectID)

	rule := LangURLRuleOf(mode, inputs.DefaultLang)
	if ports.Navigation != nil {
		opts = append(opts, builder.WithNavigationResolver(&NavigationAdapter{
			Svc: ports.Navigation, Project: ports.Project, Ctx: p.Ctx,
			ProjectID: p.ProjectID, Lang: p.Lang,

			Rule: &rule, SiteLangs: inputs.SiteLangs, BaseURL: siteBaseURL,
			Routes: routesOfPlan(p), Translator: ports.Translator,
			// 菜单链接命中冻结路由时登记被引用实体：被引用页改 slug 后本页自动待重建。
			OnRouteHit: func(entry publish.RouteEntry) {
				if usage := publish.CompileUsageFromContext(p.Ctx); usage != nil {
					usage.UseL10nEntity(entry.EntityType, entry.EntityID)
				}
			},
		}))
	}
	if lp := p.LogicalPath; lp != "" {

		if publishFact {
			frozen := PlanOfSiteLangInputs(inputs)
			if p.Plan != nil {
				frozen.References = p.Plan.References.Clone()
			}
			publish.CompileUsageFromContext(p.Ctx).SetPublicationPlan(frozen)
		}

		published := ports.RoutePublished
		if len(p.TargetLangs) == 0 {

			if published != nil && p.Lang != "" {
				if self, serr := SitePath(rule, p.Lang, lp); serr == nil {
					base, selfPath := published, self
					published = func(accessPath string) bool {
						return accessPath == selfPath || base(accessPath)
					}
				}
			}
		}
		alts, links := LocaleView(LocaleViewInput{
			Ctx: p.Ctx, Project: ports.Project, ProjectID: p.ProjectID,
			LogicalPath: lp, Lang: p.Lang,
			TargetLangs: p.TargetLangs, Published: published,

			SiteLangs: inputs.SiteLangs, DefaultLang: inputs.DefaultLang, Rule: &rule,
			SiteLangURLMode: string(mode),
			LangFallback:    policy,

			// 语言链接与 hreflang 只认本批冻结的路由，避免本地化 slug 被前缀替换猜错。
			Routes:  routesOfPlan(p),
			Entity:  p.L10nEntity,
			BaseURL: siteBaseURL,
		})
		if len(alts) > 1 {
			opts = append(opts, builder.WithAlternates(alts))
		}
		if len(links) > 1 {
			opts = append(opts, builder.WithLocaleLinks(links))
		}
	}

	if p.Lang != "" {
		opts = append(opts, builder.WithSiteLinkResolver(func(logical string) string {
			localized, serr := SitePath(rule, p.Lang, logical)
			if serr != nil {
				return logical
			}

			return absoluteSiteURLWithBase(siteBaseURL, seo.CanonicalPublicPath(localized))
		}))
	}
	if ports.MediaProbe != nil {
		opts = append(opts, builder.WithAssetProbe(func(url string) []core.AssetVariant {
			return assetVariants(ports.MediaProbe(p.Ctx, url))
		}))
	}
	if ports.MediaBatchProbe != nil {
		opts = append(opts, builder.WithAssetBatchProbe(func(urls []string) (map[string][]core.AssetVariant, error) {
			batch, err := ports.MediaBatchProbe(p.Ctx, urls)
			if err != nil {
				return nil, err
			}
			out := make(map[string][]core.AssetVariant, len(batch))
			for url, refs := range batch {
				out[url] = assetVariants(refs)
			}
			return out, nil
		}))
	}
	return opts, nil
}

func assetVariants(refs []mediacontract.VariantRef) []core.AssetVariant {
	out := make([]core.AssetVariant, 0, len(refs))
	for _, r := range refs {
		out = append(out, core.AssetVariant{
			URL: r.URL, WebPURL: r.WebPURL, Width: r.Width, Height: r.Height,
			OriginalWidth: r.OriginalWidth, OriginalHeight: r.OriginalHeight,
		})
	}
	return out
}
