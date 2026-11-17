package navigationhttp

import (
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationmcp "go_wp/internal/module/navigation/inbound/mcp"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupNavigationRoutes 挂导航端点：服务由应用启动层构造（库表与工程都在构造函数
// 里给齐），失效派发、来源解析、写端口与译文写服务同样在启动层显式注入。
func SetupNavigationRoutes(api *mw.RouteGroup, svc navigationcontract.NavigationService,
	writerSvc navigationcontract.TranslationWriteService) {
	if api == nil || svc == nil {
		return
	}
	RegisterNavigationRoutes(api.Group("/navigation"), NewHandle(svc, writerSvc))
}

// RegisterNavigationTools 注册导航工具（读 + 写）。
func RegisterNavigationTools(tools *mcp.Registry, svc navigationcontract.NavigationService) {
	if tools == nil || svc == nil {
		return
	}
	navTools, err := navigationmcp.Tools(svc, svc)
	if err != nil {
		panic("导航工具装配失败：" + err.Error())
	}
	if err := tools.RegisterAll(navTools...); err != nil {
		panic("导航工具注册失败：" + err.Error())
	}
}

// RegisterNavigationRoutes 把导航端点挂到给定的路由组上：一个端点一种确定协议，
// 普通界面是标准表单，译文行是明确的 JSON 对象。装配入口与集成测试共用这一段。
func RegisterNavigationRoutes(g *mw.RouteGroup, handle *Handle) {
	if g == nil || handle == nil {
		panic("导航路由注册缺少路由组或入口句柄（装配缺陷）")
	}
	g.POST("/create", pageview.HTMLFragment, handle.Create)
	g.POST("/update", pageview.HTMLFragment, handle.Update)
	g.POST("/move", pageview.HTMLFragment, handle.Move)
	g.POST("/sources", pageview.HTMLFragment, handle.CreateFromSource)
	g.POST("/translations", pageview.HTMLFragment, handle.UpdateTranslations)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", pageview.HTMLFragment, handle.Delete)
	g.POST("/delete-bulk", pageview.HTMLFragment, handle.DeleteBulk)
}
