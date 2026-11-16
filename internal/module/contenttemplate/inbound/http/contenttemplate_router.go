package contenttemplatehttp

import (
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"

	"gorm.io/gorm"
)

func SetupContentTemplateRoutes(rg *mw.RouteGroup, db *gorm.DB, project projectcontract.ProjectService,
	registry core.EntitySourceRegistry) contenttemplatecontract.ContentTemplateService {
	svc := contenttemplateservice.NewService(contenttemplatemodel.NewModel(db), project, registry)
	handle := NewHandle(svc)

	g := rg.Group("/contenttemplate")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)

	g.POST("/activate", pageview.HTMLFragment, handle.Activate)
	g.POST("/delete", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.Delete)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	return svc
}
