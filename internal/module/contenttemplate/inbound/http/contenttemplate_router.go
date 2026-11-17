package contenttemplatehttp

import (
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupContentTemplateRoutes 挂内容模板 API：服务由应用启动层构造后传入。
// 失效注入、主题设置候选与影响面注入也在启动层显式完成，模块内不再取容器。
func SetupContentTemplateRoutes(api *mw.RouteGroup, svc contenttemplatecontract.ContentTemplateService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/contenttemplate")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)

	g.POST("/activate", pageview.HTMLFragment, handle.Activate)
	g.POST("/delete", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.Delete)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
}
