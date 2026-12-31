package routers

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go_wp/config"
	"go_wp/internal/middleware/builtin"
	contenthttp "go_wp/internal/module/content/http"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/csp"
	"go_wp/pkg/enums"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// appDebugMode 读当前配置的调试开关；读取失败按生产口径处理（模板链接降级而不是中断渲染）。
func appDebugMode() bool {
	snap, err := config.Current()
	if err != nil {
		return false
	}
	return strings.EqualFold(snap.Server.Mode, "debug")
}

// resolveCDNRuntime 按「后台系统设置 > config.yaml/环境变量」解析当前生效的边缘缓存时长与 Cloudflare 配置。
func resolveCDNRuntime(ctx context.Context, snap *config.Config, sysSvc *sysconfigservice.Service) (int, publish.CloudflareConfig) {
	var fallbackAge int
	var fallbackCF publish.CloudflareConfig
	if snap != nil {
		fallbackAge = snap.CDN.EdgeMaxAge
		fallbackCF = snap.CDN.Cloudflare
	}
	if sysSvc == nil {
		return fallbackAge, fallbackCF
	}
	return sysSvc.ResolveEffectiveCDN(ctx, fallbackAge, fallbackCF)
}

// refreshCDNRuntime 在后台系统设置保存后无重启热更新边缘缓存时长与 Cloudflare 刷新器。
func (a *assembly) refreshCDNRuntime(ctx context.Context, sysSvc *sysconfigservice.Service) {
	if a == nil {
		return
	}
	snap, _ := config.Current()
	edgeAge, cfCfg := resolveCDNRuntime(ctx, snap, sysSvc)
	a.cdnEdgeMaxAge.Store(int64(edgeAge))
	if a.cdnPurger != nil {
		a.cdnPurger.Reconfigure(cfCfg)
	}
}

// installCDNPurger 装配边缘缓存热状态与异步 Cloudflare 刷新器；未开启时零外部请求、后台热开启即刻生效。
func (a *assembly) installCDNPurger(snap *config.Config, sysSvc *sysconfigservice.Service) {
	if a == nil {
		return
	}
	edgeAge, cfCfg := resolveCDNRuntime(a.bgCtx, snap, sysSvc)
	a.cdnEdgeMaxAge.Store(int64(edgeAge))
	purger := publish.NewCloudflarePurger(cfCfg, nil)
	a.cdnPurger = purger
	a.unregisterCDNObserver = publish.RegisterChangeObserver(func(spaceID string, paths []string) {
		if a.hostRegistry == nil || !purger.Enabled() {
			return
		}
		domains := a.hostRegistry.DomainsForSpace(spaceID)
		if len(domains) == 0 {
			return
		}
		urls := purger.BuildURLs(domains, paths)
		purger.Enqueue(urls...)
	})
	a.tasks = append(a.tasks, lifecycle.BackgroundTask{
		Name:  "cdn.cloudflare_purge",
		Start: purger.Start,
	})
}

// installModules 按依赖顺序构造所有模块，主路由清单见 modules.go。
//
// 所有构造完成后连接双向端口，最后按主路由清单挂载。
func (a *assembly) installModules() error {
	snap, err := config.Current()
	if err != nil {
		return err
	}
	w := &moduleWiring{
		a: a, snap: snap,
		platform: a.newBasePlatform(),
		debug:    appDebugMode(),
		secret:   snap.App.Secret,
		appName:  snap.App.Name,
	}

	modules, err := mountModules(ModuleManifests(), func() ([]modulekit.Provider, error) {
		instances, err := w.wiredModules()
		if err != nil {
			return nil, err
		}
		// 在各模块注册路由前给后台组加上操作检查，确保路由级授权和数据范围先执行。
		claim := mw.AdminIdempotencyMiddleware(w.ai.OpenAPIIdem)
		w.platform.API = w.platform.API.WithBeforeHandler(claim)
		w.platform.AdminPages = w.platform.AdminPages.WithBeforeHandler(claim)
		w.platform.WorkbenchPages = w.platform.WorkbenchPages.WithBeforeHandler(claim)
		// 开放 API 网关必须在所有模块 Setup 之前就绪。
		a.installOpenAPIGateway(w)
		if err := a.linkModules(w); err != nil {
			return nil, err
		}
		w.content.Link(contenthttp.ContentDeps{PublicMiddleware: []web.Middleware{a.hostScopeMiddleware()}})
		return instances, nil
	})
	if err != nil {
		return err
	}
	a.signVitalVersion = w.analytics.Service.SignVitalVersion
	registerCaptchaRoute(w.platform)
	if err := w.builds.RegisterExecutors(w.pageSvc, w.presentations.Service); err != nil {
		return fmt.Errorf("注册 build 模块执行器: %w", err)
	}
	// 发现端点依赖全部 /api/v1 路由的 .OpenAPI 元数据，必须在 Setup 之后挂。
	a.installOpenAPIDiscovery(w)
	if err := checkRouteCollisions(a.router.Routes()); err != nil {
		return err
	}
	w.admin.Service.SetResourceRoutes(resourceRoutes(a.router))
	if w.ai != nil {
		w.ai.LinkOpenAPIRuntime(a.router, a.router.APIEntries()...)
	}
	var sysSvc *sysconfigservice.Service
	if w.sysconfig != nil {
		sysSvc = w.sysconfig.Service
	}
	a.installCDNPurger(snap, sysSvc)
	a.tasks = append(a.tasks, moduleTasks(modules)...)
	bindOptionalTasks(w.projects.Service, a.tasks)
	return nil
}

func (a *assembly) setupStaticFace(router *web.Router) {
	router.POST(accessUnlockPath,
		a.hostSpaceMiddleware(),
		mw.RequestRateLimitMiddleware(10, time.Minute),
		builtin.AccessUnlockHandler())

	router.Group(siteFacePath, a.siteFaceChain(siteFacePath)...).Stream().GET("/{path...}", func(c *web.Ctx) { c.AbortWithStatus(http.StatusNotFound) })

	chain := a.siteFaceChain(siteFaceRootPath)
	noRoute := make([]web.Middleware, 0, len(chain)+1)
	noRoute = append(noRoute, controlPlaneNotFoundShortCircuit)
	noRoute = append(noRoute, chain...)
	router.NoRoute(web.Chain(noRoute, a.notFoundHandler())...)
}

// controlPlaneNotFoundShortCircuit 在进入访客静态链之前拦截控制面 404，
// 避免控制面 404 的严格 CSP 被访客支付 SDK 篡改，也避免独立管理域名在 hostSpaceMiddleware 被短路成空 404。
func controlPlaneNotFoundShortCircuit(c *web.Ctx) {
	cleaned := path.Clean("/" + strings.TrimPrefix(c.Request().URL.Path, "/"))
	if isControlPlanePath(cleaned) {
		view.FailScene(c, "router", enums.Err(enums.ErrNotFound))
		c.Abort()
		return
	}
	c.Next()
}

const accessUnlockPath = builtin.AccessUnlockPath

func (a *assembly) siteFaceChain(prefix string) []web.Middleware {
	chain := []web.Middleware{allowVisitorPaymentSDK, a.hostSpaceMiddleware()}
	if a.visitorChallenge != nil {
		chain = append(chain, a.allowVisitorChallenge)
	}
	return append(chain,
		builtin.AccessGuardMiddleware(prefix),
		builtin.SiteRedirectMiddleware(prefix),
		siteCanonicalRedirectMiddleware(prefix),
		// 静态路由先于模块挂载，启动完成后读取已装配的签发器。
		func(c *web.Ctx) {
			builtin.SetSiteVitalVersion(c, a.signVitalVersion)
			c.Next()
		},
		builtin.SiteCacheMiddlewareWithProvider(func() int { return int(a.cdnEdgeMaxAge.Load()) }),
		builtin.PrecompressedAssetMiddleware(prefix),
		mw.StaticGzipMiddleware(),
		siteFileServeMiddleware(prefix),
	)
}

// hostSpaceMiddleware 在 HostRegistry 存在时按请求 Host 解析不可变站点空间。
// 快照未就绪（Generation()==0）或未知/停用/撤销 Host 均返回 404 fail-closed，绝不回落默认站。
func (a *assembly) hostSpaceMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		if a == nil || a.hostRegistry == nil {
			c.Next()
			return
		}
		HostContextMiddleware(a.hostRegistry)(c)
	}
}

// HostScopeMiddleware 仅按请求 Host 解析不可变快照并写入可信站点归属上下文，
// 不解析发布空间目录（publish.SpaceRoot），供访客业务 API 路由组使用。
// 未命中、未就绪或不完整的快照都不能把请求交给业务端点。
func HostScopeMiddleware(resolver projectcontract.HostResolver) web.Middleware {
	return requireHostScope(resolver, func(c *web.Ctx) {
		view.FailScene(c, "router", enums.Err(enums.ErrNotFound))
		c.Abort()
	})
}

// 采集协议对无法归属的请求也返回空响应，不进入采集链。
func collectHostScopeMiddleware(resolver projectcontract.HostResolver) web.Middleware {
	return requireHostScope(resolver, func(c *web.Ctx) { c.AbortWithStatus(http.StatusNoContent) })
}

func requireHostScope(resolver projectcontract.HostResolver, missing web.Middleware) web.Middleware {
	return func(c *web.Ctx) {
		if resolver == nil {
			missing(c)
			return
		}
		b, ok := resolver.ResolveHost(c.Request().Host)
		if !ok || strings.TrimSpace(b.ProjectID) == "" || strings.TrimSpace(b.SiteID) == "" {
			missing(c)
			return
		}
		domain := b.PrimaryHost
		if norm, nerr := projectcontract.NormalizeDomain(c.Request().Host); nerr == nil && norm != "" {
			domain = norm
		}
		c.Set(builtin.SiteProjectIDKey, b.ProjectID)
		c.Set(builtin.SiteIDKey, b.SiteID)
		c.Set(builtin.SiteDomainKey, domain)
		c.Set(builtin.SiteSalesModeKey, b.SalesMode)
		ctx := context.WithValue(c.Context(), hostBindingCtxKey{}, b)
		c.SetRequest(c.Request().WithContext(ctx))
		c.Next()
	}
}

// hostScopeMiddleware 在访客业务 API 上仅解析可信 Host 写入站点归属上下文，
// 不套用静态发布空间链（不调 publish.SpaceRoot，也不接管整页 GET 静态响应）。
func (a *assembly) hostScopeMiddleware() web.Middleware {
	if a == nil {
		return HostScopeMiddleware(nil)
	}
	return HostScopeMiddleware(a.hostRegistry)
}

// 发布面常用策略在启动时合并。已有额外来源的响应仍按实际指令合并。
var paymentPolicy = withPaymentSources(csp.VisitorPolicy)
var challengePolicy = withChallengeSources(paymentPolicy)

func withPaymentSources(policy string) string {
	const (
		widget1 = "https://widget.cartadicreditopay.com"
		widget2 = "https://stg-gateway.wintopay.com"
		shield  = "https://js.cartadicreditopay.com"
		api     = "https://api.cartadicreditopay.com"
	)
	policy = mergeCSPDirectiveSources(policy, "script-src", "'self'", "'unsafe-inline'", widget1, widget2, shield)
	policy = mergeCSPDirectiveSources(policy, "frame-src", "'self'", widget1, widget2)
	policy = mergeCSPDirectiveSources(policy, "connect-src", "'self'", widget1, widget2, shield, api)
	return policy
}
func withChallengeSources(policy string) string {
	const origin = "https://challenges.cloudflare.com"
	policy = mergeCSPDirectiveSources(policy, "script-src", "'self'", origin)
	return mergeCSPDirectiveSources(policy, "frame-src", "'self'", origin)
}

func allowVisitorPaymentSDK(c *web.Ctx) {
	headers := c.Header()
	if policy := headers.Get("Content-Security-Policy"); policy != "" {
		if policy == csp.VisitorPolicy {
			policy = paymentPolicy
		} else if policy != paymentPolicy {
			policy = withPaymentSources(policy)
		}
		headers.Set("Content-Security-Policy", policy)
	}
	c.Next()
}

func mergeCSPDirectiveSources(policy, name string, extras ...string) string {
	parts := strings.Split(policy, ";")
	out := make([]string, 0, len(parts)+1)
	found := false
	for _, raw := range parts {
		d := strings.TrimSpace(raw)
		if d == "" {
			continue
		}
		fields := strings.Fields(d)
		if fields[0] == name {
			found = true
			seen := make(map[string]struct{}, len(fields)+len(extras))
			merged := make([]string, 0, len(fields)+len(extras))
			merged = append(merged, fields[0])
			for _, tok := range fields[1:] {
				if _, ok := seen[tok]; ok {
					continue
				}
				seen[tok] = struct{}{}
				merged = append(merged, tok)
			}
			for _, tok := range extras {
				if _, ok := seen[tok]; ok {
					continue
				}
				seen[tok] = struct{}{}
				merged = append(merged, tok)
			}
			d = strings.Join(merged, " ")
		}
		out = append(out, d)
	}
	if !found {
		seen := make(map[string]struct{}, len(extras))
		merged := make([]string, 0, len(extras)+1)
		merged = append(merged, name)
		for _, tok := range extras {
			if _, ok := seen[tok]; ok {
				continue
			}
			seen[tok] = struct{}{}
			merged = append(merged, tok)
		}
		out = append(out, strings.Join(merged, " "))
	}
	return strings.Join(out, "; ")
}

// siteCanonicalRedirectMiddleware 在缓存与预压缩响应之前处理 /site 下目录与显式 index.html 的规范 301，
// 避免带 Accept-Encoding: gzip 的请求被 PrecompressedAssetMiddleware 直接以 200 拦截。
func siteCanonicalRedirectMiddleware(prefix string) web.Middleware {
	return func(c *web.Ctx) {
		if prefix == "" || (c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead) {
			c.Next()
			return
		}
		file, index := builtin.SiteResponseFile(c, prefix)
		if file == "" {
			c.Next()
			return
		}
		u := *c.Request().URL
		if index && !strings.HasSuffix(u.Path, "/") || strings.HasSuffix(u.Path, "/index.html") {
			if index {
				u.Path += "/"
			} else {
				u.Path = strings.TrimSuffix(u.Path, "index.html")
			}
			c.Redirect(http.StatusMovedPermanently, u.RequestURI())
			c.Abort()
			return
		}
		c.Next()
	}
}

func siteFileServeMiddleware(prefix string) web.Middleware {
	return func(c *web.Ctx) {
		if c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead {
			c.Next()
			return
		}
		file, _ := builtin.SiteResponseFile(c, prefix)
		if file == "" {
			c.Next()
			return
		}
		serveArtifactFile(c, file)
	}
}

func serveArtifactFile(c *web.Ctx, path string) {
	f, err := os.Open(path)
	if err != nil {
		c.Next()
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		c.Next()
		return
	}

	c.SetHeader("Content-Type", publish.AssetContentType(path))
	http.ServeContent(c.Writer(), c.Request(), filepath.Base(path), st.ModTime(), f)
	c.Abort()
}

const siteFacePath = "/site"

const siteFaceRootPath = ""

func (a *assembly) notFoundHandler() web.Middleware {
	return func(c *web.Ctx) {
		if isControlPlanePath(c.Request().URL.Path) {
			view.FailScene(c, "router", enums.Err(enums.ErrNotFound))
			return
		}
		if a.serveSiteNotFoundPage(c, siteFaceRootPath) {
			return
		}
		view.FailScene(c, "router", enums.Err(enums.ErrNotFound))
	}
}

var controlPlanePrefixes = []string{
	"/api", "/admin", "/workbench",
	"/storage", "/static",
	"/livez", "/readyz",
}

var controlPlaneSubtrees = []string{
	"/analytics/", "/payment/",
}

func isControlPlanePath(p string) bool {
	for _, root := range controlPlanePrefixes {
		if p == root || strings.HasPrefix(p, root+"/") {
			return true
		}
	}
	for _, sub := range controlPlaneSubtrees {
		if strings.HasPrefix(p, sub) {
			return true
		}
	}
	return false
}

func (a *assembly) serveSiteNotFoundPage(c *web.Ctx, prefix string) bool {
	if _, inFace := builtin.SiteFaceRel(prefix, c.Request().URL.Path); !inFace {
		return false
	}
	root := ""
	if v, ok := c.Get(builtin.SiteSpaceRootKey); ok {
		if s, ok := v.(string); ok && s != "" {
			root = s
		}
	}
	// 多站模式（配置了 HostRegistry）下未解析到站点空间时严禁回落全局 ActiveRoot。
	if root == "" {
		if a != nil && a.hostRegistry != nil {
			return false
		}
		root = publish.ActiveRoot()
	}
	body, ok := publish.ReadNotFoundPage(root)
	if !ok {
		return false
	}
	c.Bytes(http.StatusNotFound, "text/html; charset=utf-8", body)
	return true
}

// allowVisitorChallenge 只在已核验且开启挑战的站点放行脚本和嵌入帧，保留现有支付组件来源。
func (a *assembly) allowVisitorChallenge(c *web.Ctx) {
	_, _, domain, _, ok := builtin.SiteScopeFromCtx(c)
	if ok && (a.visitorChallenge.Enabled(domain, "site_login") || a.visitorChallenge.Enabled(domain, "register")) {
		if policy := c.Header().Get("Content-Security-Policy"); policy != "" {
			if policy == paymentPolicy {
				policy = challengePolicy
			} else {
				policy = withChallengeSources(policy)
			}
			c.SetHeader("Content-Security-Policy", policy)
		}
	}
	c.Next()
}
