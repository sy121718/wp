package routers

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/config"
	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	"go_wp/internal/module/admin/outbound/aipermdirectory"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	commentcontract "go_wp/internal/module/comment/contract"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	seohttp "go_wp/internal/module/seo/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/view"
)

func SetupRoutes(router *gin.Engine, ready func() error) {
	SetupRoutesWithContext(context.Background(), router, ready)
}

// SetupRoutesWithContext 装配路由，并让后台循环挂在这个 ctx 上。
//
// 进程收尾时调用方先 cancel 再 Shutdown：循环在取消后立刻停止领取新任务，
// 不会出现「库已经关了，worker 还在领任务」。
// 不传 ctx 的 SetupRoutes 保留给测试与历史调用点，它等价于一个永不过期的 ctx。
func SetupRoutesWithContext(ctx context.Context, router *gin.Engine, ready func() error) {
	SetupRoutesWithRegistry(ctx, router, ready)
}

// SetupRoutesWithRegistry 与 SetupRoutesWithContext 相同，但把本次装配的登记索引交回调用方。
//
// 审计/契约工具要读「这一实例真正登记的绑定」，不能读包级默认实例：
// 默认实例只服务于没有装配索引的模块单测。
func SetupRoutesWithRegistry(ctx context.Context, router *gin.Engine, ready func() error) *mw.Registry {
	a := newAssembly(ctx, router)
	runAssembly(a, ready)
	if a == nil {
		return nil
	}
	return a.registry
}

// installModules 是应用装配里唯一的业务模块清单。
//
// 构造顺序只由依赖决定；按域拆分在 install_*.go，模块自己的路由、页面、任务仍归模块入口。
func (a *assembly) installModules() {
	cfg, err := config.GetViper()
	if err != nil {
		panic(err)
	}
	w := &moduleWiring{
		core:    &appcore.Core{Platform: a.newBasePlatform()},
		debug:   strings.EqualFold(cfg.GetString("server.mode"), "debug"),
		secret:  cfg.GetString("app.secret"),
		appName: cfg.GetString("app.name"),
	}

	a.installFoundation(w)
	a.installContentCore(w)
	a.installCommerce(w)
	a.installPublishing(w)

	products := w.products.Service
	settings := w.sysconfig.Service

	w.comments = commenthttp.NewCommentModule(commenthttp.CommentDeps{
		Core: w.core,
		EntityTypes: []commentcontract.EntityType{
			contenthttp.CommentEntityType(),
			producthttp.CommentEntityType(),
		},
		Policy: products,
		PublicMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(w.users.Service),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
	analyticsMod := analyticshttp.NewAnalyticsModule(analyticshttp.AnalyticsDeps{
		Core: w.core, Pepper: w.secret,
	})
	w.analytics = analyticsMod
	seoMod := seohttp.NewSeoModule(seohttp.SeoDeps{
		Core: w.core, CipherSecret: w.secret, Analytics: analyticsMod.Service,
	})
	w.seo = seoMod
	w.ai = aihttp.NewAIModule(aihttp.AIDeps{
		Core: w.core, Secret: w.secret, Tools: a.toolReg, Settings: settings,
		PermDirectory: aipermdirectory.New(w.admin.Service),
	})
	w.workbench = workbenchhttp.NewWorkbenchModule(workbenchhttp.WorkbenchDeps{
		Core:  w.core,
		Pages: w.pageSvc, Blocks: w.blocks.Service, Templates: w.templates.Service,
		Products: products, ProductSearch: products, Collections: w.content.Collections, Instances: w.presentations.Service,
		Blueprints: w.blueprints.Service, Articles: w.content.Service,
		Orders: w.orders.Service, Analytics: analyticsMod.Service,
		PageKinds: w.pageSvc, Currencies: settings,
	})

	w.core.Platform.Idem = w.ai.Idem
	a.linkModules(w)
	a.setupModules(w)
	a.registerTasks(w)
}

func setupStaticFace(router *gin.Engine) {
	root := publish.ActiveRoot()

	router.POST(accessUnlockPath, builtin.RequestRateLimitMiddleware(10, time.Minute),
		builtin.AccessUnlockHandler())

	router.Group(siteFacePath, siteFaceChain(siteFacePath)...).StaticFS("/", builtin.NoDirListFS(root))

	chain := append(siteFaceChain(siteFaceRootPath), siteFileServeMiddleware(root), notFoundHandler())
	router.NoRoute(chain...)
}

const accessUnlockPath = builtin.AccessUnlockPath

func siteFaceChain(prefix string) []gin.HandlerFunc {
	return []gin.HandlerFunc{
		allowVisitorPaymentSDK,
		builtin.SiteRedirectMiddleware(prefix),
		builtin.AccessGuardMiddleware(prefix),
		builtin.SiteCacheMiddleware(),
		builtin.PrecompressedAssetMiddleware(prefix),
		builtin.StaticGzipMiddleware(),
		siteDirIndexServeMiddleware(prefix),
	}
}

// allowVisitorPaymentSDK 把托管支付组件的来源限制在发布访问面。
func allowVisitorPaymentSDK(c *gin.Context) {
	const widget = " https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com"
	const shield = " https://js.cartadicreditopay.com"
	headers := c.Writer.Header()
	if policy := headers.Get("Content-Security-Policy"); policy != "" {
		policy = strings.Replace(policy, "https://cdn.jsdelivr.net;", "https://cdn.jsdelivr.net"+widget+shield+";", 1)
		headers.Set("Content-Security-Policy", policy+"; frame-src 'self'"+widget+"; connect-src 'self'"+widget+shield+" https://api.cartadicreditopay.com")
	}
	c.Next()
}

func activeEntryFile(root, rel string) (string, bool) {
	entry, ok := publish.ResolveActiveEntry(root, rel)
	if !ok {
		return "", false
	}
	file := filepath.ToSlash(filepath.Join(filepath.FromSlash(entry), "index.html"))
	return file, true
}

func siteFileServeMiddleware(root string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Next()
			return
		}
		rel, ok := cleanSiteRel(c.Request.URL.Path)
		if !ok {
			c.Next()
			return
		}

		if file, hit := activeEntryFile(root, rel); hit {
			serveArtifactFile(c, filepath.Join(root, filepath.FromSlash(file)))
			return
		}

		target := filepath.Join(root, filepath.FromSlash(rel))
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			serveArtifactFile(c, target)
			return
		}
		c.Next()
	}
}

func cleanSiteRel(reqPath string) (string, bool) {
	return publish.CleanSiteRel(reqPath)
}

func serveArtifactFile(c *gin.Context, path string) {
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

	c.Header("Content-Type", publish.AssetContentType(path))
	http.ServeContent(c.Writer, c.Request, filepath.Base(path), st.ModTime(), f)
	c.Abort()
}

func siteDirIndexServeMiddleware(prefix string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Next()
			return
		}
		reqPath := c.Request.URL.Path
		if !strings.HasSuffix(reqPath, "/") {
			c.Next()
			return
		}
		rel, inFace := builtin.SiteFaceRel(prefix, reqPath)
		if !inFace {
			c.Next()
			return
		}
		rel = strings.Trim(rel, "/")
		if rel != "" {

			clean, ok := publish.CleanSiteRel(rel)
			if !ok {
				c.Next()
				return
			}
			rel = clean
		}
		file, ok := activeEntryFile(publish.ActiveRoot(), rel)
		if !ok {
			c.Next()
			return
		}
		body, err := os.ReadFile(filepath.Join(publish.ActiveRoot(), filepath.FromSlash(file)))
		if err != nil {
			c.Next()
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", body)
		c.Abort()
	}
}

const siteFacePath = "/site"

const siteFaceRootPath = ""

func notFoundHandler() gin.HandlerFunc {
	return func(c *gin.Context) {

		if isControlPlanePath(c.Request.URL.Path) {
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

func serveSiteNotFoundPage(c *gin.Context, prefix string) bool {
	if _, inFace := builtin.SiteFaceRel(prefix, c.Request.URL.Path); !inFace {
		return false
	}
	body, ok := publish.ReadNotFoundPage(publish.ActiveRoot())
	if !ok {
		return false
	}
	c.Data(http.StatusNotFound, "text/html; charset=utf-8", body)
	return true
}
