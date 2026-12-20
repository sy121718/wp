package routers

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go_wp/config"
	"go_wp/internal/middleware/builtin"
	contenthttp "go_wp/internal/module/content/inbound/http"
	projectcontract "go_wp/internal/module/project/contract"
	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func SetupRoutes(router *web.Router, ready func() error) {
	SetupRoutesWithContext(context.Background(), router, ready)
}

// SetupRoutesWithContext 装配路由，并让后台循环挂在这个 ctx 上。
//
// 进程收尾时调用方先 cancel 再 Shutdown：循环在取消后立刻停止领取新任务，
// 不会出现「库已经关了，worker 还在领任务」。
// 不传 ctx 的 SetupRoutes 保留给测试与历史调用点，它等价于一个永不过期的 ctx。
func SetupRoutesWithContext(ctx context.Context, router *web.Router, ready func() error) {
	a := newAssembly(ctx, router)
	if err := runAssembly(a, ready, true); err != nil && err != ErrPlatformNotReady {
		panic(err)
	}
}

// appDebugMode 读当前配置的调试开关；读取失败按生产口径处理（模板链接降级而不是中断渲染）。
func appDebugMode() bool {
	snap, err := config.Current()
	if err != nil {
		return false
	}
	return strings.EqualFold(snap.Server.Mode, "debug")
}

// installModules 是应用装配里唯一的业务模块清单。
//
// 构造顺序只由依赖决定；按域拆分在 install_*.go，模块自己的路由、页面、任务仍归模块入口。
func (a *assembly) installModules() error {
	snap, err := config.Current()
	if err != nil {
		return err
	}
	w := &moduleWiring{
		platform: a.newBasePlatform(),
		debug:    appDebugMode(),
		secret:   snap.App.Secret,
		appName:  snap.App.Name,
	}

	a.installFoundation(w)
	a.installContentCore(w)
	a.installCommerce(w)
	a.installPublishing(w)
	a.installInsight(w)

	// /api/v1 网关组在任何模块 Setup 之前建好：业务模块 Setup 把开放 API 端点挂到 p.OpenAPI。
	a.installOpenAPIGateway(w)

	if err := a.linkModules(w); err != nil {
		return err
	}
	if w.content != nil {
		w.content.Link(contenthttp.ContentDeps{PublicMiddleware: []web.Middleware{a.hostScopeMiddleware()}})
	}
	if w.users != nil {
		w.users.Link(userhttp.UserDeps{PublicMiddleware: []web.Middleware{a.hostScopeMiddleware()}})
	}
	if err := a.setupModules(w); err != nil {
		return err
	}
	// 发现端点依赖全部 /api/v1 路由的 .OpenAPI 元数据，必须在 Setup 之后挂。
	a.installOpenAPIDiscovery(w)
	if w.ai != nil {
		w.ai.LinkOpenAPIRuntime(a.router)
	}
	a.registerTasks(w)
	return nil
}

func (a *assembly) setupStaticFace(router *web.Router) {
	router.POST(accessUnlockPath,
		a.hostSpaceMiddleware(),
		mw.RequestRateLimitMiddleware(10, time.Minute),
		builtin.AccessUnlockHandler())

	router.Group(siteFacePath, a.siteFaceChain(siteFacePath)...).HandleWithProtocol(http.MethodGet, "/{path...}", web.ProtocolStream, func(c *web.Ctx) { c.AbortWithStatus(http.StatusNotFound) })

	chain := a.siteFaceChain(siteFaceRootPath)
	router.NoRoute(web.Chain(chain, notFoundHandler())...)
}

const accessUnlockPath = builtin.AccessUnlockPath

func (a *assembly) siteFaceChain(prefix string) []web.Middleware {
	return []web.Middleware{
		allowVisitorPaymentSDK,
		a.hostSpaceMiddleware(),
		builtin.SiteRedirectMiddleware(prefix),
		builtin.AccessGuardMiddleware(prefix),
		builtin.SiteCacheMiddleware(),
		builtin.PrecompressedAssetMiddleware(prefix),
		mw.StaticGzipMiddleware(),
		siteFileServeMiddleware(prefix),
	}
}

// hostSpaceMiddleware 在 HostRegistry 存在且已完成首次快照装载后按请求 Host 解析不可变站点空间。
// 未知/停用/撤销 Host 返回 404，绝不回落默认站。
func (a *assembly) hostSpaceMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		if a == nil || a.hostRegistry == nil || a.hostRegistry.Generation() == 0 {
			c.Next()
			return
		}
		HostContextMiddleware(a.hostRegistry)(c)
	}
}

// HostScopeMiddleware 仅按请求 Host 解析不可变快照并写入可信站点归属上下文，
// 不解析发布空间目录（publish.SpaceRoot），供访客业务 API 路由组使用。
// 未命中已启用/已验证站点时不写入归属并直接放行，由各端点按自身协议处理。
func HostScopeMiddleware(resolver projectcontract.HostResolver) web.Middleware {
	return func(c *web.Ctx) {
		if resolver == nil {
			c.Next()
			return
		}
		b, ok := resolver.ResolveHost(c.Request().Host)
		if !ok {
			c.Next()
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
		ctx := context.WithValue(c.Request().Context(), hostBindingCtxKey{}, b)
		c.SetRequest(c.Request().WithContext(ctx))
		c.Next()
	}
}

// hostScopeMiddleware 在访客业务 API 上仅解析可信 Host 写入站点归属上下文，
// 不套用静态发布空间链（不调 publish.SpaceRoot，也不接管整页 GET 静态响应）。
func (a *assembly) hostScopeMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		if a == nil || a.hostRegistry == nil || a.hostRegistry.Generation() == 0 {
			c.Next()
			return
		}
		HostScopeMiddleware(a.hostRegistry)(c)
	}
}

// allowVisitorPaymentSDK 把托管支付组件的来源限制在发布访问面。
func allowVisitorPaymentSDK(c *web.Ctx) {
	const widget = " https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com"
	const shield = " https://js.cartadicreditopay.com"
	headers := c.Writer().Header()
	if policy := headers.Get("Content-Security-Policy"); policy != "" {
		policy = strings.Replace(policy, "script-src 'self' 'unsafe-inline';", "script-src 'self' 'unsafe-inline'"+widget+shield+";", 1)
		headers.Set("Content-Security-Policy", policy+"; frame-src 'self'"+widget+"; connect-src 'self'"+widget+shield+" https://api.cartadicreditopay.com")
	}
	c.Next()
}

func siteFileServeMiddleware(prefix string) web.Middleware {
	return func(c *web.Ctx) {
		if c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead {
			c.Next()
			return
		}
		file, index := builtin.SiteResponseFile(c, prefix)
		if file == "" {
			c.Next()
			return
		}
		// 保持 /site 下目录和显式 index.html 的规范地址行为。
		u := *c.Request().URL
		if prefix != "" && (index && !strings.HasSuffix(u.Path, "/") || strings.HasSuffix(u.Path, "/index.html")) {
			if index {
				u.Path += "/"
			} else {
				u.Path = strings.TrimSuffix(u.Path, "index.html")
			}
			c.Redirect(http.StatusMovedPermanently, u.RequestURI())
			c.Abort()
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

func notFoundHandler() web.Middleware {
	return func(c *web.Ctx) {

		if isControlPlanePath(c.Request().URL.Path) {
			view.FailStatus(c, 404, "router", facing.New(enums.ErrNotFound))
			return
		}
		if serveSiteNotFoundPage(c, siteFaceRootPath) {
			return
		}
		view.FailStatus(c, 404, "router", facing.New(enums.ErrNotFound))
	}
}

var controlPlanePrefixes = []string{
	"/api/", "/api", "/admin/", "/admin", "/workbench/", "/workbench",
	"/storage/", "/storage", "/static/", "/static",
	"/livez", "/readyz", "/analytics/", "/payment/",
}

func isControlPlanePath(p string) bool {
	for _, prefix := range controlPlanePrefixes {
		if p == prefix || strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func serveSiteNotFoundPage(c *web.Ctx, prefix string) bool {
	if _, inFace := builtin.SiteFaceRel(prefix, c.Request().URL.Path); !inFace {
		return false
	}
	root := ""
	if v, ok := c.Get(builtin.SiteSpaceRootKey); ok {
		if s, ok := v.(string); ok && s != "" {
			root = s
		}
	}
	if root == "" {
		root = publish.ActiveRoot()
	}
	body, ok := publish.ReadNotFoundPage(root)
	if !ok {
		return false
	}
	c.Bytes(http.StatusNotFound, "text/html; charset=utf-8", body)
	return true
}
