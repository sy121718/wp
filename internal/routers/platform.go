package routers

// platform 是应用装配的平台基础：渲染器、静态面、存活/就绪探针、鉴权链与
// 路由组。业务模块的显式构造与跨模块接线集中在 installModules。

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"strings"

	"go_wp/config"
	"go_wp/internal/middleware/builtin"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/database"
	"go_wp/pkg/feature"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/pkg/web/readyz"
	"go_wp/pkg/web/reqscope"
)

// buildPlatform 装配与业务无关的平台面：/static、/storage、站点静态面、
// /livez、/readyz、/api 组与其上的鉴权链。
//
// 返回 false 表示数据库未就绪，业务模块不装配。
func (a *assembly) buildPlatform(ready func() error) bool {
	router := a.router

	// 请求期角色码读口：控制器与视图不直连 casbin。
	actor.SetRoleCodesProvider(func(_ context.Context, userID string) ([]string, error) {
		return casbin.GetRoleCodesByUserID(userID)
	})

	// 请求事实由应用装配提供：框架的错误日志只问「这次请求的主体是谁」。
	text.SetRequestUserID(func(c *web.Ctx) int64 {
		return int64(builtin.CurrentUserID(c))
	})

	router.SetRenderer(templates.NewJetHTMLRender("internal/templates", mw.DevMode()))
	// 一次性接入 ResultHandler 的共享错误出口、成功提示组件、视图上下文与 JSON 信封。
	view.InstallOnRouter(router)

	// 每个请求注入独立的记忆化工作单元，供 reqscope.Once / OnceFor 消除同请求重复查库。
	router.Use(reqscope.Middleware())
	// 直接 c.HTML 与共享视图出口使用同一套请求取词与缓冲失败接线。
	router.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) {
		view.FailScene(c, "template", err)
	}))
	router.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	// Fetch Metadata 无状态跨站防线（Go 1.25+ 原生 net/http.CrossOriginProtection），
	// 挂载在路由协议绑定之后、Token CSRF 之前，对外部机器回调端点明确豁免。
	router.Use(buildCrossOriginProtectionMiddleware())

	// 唯一公共 UI 资产源：pkg 公共资产 + 应用专用资产，两层按逻辑键合成。
	staticFS, err := templates.EmbeddedStaticFS()
	if err != nil {
		panic("静态资源装配失败: " + err.Error())
	}
	// 构建期已生成 .gz：预压缩优先响应，未命中（小文件 / 非压缩类型 / Range）再走运行时 gzip。
	staticAssets, err := templates.StaticAssets()
	if err != nil {
		panic("静态资产源装配失败: " + err.Error())
	}
	// 版本哈希会读遍内嵌资产。在启动页回收前完成扫描，避免首个页面请求再次载入这些文件页。
	if templates.StaticJSVersion() == "0" {
		logger.Scene("init").Warn("静态资产版本计算失败，继续使用回退版本 0")
	}
	router.Group("/static",
		fontCORSHeadersMiddleware(),
		// 缓存与条件请求必须先于预压缩：预压缩命中会直接写出并 Abort，放在后面永远执行不到。
		mw.StaticCacheMiddleware(staticAssets),
		mw.PrecompressedStaticMiddleware(staticAssets),
		mw.StaticGzipMiddleware(),
	).StaticFS("/", staticFS)

	storage := router.Group("/storage",
		storageSecurityHeadersMiddleware(),
		fontCORSHeadersMiddleware(),
		builtin.StorageCacheMiddleware(),
	)
	storage.StaticFS("/", builtin.NoDirListFS(upload.LocalDir()))

	a.setupStaticFace(router)

	router.GET("/livez", func(c *web.Ctx) {
		c.JSON(http.StatusOK, response.Response{
			Code:    http.StatusOK,
			Message: "ok",
			Data:    map[string]any{"status": "alive"},
		})
	})

	router.GET("/readyz", readyz.Handler(func() bool { return a.dbReady }, ready, a.backlog))

	db, err := database.GetDB()
	if err != nil {
		logger.Scene("init").Error(err, "数据库未就绪，业务路由未装配")
		return false
	}
	a.db = db
	a.dbReady = true
	a.features = feature.New(feature.Config{DB: db})

	api := router.Group("/api")
	a.api = api
	a.authorizedAPI = authorizedAPIGroup(api)

	// 业务权限策略从数据库装载到内存；执行期只读这份内存策略。
	if err := casbin.ReloadPolicy(); err != nil {
		logger.Scene("init").With("err", err).Warn("业务权限策略重载失败（Casbin 未初始化时忽略）")
	}

	return true
}

// safeInlineStorageExts 仅放行静态图像、音视频与字体以 inline 方式预览；
// 其余文档/表格/未知文件（含 .pdf/.csv/.xlsx/.txt）一律强制 attachment，降低主动内容同源风险。
var safeInlineStorageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".avif": true, ".ico": true,
	".mp4": true, ".webm": true, ".ogg": true, ".mp3": true, ".wav": true, ".vtt": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true,
}

func storageSecurityHeadersMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		c.SetHeader("X-Content-Type-Options", "nosniff")
		ext := strings.ToLower(path.Ext(c.Request().URL.Path))
		if safeInlineStorageExts[ext] {
			c.SetHeader("Content-Disposition", "inline")
		} else {
			c.SetHeader("Content-Disposition", "attachment")
		}
		c.Next()
	}
}

// fontAssetExts 是字体资产扩展名。编辑器预览 iframe 是 sandbox 不透明源：
// 浏览器对 @font-face 的字体请求按 CORS 模式处理（opaque origin 下同源 URL 也是跨源），
// 没有 Access-Control-Allow-Origin 就会回退字体。只对字体响应加该头，不扩散到其他媒体。
var fontAssetExts = map[string]bool{".woff": true, ".woff2": true, ".ttf": true, ".otf": true}

func fontCORSHeadersMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		if fontAssetExts[strings.ToLower(path.Ext(c.Request().URL.Path))] {
			c.Header().Del("Access-Control-Allow-Credentials")
			c.SetHeader("Access-Control-Allow-Origin", "*")
		}
		c.Next()
	}
}

var crossOriginBypassPatterns = []string{
	// Open API v1 纯走 Bearer 令牌，不依赖 Cookie，不受跨站 Fetch Metadata 限制。
	"/api/v1/",
	"/api/site/payments/webhook/",
	"/api/site/payments/external/report",
	"/webhooks/mail/",
	"/_t/u/",
	"/analytics/collect",
}

func buildCrossOriginProtectionMiddleware() web.Middleware {
	mid, err := mw.CrossOriginProtectionMiddleware(mw.CrossOriginConfig{
		TrustedOrigins: trustedCrossOrigins(),
		BypassPatterns: crossOriginBypassPatterns,
	})
	if err != nil {
		logger.Scene("init").With("err", err).Warn("CrossOriginProtection 装载可信源失败，已回退默认严格模式")
		var fallbackErr error
		mid, fallbackErr = mw.CrossOriginProtectionMiddleware(mw.CrossOriginConfig{
			BypassPatterns: crossOriginBypassPatterns,
		})
		if fallbackErr != nil {
			logger.Scene("init").Error(fallbackErr, "CrossOriginProtection 回退默认严格模式失败")
			panic(fallbackErr)
		}
	}
	return mid
}

func trustedCrossOrigins() []string {
	snap, err := config.Current()
	if err != nil || snap == nil || len(snap.Server.CORSAllowedOrigins) == 0 {
		return nil
	}
	var out []string
	for _, raw := range snap.Server.CORSAllowedOrigins {
		origin := strings.TrimRight(strings.TrimSpace(raw), "/")
		if origin == "" || origin == "*" {
			continue
		}
		u, uerr := url.Parse(origin)
		if uerr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			continue
		}
		out = append(out, u.Scheme+"://"+u.Host)
	}
	return out
}

func authorizedAPIGroup(api *web.Router) *web.Router {
	return api.Group("", mw.SessionAuthMiddleware(), builtin.ActorContextMiddleware(),
		builtin.CSRFMiddleware(), mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
}
