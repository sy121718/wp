package mediahttp

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	mediacontract "go_wp/internal/module/media/contract"
	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
)

// SetupMediaRoutes 只挂端点：媒体服务由应用启动层构造后传入。
func SetupMediaRoutes(g *mw.RouteGroup, svc *mediaservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)
	group := g.Group("/media", builtin.SessionAuthMiddleware())
	group.POST("/upload", handle.Upload)
	group.GET("/list", handle.List)
	group.GET("/detail", handle.Detail)
	group.POST("/delete", handle.Delete)
	group.POST("/update", handle.UpdateAttachment)

	group.POST("/replace", handle.Replace)
	group.GET("/references", handle.References)
	group.GET("/category/tree", handle.CategoryTree)
	group.POST("/category/create", handle.CategoryCreate)
	group.POST("/category/update", handle.CategoryUpdate)
	group.POST("/category/delete", handle.CategoryDelete)

	group.GET("/download", handle.Download)
	group.GET("/download/batch", handle.DownloadBatch)
	group.POST("/variants/generate", handle.GenerateVariants)
}

// BackgroundTasks 交出媒体巡检循环；启动与停止由应用启动层统一负责。
func BackgroundTasks(svc *mediaservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "media.reconcile", Start: func(ctx context.Context) func() {
			return mediaservice.StartMediaReconcileScheduler(ctx, svc)
		}},
	}
}

// MediaConfig 是 media 模块构造自身所需的依赖。
type MediaConfig struct {
	DB *gorm.DB
}

// MediaModule 是 media 模块的装配结果。
type MediaModule struct {
	Service *mediaservice.Service

	tasks []lifecycle.BackgroundTask
}

// NewMediaModule 构造 media 服务。
func NewMediaModule(c MediaConfig) *MediaModule {
	svc := mediaservice.NewService(c.DB)
	return &MediaModule{
		Service: svc,
		tasks:   BackgroundTasks(svc),
	}
}

// Link 接齐媒体失效标记的消费方；由组合根在 page/presentation 就位后调用。
func (m *MediaModule) Link(page, instances mediacontract.StaleMarker) {
	m.Service.SetStaleMarkers(page, instances)
}

// Setup 挂载 media 的 API 与后台页面。
func (m *MediaModule) Setup(api *mw.RouteGroup, adminPages *gin.RouterGroup) {
	SetupMediaRoutes(api, m.Service)
	SetupMediaPages(adminPages)
}

// RegisterTaskHandlers 登记媒体变体队列处理器。
func (m *MediaModule) RegisterTaskHandlers(db *gorm.DB) {
	mediaservice.RegisterVariantTaskHandler(db)
}

// Tasks 交出 media 的后台循环。
func (m *MediaModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
