package contenthttp

import (
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	"go_wp/pkg/builder/core"
	mw "go_wp/pkg/middleware"
)

const contentSearchRateLimit = 90

// SetupContentRoutes 只建 Handle 并注册内容 API：服务与注册表都由启动层构造后传入。
//
// 构建期两份注册表（集合源 / 实体源）由 contentservice.NewCollectionRegistry /
// NewEntitySourceRegistry 构造，商品模块随后往同一份里登记；访客检索、后台页面组、
// 内容工具与发布扇出都在启动层完成（见 .superpowers/explicit-construction-domain.md）。
func SetupContentRoutes(api *mw.RouteGroup, svc contentcontract.ContentService,
	collections core.CollectionSchemaProvider) {
	if api == nil {
		return
	}
	handle := NewHandle(svc, collections)

	g := api.Group("/content")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.GET("/collections", handle.Collections)
	g.POST("/delete", handle.Delete)
}

// SetupContentPublicRoutes 挂访客检索入口：reader 由启动层合并文章 / 商品 / 已发布索引后构造。
func SetupContentPublicRoutes(engine *gin.Engine, reader contentcontract.PublicSearchReader) {
	if engine == nil || reader == nil {
		return
	}
	mw.NewRouteGroup(engine.Group("")).GET("/api/site/search",
		builtin.RequestRateLimitMiddleware(contentSearchRateLimit, time.Minute),
		NewContentPublicHandle(reader).Search)
}
