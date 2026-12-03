package routers

// platform 是应用装配的平台基础：渲染器、静态面、存活/就绪探针、鉴权链与
// 路由组。业务模块的显式构造与跨模块接线集中在 installModules。

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/database"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/reqscope"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
)

// buildPlatform 装配与业务无关的平台面：/static、/storage、站点静态面、
// /livez、/readyz、/api 组与其上的鉴权链。
//
// 返回 false 表示数据库未就绪，业务模块不装配。
func (a *assembly) buildPlatform(ready func() error) bool {
	router := a.router

	// 请求事实由应用装配提供：框架的错误日志只问「这次请求的主体是谁」。
	text.SetRequestUserID(func(c *gin.Context) int64 {
		return int64(builtin.CurrentUserID(c))
	})

	router.HTMLRender = templates.NewJetHTMLRender("internal/templates", gin.Mode() != gin.ReleaseMode)

	// 每个请求注入独立的记忆化工作单元，供 reqscope.Once / OnceFor 消除同请求重复查库。
	router.Use(reqscope.Middleware())
	// 直接 c.HTML 与共享视图出口使用同一套请求取词与缓冲失败接线。
	router.Use(templates.FailedRenderMiddleware(func(c *gin.Context, err error) {
		view.FailScene(c, "template", err)
	}))
	router.Use(func(c *gin.Context) {
		text.AttachScope(c)
		c.Next()
	})
	// 统一成功出口：默认“操作成功”，自定义消息只消费明确消息事实。
	router.Use(view.UseSuccess(view.NewSuccessWriter()))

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
	router.Group("/static",
		builtin.PrecompressedStaticMiddleware(staticAssets),
		builtin.StaticGzipMiddleware(),
		builtin.StaticCacheMiddleware(),
	).StaticFS("/", staticFS)

	storage := router.Group("/storage",
		func(c *gin.Context) {
			c.Header("X-Content-Type-Options", "nosniff")
			c.Next()
		},
		builtin.StorageCacheMiddleware(),
	)
	storage.StaticFS("/", builtin.NoDirListFS("public/storage"))

	setupStaticFace(router)

	router.GET("/livez", func(c *gin.Context) {
		c.JSON(http.StatusOK, response.Response{
			Code:    http.StatusOK,
			Message: "ok",
			Data:    gin.H{"status": "alive"},
		})
	})

	router.GET("/readyz", func(c *gin.Context) {
		data := gin.H{
			"status":          "ready",
			"pendingReceipts": a.backlog.Snapshot(c.Request.Context()),
		}
		if !a.dbReady {
			data["status"] = "not_ready"
			c.JSON(http.StatusServiceUnavailable, response.Response{
				Code:    http.StatusServiceUnavailable,
				Message: "数据库未就绪",
				Data:    data,
			})
			return
		}
		if ready != nil {
			if err := ready(); err != nil {
				data["status"] = "not_ready"
				c.JSON(http.StatusServiceUnavailable, response.Response{
					Code:    http.StatusServiceUnavailable,
					Message: err.Error(),
					Data:    data,
				})
				return
			}
		}
		c.JSON(http.StatusOK, response.Response{
			Code:    http.StatusOK,
			Message: "ok",
			Data:    data,
		})
	})

	db, err := database.GetDB()
	if err != nil {
		logger.Scene("init").Error(err, "数据库未就绪，业务路由未装配")
		return false
	}
	a.db = db
	a.dbReady = true

	api := router.Group("/api")
	a.api = api
	a.authorizedAPI = mw.NewRouteGroupIn(a.registry,
		api.Group("", builtin.SessionAuthMiddleware(), builtin.ActorContextMiddleware(),
			builtin.CSRFMiddleware(), builtin.CasbinMiddleware()))

	// 业务权限策略从数据库装载到内存；执行期只读这份内存策略。
	if err := casbin.ReloadPolicy(); err != nil {
		logger.Scene("init").With("err", err).Warn("业务权限策略重载失败（Casbin 未初始化时忽略）")
	}

	return true
}
