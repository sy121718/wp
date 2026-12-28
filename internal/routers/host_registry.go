package routers

import (
	"context"
	"net/http"
	"time"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

type hostBindingCtxKey struct{}

// HostBindingFromCtx 从请求上下文读取 HostRegistry 解析出的不可变站点归属。
func HostBindingFromCtx(c *web.Ctx) (projectcontract.HostBinding, bool) {
	if c == nil || c.Request() == nil {
		return projectcontract.HostBinding{}, false
	}
	b, ok := c.Context().Value(hostBindingCtxKey{}).(projectcontract.HostBinding)
	return b, ok
}

// HostContextMiddleware 在访客入口按请求 Host 解析不可变快照：
//   - 命中已启用、已验证且未撤销站点时写入上下文；
//   - 未命中时返回 404 且绝不回落任何默认站点。
func HostContextMiddleware(resolver projectcontract.HostResolver) web.Middleware {
	return func(c *web.Ctx) {
		if resolver == nil {
			c.Next()
			return
		}
		b, ok := resolver.ResolveHost(c.Request().Host)
		if !ok {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		spaceDir, err := publish.SpaceRoot(publish.ActiveRoot(), b.PublicationSpace)
		if err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		domain := b.PrimaryHost
		if norm, nerr := projectcontract.NormalizeDomain(c.Request().Host); nerr == nil && norm != "" {
			domain = norm
		}
		c.Set(builtin.SiteSpaceRootKey, spaceDir)
		c.Set(builtin.SiteProjectIDKey, b.ProjectID)
		c.Set(builtin.SiteIDKey, b.SiteID)
		c.Set(builtin.SiteDomainKey, domain)
		c.Set(builtin.SiteSalesModeKey, b.SalesMode)
		ctx := context.WithValue(c.Context(), hostBindingCtxKey{}, b)
		c.SetRequest(c.Request().WithContext(ctx))
		c.Next()
	}
}

// ReloadHosts 按工程逐个进入 RLS 作用域重新装载不可变 HostRegistry 快照，
// 并返回独立的可签发证书域名集合（含已验证管理域名与已验证访客域名）。
func (a *Assembly) ReloadHosts(ctx context.Context, siteHTTPS bool) ([]string, error) {
	if a == nil || a.inner == nil || a.inner.hostRegistry == nil || a.inner.db == nil {
		return nil, nil
	}
	if a.inner.reloadFeatures != nil {
		if err := a.inner.reloadFeatures(ctx); err != nil {
			return nil, err
		}
	}
	err := a.inner.hostRegistry.Reload(ctx, func(ctx context.Context) (map[string]projectcontract.HostBinding, error) {
		return projectservice.LoadHostBindings(ctx, a.inner.db, siteHTTPS)
	})
	if err != nil {
		return nil, err
	}
	certDomains, cerr := projectservice.LoadCertEligibleDomains(ctx, a.inner.db)
	if cerr != nil {
		return nil, cerr
	}
	return certDomains, nil
}

// SetHostReloadHook 将站点/域名变更提交后的刷新回调接到 HostRegistry 与内嵌 Caddy 热重载。
func (a *Assembly) SetHostReloadHook(fn func(ctx context.Context) error) {
	if a == nil || a.inner == nil || a.inner.siteSvc == nil {
		return
	}
	a.inner.siteSvc.Link(projectservice.SiteLinkDeps{ReloadHook: fn})
}

// ManagedDomains 返回当前快照中全部已验证并生效的访客域名。
func (a *Assembly) ManagedDomains() []string {
	if a == nil || a.inner == nil || a.inner.hostRegistry == nil {
		return nil
	}
	return a.inner.hostRegistry.ManagedDomains()
}

// HostResolver 返回只读无锁 HostResolver。
func (a *Assembly) HostResolver() projectcontract.HostResolver {
	if a == nil || a.inner == nil || a.inner.hostRegistry == nil {
		return nil
	}
	return a.inner.hostRegistry
}

// SyncDomainCertStatuses 将内嵌 Caddy 证书扫描结果回写至 domain_claims。
func (a *Assembly) SyncDomainCertStatuses(ctx context.Context, certExpiry map[string]time.Time, caddyManaged bool, now time.Time) (int, error) {
	if a == nil || a.inner == nil || a.inner.db == nil {
		return 0, nil
	}
	return projectservice.SyncDomainCertStatuses(ctx, a.inner.db, certExpiry, caddyManaged, now)
}
