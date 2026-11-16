package mediahttp

import (
	"context"
	"go_wp/internal/middleware/builtin"
	mediacontract "go_wp/internal/module/media/contract"
	mediamodel "go_wp/internal/module/media/model"
	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"

	"gorm.io/gorm"
)

// SetupMediaRoutes 装配媒体路由；返回的巡检任务由装配层统一启动与停止。
func SetupMediaRoutes(rg *mw.RouteGroup, db *gorm.DB) (mediacontract.MediaService, []lifecycle.BackgroundTask) {
	am := mediamodel.NewAttachmentModel(db)
	cm := mediamodel.NewFileCategoryModel(db)
	vm := mediamodel.NewMediaVariantModel(db)
	svc := mediaservice.NewService(am, cm, vm)
	handle := NewHandle(svc)

	mediaservice.RegisterVariantTaskHandler(db)

	g := rg.Group("/media", builtin.SessionAuthMiddleware())
	{
		g.POST("/upload", handle.Upload)
		g.GET("/list", handle.List)
		g.GET("/detail", handle.Detail)
		g.POST("/delete", handle.Delete)
		g.POST("/update", handle.UpdateAttachment)

		g.POST("/replace", handle.Replace)
		g.GET("/references", handle.References)
		g.GET("/category/tree", handle.CategoryTree)
		g.POST("/category/create", handle.CategoryCreate)
		g.POST("/category/update", handle.CategoryUpdate)
		g.POST("/category/delete", handle.CategoryDelete)

		g.GET("/download", handle.Download)
		g.GET("/download/batch", handle.DownloadBatch)
		g.POST("/variants/generate", handle.GenerateVariants)
	}
	return svc, []lifecycle.BackgroundTask{
		{Name: "media.reconcile", Start: func(ctx context.Context) func() {
			return mediaservice.StartMediaReconcileScheduler(ctx, svc)
		}},
	}
}
