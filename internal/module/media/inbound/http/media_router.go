package mediahttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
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
