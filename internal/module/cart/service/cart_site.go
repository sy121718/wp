package cartservice

import (
	"context"
	"strings"

	"go_wp/pkg/seo"
	"go_wp/pkg/web/sitehttps"
)

type cartSiteCtxKey struct{}

// CartSiteScope 描述当前购物车/结账请求的可信站点归属（由 HostRegistry 解析）。
type CartSiteScope struct {
	SiteID string
	Domain string
}

// WithSiteScope 将可信站点归属写入上下文。
func WithSiteScope(ctx context.Context, siteID, domain string) context.Context {
	return context.WithValue(ctx, cartSiteCtxKey{}, CartSiteScope{
		SiteID: strings.TrimSpace(siteID),
		Domain: strings.ToLower(strings.TrimSpace(domain)),
	})
}

// SiteScopeFromContext 读取当前请求的站点归属；未设置返回空值。
func SiteScopeFromContext(ctx context.Context) CartSiteScope {
	if ctx == nil {
		return CartSiteScope{}
	}
	sc, _ := ctx.Value(cartSiteCtxKey{}).(CartSiteScope)
	return sc
}

// siteOriginFromDomain 把站点域名归一为带协议的 origin（不带尾斜杠）。
func siteOriginFromDomain(domain string) string {
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "" {
		return ""
	}
	if strings.HasPrefix(d, "https://") || strings.HasPrefix(d, "http://") {
		return strings.TrimRight(d, "/")
	}
	scheme := "http"
	if sitehttps.Enabled() {
		scheme = "https"
	}
	return scheme + "://" + strings.TrimRight(d, "/")
}

// resolveSiteOrigin 优先使用请求站点域名，其次通过 SiteReader 查站点主域名，最后回落到 WP_SITE_BASE_URL。
func (s *Service) resolveSiteOrigin(ctx context.Context, projectID, siteID string) string {
	if sc := SiteScopeFromContext(ctx); sc.Domain != "" {
		if origin := siteOriginFromDomain(sc.Domain); origin != "" {
			return origin
		}
	}
	if s != nil && s.siteDomain != nil {
		pid, sid := strings.TrimSpace(projectID), strings.TrimSpace(siteID)
		if pid != "" && sid != "" {
			if domain, err := s.siteDomain(ctx, pid, sid); err == nil && strings.TrimSpace(domain) != "" {
				if origin := siteOriginFromDomain(domain); origin != "" {
					return origin
				}
			}
		}
	}
	return strings.TrimRight(seo.SiteBaseURL(), "/")
}
