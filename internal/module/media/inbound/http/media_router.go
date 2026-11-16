package mediahttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	mediacontract "go_wp/internal/module/media/contract"
	mediamodel "go_wp/internal/module/media/model"
	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[mediacontract.MediaService](mediacontract.CapMediaService, SetupMediaRoutes)
}

// SetupMediaRoutes 是媒体模块唯一入口：取依赖、构造服务、挂路由、登记巡检任务，
// 交出媒体能力。
func SetupMediaRoutes(caps *wiring.Caps) mediacontract.MediaService {
	db := wiring.DB(caps)

	am := mediamodel.NewAttachmentModel(db)
	cm := mediamodel.NewFileCategoryModel(db)
	vm := mediamodel.NewMediaVariantModel(db)
	svc := mediaservice.NewService(am, cm, vm)
	handle := NewHandle(svc)

	mediaservice.RegisterVariantTaskHandler(db)

	g := wiring.AuthorizedAPI(caps).Group("/media", builtin.SessionAuthMiddleware())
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

	caps.AddTasks(lifecycle.BackgroundTask{Name: "media.reconcile", Start: func(ctx context.Context) func() {
		return mediaservice.StartMediaReconcileScheduler(ctx, svc)
	}})

	caps.Provide(mediacontract.CapMediaService, svc)
	return svc
}
