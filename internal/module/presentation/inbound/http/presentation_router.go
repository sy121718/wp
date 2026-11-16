package presentationhttp

import (
	"context"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"

	"gorm.io/gorm"
)

func SetupPresentationRoutes(rg *mw.RouteGroup, db *gorm.DB,
	templates contenttemplatecontract.ContentTemplateService,
	registry core.EntitySourceRegistry,
	project projectcontract.ProjectService,
	blocks blockcontract.BlockService,
	collections core.CollectionResolver,
	publication pubcontract.PublicationService) (presentationcontract.PresentationService, []lifecycle.BackgroundTask) {
	svc := presentationservice.NewService(presentationmodel.NewModel(db), templates, registry, project, blocks, publication)
	svc.SetCollectionResolver(collections)
	handle := NewHandle(svc)

	g := rg.Group("/presentation")
	g.POST("/create", handle.CreateInstance)
	g.POST("/rebuild", handle.Rebuild)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", handle.Delete)

	g.GET("/get-by-entity", handle.GetByEntity)

	g.POST("/preview", handle.Preview)

	g.POST("/update-url", handle.UpdateURL)

	return svc, []lifecycle.BackgroundTask{
		{Name: "presentation.receipt_convergence", Start: func(ctx context.Context) func() {
			return presentationservice.StartPendingReceiptConvergenceScheduler(ctx, svc)
		}},
	}
}
