package pipeline

import (
	"context"
	"go_wp/pkg/publish"
	"strings"

	"go_wp/internal/builder/commerceport"
	mediacontract "go_wp/internal/module/media/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/seo"
)

type SiteCompilePorts struct {
	Project    projectcontract.ProjectReader
	Navigation NavigationTreeReader

	RoutePublished func(accessPath string) bool

	MediaProbe func(ctx context.Context, url string) []mediacontract.VariantRef

	// Translator 是菜单文案与内容数据的内容译文读口（sys_localization 已审译文）。
	Translator l10n.SourceTranslator
}

type SiteCompileParams struct {
	Ctx         context.Context
	ProjectID   string
	SiteID      string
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

func SiteCompileOptions(ports SiteCompilePorts, p SiteCompileParams) (opts []builder.CompileOption, err error) {
	opts = append(opts, builder.WithProjectID(p.ProjectID))
	// 工程预览未指定站点时保持关闭，不能冒用其他站点已经开放的功能。
	if features, ok := ports.Project.(projectcontract.FeatureReader); ok && p.SiteID != "" {
		opts = append(opts, builder.WithRenderAttachment(commerceport.FeatureOption(features.Features(p.ProjectID, p.SiteID))))
	}
	if !p.L10nEntity.Empty() {
		opts = append(opts, builder.WithL10nEntity(p.L10nEntity))
	}
	if p.Plan != nil && p.Plan.L10n != nil {
		opts = append(opts, builder.WithL10nSnapshot(p.Plan.L10n))
	}
	if cp := p.CurrentPath; cp != "" {
		opts = append(opts, builder.WithCurrentPath(cp))
	}
	siteBaseURL := ""
	if ports.Project != nil && strings.TrimSpace(p.ProjectID) != "" {
		if proj, derr := ports.Project.Detail(p.Ctx, &projectcontract.DetailReq{ID: p.ProjectID}); derr == nil && proj != nil {
			siteName := strings.TrimSpace(proj.Name)
			if len(proj.Settings) > 0 {
				var cfg struct {
					SiteName string `json:"siteName"`
				}
				if json.Unmarshal(proj.Settings, &cfg) == nil && strings.TrimSpace(cfg.SiteName) != "" {
					siteName = strings.TrimSpace(cfg.SiteName)
				}
			}
			if siteName != "" {
				opts = append(opts, builder.WithSiteName(siteName))
			}
			if siteCfg := projectcontract.ParseSiteSettings(proj.Settings); strings.TrimSpace(siteCfg.Domain) != "" {
				if base := NormalizeSiteBaseURL(siteCfg.Domain); base != "" {
					siteBaseURL = base
					opts = append(opts, builder.WithSiteBaseURL(base))
				}
			}
		}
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
		probe := ports.MediaProbe
		opts = append(opts, builder.WithAssetProbe(func(url string) []core.AssetVariant {
			refs := probe(p.Ctx, url)
			out := make([]core.AssetVariant, 0, len(refs))
			for _, r := range refs {
				out = append(out, core.AssetVariant{
					URL: r.URL, Width: r.Width, Height: r.Height,
					OriginalWidth: r.OriginalWidth, OriginalHeight: r.OriginalHeight,
				})
			}
			return out
		}))
	}
	return opts, nil
}
