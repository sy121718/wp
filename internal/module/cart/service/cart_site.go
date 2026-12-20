package cartservice

import (
	"context"
	"strings"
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
