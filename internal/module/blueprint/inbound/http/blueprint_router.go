package blueprinthttp

import (
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintmodel "go_wp/internal/module/blueprint/model"
	blueprintservice "go_wp/internal/module/blueprint/service"
	mw "go_wp/pkg/middleware"

	"gorm.io/gorm"
)

func SetupBlueprintRoutes(rg *mw.RouteGroup, db *gorm.DB) blueprintcontract.BlueprintService {
	svc := blueprintservice.NewService(blueprintmodel.NewModel(db))
	handle := NewHandle(svc)

	g := rg.Group("/blueprint")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)
	g.POST("/publish", handle.Publish)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", handle.Delete)
	g.GET("/init", handle.Init)
	return svc
}
