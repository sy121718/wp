package mediahttp

import (
	mediaenums "go_wp/internal/module/media/enums"
	"net/http"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	mediatasks "go_wp/internal/module/media/inbound/tasks"
	mediarender "go_wp/internal/module/media/render"
	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// UploadPath 是媒体上传的授权路径，供页面守卫与浏览器契约共用。
const UploadPath = "/api/media/upload"

// MediaDeps 是 media 模块构造自身所需的依赖。
type MediaDeps struct {
	Platform *platform.Platform
}

// MediaModule 是 media 模块的装配结果。
type MediaModule struct {
	Service *mediaservice.Service

	platform *platform.Platform
	tasks    []lifecycle.BackgroundTask
}

// NewMediaModule 构造 media 服务。
func NewMediaModule(d MediaDeps) *MediaModule {
	svc := mediaservice.NewService(d.Platform.DB, mediarender.Renderer{})
	return &MediaModule{
		Service:  svc,
		platform: d.Platform,
		tasks:    mediatasks.Tasks(svc),
	}
}

// Link 接齐媒体失效标记的消费方；由组合根在 page/presentation 就位后调用。
func (m *MediaModule) Link(d mediaservice.MediaLinkDeps) {
	m.Service.Link(d)
}

// Setup 是 media 模块唯一入口：API 与后台页面都在这里一次挂完。
func (m *MediaModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupMediaRoutes(p.API, m.Service)
	setupMediaOpenAPI(p.OpenAPI, m.Service)
	setupMediaPages(p.AdminPages, m.Service)
}

func setupMediaOpenAPI(api *web.Router, svc mediacontract.MediaService) {
	if api == nil || svc == nil {
		return
	}
	h := &mediaOpenAPIHandle{svc: svc}
	g := api.Group("/media", mw.RequireGlobalToken)
	g.GET("", h.ListMedia).OpenAPI(web.APIMeta{Domain: "media", ActingAs: []web.APITarget{{Path: "/api/media/list", Method: "GET"}}, Summary: "分页检索媒体库附件", Query: mediadto.ListReq{}})
	g.GET("/{id}", h.GetMedia).OpenAPI(web.APIMeta{Domain: "media", ActingAs: []web.APITarget{{Path: "/api/media/detail", Method: "GET"}}, Summary: "读取单个媒体附件详情"})
	g.POST("/upload", mw.AllowUploadBody, h.UploadMedia).OpenAPI(web.APIMeta{Domain: "media", ActingAs: []web.APITarget{{Path: "/api/media/upload", Method: "POST"}}, Summary: "上传媒体文件（multipart form，支持 ?dryRun=true 校验不落盘）", SupportsDryRun: true, RequiresIdem: true})
	g.PATCH("/{id}", h.UpdateMedia).OpenAPI(web.APIMeta{Domain: "media", ActingAs: []web.APITarget{{Path: "/api/media/update", Method: "POST"}}, Summary: "更新媒体文件名或 alt/title 元数据（支持 ?dryRun=true）", Req: mediadto.OpenAPIMediaUpdateReq{}, SupportsDryRun: true, RequiresIdem: true})
	g.DELETE("/{id}", h.DeleteMedia).OpenAPI(web.APIMeta{Domain: "media", ActingAs: []web.APITarget{{Path: "/api/media/delete", Method: "POST"}}, Summary: "删除媒体附件（支持 ?dryRun=true 返回引用数与告警）", SupportsDryRun: true, RequiresIdem: true})
	g.GET("/{id}/references", h.MediaReferences).OpenAPI(web.APIMeta{Domain: "media", ActingAs: []web.APITarget{{Path: "/api/media/references", Method: "GET"}}, Summary: "查询媒体附件被页面/区块/商品/文章引用情况"})
}

// setupMediaRoutes 只挂数据端点：媒体服务由模块入口构造后传入。
func setupMediaRoutes(g *web.Router, svc *mediaservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)
	group := g.Group("/media", mw.SessionAuthMiddleware()).Scene("media").JSON()
	group.POST("/upload", mw.AllowUploadBody, handle.Upload).OnSuccess(mediaenums.MsgSuccess)
	group.GET("/list", handle.List)
	group.GET("/detail", handle.Detail)
	group.POST("/delete", handle.Delete).OnSuccess(mediaenums.MsgSuccess)
	group.POST("/update", handle.UpdateAttachment)

	group.POST("/replace", mw.AllowUploadBody, handle.Replace).OnSuccess(mediaenums.MsgSuccess)
	group.GET("/references", handle.References)
	group.GET("/category/tree", handle.CategoryTree)
	group.POST("/category/create", handle.CategoryCreate)
	group.POST("/category/update", handle.CategoryUpdate)
	group.POST("/category/delete", handle.CategoryDelete)

	group.GET("/download", web.NoStore, mw.NoWriteTimeout, handle.Download)
	group.GET("/download/batch", web.NoStore, mw.NoWriteTimeout, handle.DownloadBatch)
	group.POST("/variants/generate", handle.GenerateVariants).OnSuccess(mediaenums.MsgSuccess)
}

// setupMediaPages 把媒体页挂到后台页面组上；它只由 Setup 调用。
func setupMediaPages(adminPages *web.Router, svc mediacontract.MediaService) {
	if adminPages == nil {
		return
	}
	adminPages = adminPages.Scene("media")
	handle := NewHandle(svc)
	adminPages.GET("/media",
		mw.PageAuthz("/api/media/list"),
		handle.MediaPage).Name("admin.media.media")

	adminPages.GET("/media/upload",
		mw.CasbinMiddlewareForPathAs(UploadPath, http.MethodPost),
		MediaUploadPage).Name("admin.media.mediaUpload")

	adminPages.GET("/media/optimization", mw.PageAuthz("/api/media/list"), handle.OptimizationBoard).Page("admin/media/optimization.html").Name("admin.media.optimization")
	adminPages.GET("/media/optimization/status", mw.CasbinMiddlewareForPathAs("/api/media/list", http.MethodGet), handle.OptimizationStatus).Fragment("admin/media/components/optimization_status.html")
	adminPages.POST("/media/optimization/start", mw.CasbinMiddlewareForPath("/admin/media/optimization/start"), mw.CasbinMiddlewareForPathAs("/api/media/list", http.MethodGet), handle.OptimizationStart)
	adminPages.POST("/media/optimization/pause", mw.CasbinMiddlewareForPath("/admin/media/optimization/pause"), mw.CasbinMiddlewareForPathAs("/api/media/list", http.MethodGet), handle.OptimizationPause)
	adminPages.POST("/media/optimization/resume", mw.CasbinMiddlewareForPath("/admin/media/optimization/resume"), mw.CasbinMiddlewareForPathAs("/api/media/list", http.MethodGet), handle.OptimizationResume)
	adminPages.POST("/media/optimization/cancel", mw.CasbinMiddlewareForPath("/admin/media/optimization/cancel"), mw.CasbinMiddlewareForPathAs("/api/media/list", http.MethodGet), handle.OptimizationCancel)
	adminPages.GET("/media/edit",
		mw.PageAuthz("/api/media/list"),
		handle.MediaEditPage).Name("admin.media.mediaEdit")

	adminPages.POST("/media/edit",
		mw.CasbinMiddlewareForPath("/api/media/update"),
		handle.MediaEditSave).Name("admin.media.mediaEditSave")

	adminPages.POST("/media/delete",
		mw.CasbinMiddlewareForPath("/api/media/delete"),
		handle.MediaEditDelete).Name("admin.media.mediaDelete")
}

// RegisterTaskHandlers 登记媒体变体队列处理器。
func (m *MediaModule) RegisterTaskHandlers() {
	m.Service.RegisterTaskHandler()
}

// Tasks 交出 media 的后台循环。
func (m *MediaModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
