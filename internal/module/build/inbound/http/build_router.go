package buildhttp

import (
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"

	buildcontract "go_wp/internal/module/build/contract"
	buildmodel "go_wp/internal/module/build/model"
	buildservice "go_wp/internal/module/build/service"
	mw "go_wp/pkg/middleware"
)

func SetupBuildRoutes(rg *mw.RouteGroup, db *gorm.DB) buildcontract.BuildService {
	svc := buildservice.NewService(buildmodel.NewModel(db))
	handle := NewHandle(svc)

	g := rg.Group("/build", builtin.SessionAuthMiddleware())
	g.GET("/queue", handle.Queue)
	g.GET("/jobs", handle.List)
	g.POST("/retry", handle.Retry)
	return svc
}
