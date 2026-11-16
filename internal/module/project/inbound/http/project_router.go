package projecthttp

import (
	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	projectmodel "go_wp/internal/module/project/model"
	projectservice "go_wp/internal/module/project/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	mw "go_wp/pkg/middleware"

	"gorm.io/gorm"
)

func SetupProjectRoutes(rg *mw.RouteGroup, db *gorm.DB, dict sysconfigcontract.DictReader) projectcontract.ProjectService {
	model := projectmodel.NewProjectModel(db)
	svc := projectservice.NewService(model)
	handle := NewHandle(svc)

	SetupThemeRoutes(rg, db)
	g := rg.Group("/project", builtin.SessionAuthMiddleware())
	g.POST("/create", handle.Create)
	g.GET("/list", handle.List)
	g.GET("/detail", handle.Detail)
	g.POST("/update", handle.Update)
	return svc
}

func SetupThemeRoutes(rg *mw.RouteGroup, db *gorm.DB) {
	model := projectmodel.NewProjectModel(db)
	svc := projectservice.NewService(model)
	h := &ThemeHandle{svc: svc}

	g := rg.Group("/theme", builtin.SessionAuthMiddleware())
	g.GET("/list", h.List)
	g.POST("/create", h.Create)
	g.POST("/update", h.Update)
	g.POST("/activate", h.Activate)
	g.POST("/delete", h.Delete)
	g.GET("/active", h.Active)
}
