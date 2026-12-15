package pipeline

import (
	"context"
	"errors"
	"fmt"
	"go_wp/pkg/publish"
	"net/url"
	"os"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/seo"
)

type SiteRouteEntry struct {
	Lang string
	Path string
}

func LangURLRuleForProject(ctx context.Context, project projectcontract.ProjectReader, projectID string) publish.LangURLRule {
	return LangURLRuleForProjectWithDefault(ctx, project, projectID, projectcontract.DefaultLocale(ctx, project, projectID))
}

func LangURLRuleForProjectWithDefault(ctx context.Context, project projectcontract.ProjectReader, projectID, defaultLang string) publish.LangURLRule {
	return LangURLRuleOf(SiteLangURLModeOf(ctx, project, projectID), defaultLang)
}

func SiteLangURLModeOf(ctx context.Context, project projectcontract.ProjectReader, projectID string) i18n.SiteLangURLMode {
	if project != nil && strings.TrimSpace(projectID) != "" {
		raw, err := project.SiteLangURLMode(ctx, projectID)
		if err != nil {
			logger.Scene("settings").With("project", projectID).
				Error(err, "读取站点语言 URL 方案失败，回退全局默认方案")
		} else if trimmed := strings.TrimSpace(raw); trimmed != "" {
			mode, perr := i18n.ParseSiteLangURLMode(trimmed)
			if perr != nil {
				logger.Scene("settings").With("project", projectID).With("raw", raw).
					Error(perr, "站点语言 URL 方案取值非法，回退全局默认方案")
			} else {
				return mode
			}
		}
	}
	return i18n.DefaultSiteLangURLMode()
}

func LangURLRuleOf(mode i18n.SiteLangURLMode, defaultLang string) publish.LangURLRule {
	return publish.NewLangURLRule(
		i18n.SiteLangURLsSeparated(mode),
		i18n.SiteLangURLPrefixDefault(mode),
		defaultLang,
		i18n.URLCodeOverrides(),
	)
}

type LangFallback int

const (
	LangFallbackVisible LangFallback = iota

	LangFallbackForbidden
)

var ErrLangTableUnavailable = errors.New("站点语言清单不可读")

func ResolveSiteLangs(ctx context.Context, project projectcontract.ProjectReader, projectID string, policy LangFallback) ([]string, error) {
	if project != nil && strings.TrimSpace(projectID) != "" {
		langs, err := project.EnabledLangs(ctx, projectID)
		if err == nil && len(langs) > 0 {
			return langs, nil
		}
		if err != nil {
			if policy == LangFallbackForbidden {
				return nil, fmt.Errorf("%w: 工程 %s: %v", ErrLangTableUnavailable, projectID, err)
			}
			logger.Scene("build").With("projectId", projectID).
				Error(err, "启用语言清单读取失败，已降级为默认语言单语言构建")
			return []string{i18n.GetDefaultLang()}, nil
		}

		if policy == LangFallbackForbidden {
			return nil, fmt.Errorf("%w: 工程 %s 的语言清单为空", ErrLangTableUnavailable, projectID)
		}
		return []string{i18n.GetDefaultLang()}, nil
	}

	if policy == LangFallbackForbidden {
		return nil, fmt.Errorf("%w: 缺少工程上下文（projectId=%q）", ErrLangTableUnavailable, projectID)
	}
	return []string{i18n.GetDefaultLang()}, nil
}

func EnabledLangs(ctx context.Context, project projectcontract.ProjectReader, projectID string) []string {
	langs, _ := ResolveSiteLangs(ctx, project, projectID, LangFallbackVisible)
	return langs
}

type SiteLangInputs struct {
	SiteLangs []string

	DefaultLang string
}

func SiteLangInputsOfPlan(plan *publish.PublicationPlan) (SiteLangInputs, bool) {
	if plan == nil {
		return SiteLangInputs{}, false
	}
	n := plan.Normalize()
	if len(n.SiteLangs) == 0 {
		return SiteLangInputs{}, false
	}
	if n.DefaultLang == "" {

		n.DefaultLang = n.SiteLangs[0]
	}
	return SiteLangInputs{SiteLangs: n.SiteLangs, DefaultLang: n.DefaultLang}, true
}

func PlanOfSiteLangInputs(in SiteLangInputs) publish.PublicationPlan {
	return publish.PublicationPlan{SiteLangs: in.SiteLangs, DefaultLang: in.DefaultLang}.Normalize()
}

func ResolveSiteLangInputs(ctx context.Context, project projectcontract.ProjectReader, projectID string, policy LangFallback) (SiteLangInputs, error) {
	langs, err := ResolveSiteLangs(ctx, project, projectID, policy)
	if err != nil {
		return SiteLangInputs{}, err
	}
	return SiteLangInputs{SiteLangs: langs, DefaultLang: projectcontract.DefaultLocale(ctx, project, projectID)}, nil
}

func SitePath(rule publish.LangURLRule, lang, logical string) (string, error) {
	return rule.Path(lang, logical)
}

func LocalizeMenuURL(ctx context.Context, project projectcontract.ProjectReader, projectID, lang, raw string) string {
	return LocalizeMenuURLWith(LangURLRuleForProject(ctx, project, projectID), EnabledLangs(ctx, project, projectID), lang, raw)
}

// LocalizeMenuURLWithRoutes 先用冻结路由表把站内链接换成本批激活的目标语言路径，
// 命中不到（非本批实体）才回退按规则拼前缀，避免本地化 slug 被前缀替换指到 404。
func LocalizeMenuURLWithRoutes(rule publish.LangURLRule, langs []string, lang, raw string, routes *publish.RouteMapSnapshot) string {
	localized, _, _ := LookupLocalizedMenuURL(rule, langs, lang, raw, routes)
	return localized
}

// LookupLocalizedMenuURL 同 LocalizeMenuURLWithRoutes，额外返回命中的路由条目。
//
// 命中意味着本次构建读到了那个实体的路径事实：调用方据此登记
// l10n:<type>:<id> 依赖，被引用实体改 slug 时引用方才会自动失效。
func LookupLocalizedMenuURL(rule publish.LangURLRule, langs []string, lang, raw string, routes *publish.RouteMapSnapshot) (string, publish.RouteEntry, bool) {
	return LookupLocalizedMenuURLWithBase(rule, langs, lang, raw, routes, "")
}

// LookupLocalizedMenuURLWithBase 与 LookupLocalizedMenuURL 相同，但用注入的工程站点基准 URL
// 绝对化菜单链接（未注入时回退进程级 WP_SITE_BASE_URL）。
func LookupLocalizedMenuURLWithBase(rule publish.LangURLRule, langs []string, lang, raw string, routes *publish.RouteMapSnapshot, base string) (string, publish.RouteEntry, bool) {
	u := strings.TrimSpace(raw)
	if u == "" || !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") {
		return raw, publish.RouteEntry{}, false
	}
	if routes != nil {
		if entry, ok := routes.ByPath(seo.CanonicalPublicPath(u)); ok {
			if p, hit := routes.Path(entry.EntityType, entry.EntityID, lang); hit && strings.TrimSpace(p) != "" {
				return absoluteSiteURLWithBase(base, seo.CanonicalPublicPath(p)), entry, true
			}
		}
	}
	return LocalizeMenuURLWithBase(rule, langs, lang, raw, base), publish.RouteEntry{}, false
}

func LocalizeMenuURLWith(rule publish.LangURLRule, langs []string, lang, raw string) string {
	return LocalizeMenuURLWithBase(rule, langs, lang, raw, "")
}

func LocalizeMenuURLWithBase(rule publish.LangURLRule, langs []string, lang, raw, base string) string {
	u := strings.TrimSpace(raw)
	if u == "" || !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") {
		return raw
	}
	u = seo.CanonicalPublicPath(u)
	if _, logical, ok := rule.Locate(u, langs); ok {
		u = logical
	}
	p, err := SitePath(rule, lang, u)
	if err != nil {
		return raw
	}
	return absoluteSiteURLWithBase(base, seo.CanonicalPublicPath(p))
}

func AbsoluteSiteURL(pathOrURL string) string {
	return seo.AbsoluteSiteURL(pathOrURL)
}

// NormalizeSiteBaseURL 把工程站点域名归一为绝对基准 URL（缺 scheme 补 https://，去尾部斜杠）。
func NormalizeSiteBaseURL(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/")
}

// absoluteSiteURLWithBase 按注入的站点基准 URL 把站内路径绝对化；base 为空回退进程级配置。
func absoluteSiteURLWithBase(base, pathOrURL string) string {
	if strings.TrimSpace(base) == "" {
		return seo.AbsoluteSiteURL(pathOrURL)
	}
	v := strings.TrimSpace(pathOrURL)
	if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") {
		return pathOrURL
	}
	return seo.JoinURL(strings.TrimRight(strings.TrimSpace(base), "/"), v)
}

func SiteRouteEntries(ctx context.Context, project projectcontract.ProjectReader, projectID, logical string) ([]SiteRouteEntry, error) {
	return siteRouteEntriesForLangs(LangURLRuleForProject(ctx, project, projectID), EnabledLangs(ctx, project, projectID), logical)
}

func siteRouteEntriesForLangs(rule publish.LangURLRule, langs []string, logical string) ([]SiteRouteEntry, error) {
	return siteRouteEntriesForEntity(rule, langs, logical, nil, l10n.EntityRef{})
}

// siteRouteEntriesForEntity 优先用冻结路由表解析每个语种的规范路径：
// 本地化 slug 与主语言不同时，绝不能靠替换语言前缀猜路径。
func siteRouteEntriesForEntity(rule publish.LangURLRule, langs []string, logical string, routes *publish.RouteMapSnapshot, entity l10n.EntityRef) ([]SiteRouteEntry, error) {
	if err := rule.Validate(langs); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]SiteRouteEntry, 0, len(langs))
	for _, lang := range langs {
		p, err := sitePathForLang(rule, lang, logical, routes, entity)
		if err != nil {
			return nil, err
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, SiteRouteEntry{Lang: lang, Path: p})
	}
	return out, nil
}

// CanonicalPathOf 与 CanonicalPath 同义，但直接收路由表（presentation 等只冻结路由的调用方）。
func CanonicalPathOf(routes *publish.RouteMapSnapshot, entity l10n.EntityRef, lang, fallback string) string {
	if routes == nil || entity.Empty() || strings.TrimSpace(entity.ID) == "" {
		return fallback
	}
	if p, ok := routes.Path(entity.Type, entity.ID, lang); ok && strings.TrimSpace(p) != "" {
		return p
	}
	return fallback
}

// CanonicalPath 返回实体在指定语种下的规范路径：冻结快照命中即用，否则用 fallback。
// 编译期的 canonical 与 og:url 必须走它，不能自己拼语言前缀。
func CanonicalPath(plan *publish.PublicationPlan, entity l10n.EntityRef, lang, fallback string) string {
	if plan != nil && plan.Routes != nil && !entity.Empty() && strings.TrimSpace(entity.ID) != "" {
		if p, ok := plan.Routes.Path(entity.Type, entity.ID, lang); ok && strings.TrimSpace(p) != "" {
			return p
		}
	}
	return fallback
}

// sitePathForLang 解析某语种的规范路径：冻结路由命中即用，未命中才回退规则拼路径。
func sitePathForLang(rule publish.LangURLRule, lang, logical string, routes *publish.RouteMapSnapshot, entity l10n.EntityRef) (string, error) {
	if routes != nil && !entity.Empty() && strings.TrimSpace(entity.ID) != "" {
		if p, ok := routes.Path(entity.Type, entity.ID, lang); ok && strings.TrimSpace(p) != "" {
			return p, nil
		}
	}
	return SitePath(rule, lang, logical)
}

type LocaleViewInput struct {
	Ctx         context.Context
	Project     projectcontract.ProjectReader
	ProjectID   string
	LogicalPath string
	Lang        string

	TargetLangs []string

	Published func(accessPath string) bool

	SiteLangs []string

	DefaultLang string

	Rule *publish.LangURLRule

	SiteLangURLMode string

	// BaseURL 是工程站点域名基准；为空时回退进程级 WP_SITE_BASE_URL。
	BaseURL string

	LangFallback LangFallback

	// Routes 是本批冻结的「实体 + 语种 → 规范路径」，语言链接与 hreflang 只读它。
	Routes *publish.RouteMapSnapshot

	// Entity 是本次编译的主体；Routes 命中它时以冻结路径为准，不再拼前缀。
	Entity l10n.EntityRef
}

func LocaleView(in LocaleViewInput) (alts []builder.Alternate, links []core.LocaleLink) {

	mode, perr := i18n.ParseSiteLangURLMode(in.SiteLangURLMode)
	if perr != nil || strings.TrimSpace(in.SiteLangURLMode) == "" {
		mode = SiteLangURLModeOf(in.Ctx, in.Project, in.ProjectID)
	}
	if !i18n.SiteLangURLsSeparated(mode) || strings.TrimSpace(in.ProjectID) == "" || strings.TrimSpace(in.LogicalPath) == "" {
		return nil, nil
	}

	langs := in.TargetLangs
	if len(langs) == 0 {
		langs = in.SiteLangs
	}
	if len(langs) == 0 {
		resolved, err := ResolveSiteLangs(in.Ctx, in.Project, in.ProjectID, in.LangFallback)
		if err != nil {

			return nil, nil
		}
		langs = resolved
	}

	defaultLang := strings.TrimSpace(in.DefaultLang)
	if defaultLang == "" {
		defaultLang = projectcontract.DefaultLocale(in.Ctx, in.Project, in.ProjectID)
	}
	rule := LangURLRuleOf(mode, defaultLang)
	if in.Rule != nil {
		rule = *in.Rule
	}
	entries, err := siteRouteEntriesForEntity(rule, langs, in.LogicalPath, in.Routes, in.Entity)
	if err != nil || len(entries) < 2 {
		return nil, nil
	}
	if len(in.TargetLangs) == 0 {
		entries = filterPublishedLocales(entries, in.Lang, in.Published)
		if len(entries) < 2 {
			return nil, nil
		}
	}
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	if base == "" {
		base = strings.TrimSpace(os.Getenv("WP_SITE_BASE_URL"))
	}
	alts = make([]builder.Alternate, 0, len(entries))
	links = make([]core.LocaleLink, 0, len(entries))
	for _, e := range entries {
		pubPath := seo.CanonicalPublicPath(e.Path)
		alts = append(alts, builder.Alternate{
			Lang: e.Lang, Href: seo.JoinURL(base, pubPath), Default: e.Lang == defaultLang,
		})
		links = append(links, core.LocaleLink{Lang: e.Lang, Href: pubPath, Current: e.Lang == in.Lang})
	}
	return alts, links
}

func filterPublishedLocales(entries []SiteRouteEntry, currentLang string, published func(accessPath string) bool) []SiteRouteEntry {
	if published == nil {
		return entries
	}
	out := make([]SiteRouteEntry, 0, len(entries))
	for _, e := range entries {
		if e.Lang != currentLang && !published(e.Path) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func LogicalPathOf(ctx context.Context, project projectcontract.ProjectReader, projectID, accessPath string) string {
	u := strings.TrimSpace(accessPath)
	if u == "" {
		return ""
	}
	rule := LangURLRuleForProject(ctx, project, projectID)
	if _, logical, ok := rule.Locate(u, EnabledLangs(ctx, project, projectID)); ok {
		return logical
	}
	return u
}
