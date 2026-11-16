package projecthttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	projectmodel "go_wp/internal/module/project/model"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/wiring"

	"gorm.io/gorm"
)

// init 登记本模块的构造配方：容器第一次取用工程能力时才真正构造。
func init() {
	wiring.Register[projectcontract.ProjectService](projectcontract.CapProjectService, SetupProjectRoutes)
}

// SetupProjectRoutes 是工程模块唯一入口：构造服务、挂路由、登记启动期任务、交出能力。
func SetupProjectRoutes(caps *wiring.Caps) projectcontract.ProjectService {
	rg := wiring.AuthorizedAPI(caps)
	db := wiring.DB(caps)

	model := projectmodel.NewProjectModel(db)
	svc := projectservice.NewService(model)
	handle := NewHandle(svc)

	SetupThemeRoutes(rg, db)
	g := rg.Group("/project", builtin.SessionAuthMiddleware())
	g.POST("/create", handle.Create)
	g.GET("/list", handle.List)
	g.GET("/detail", handle.Detail)
	g.POST("/update", handle.Update)

	// 启动期一次：为没有主题的工程补默认主题，失败只记日志，不阻断启动。
	caps.AddTasks(lifecycle.BackgroundTask{Name: "project.default-themes", Start: func(ctx context.Context) func() {
		fixed, err := svc.EnsureDefaultThemes(ctx)
		if err != nil {
			logger.Scene("init").Error(err, "默认主题补齐失败（不阻断启动）")
		} else if fixed > 0 {
			logger.Scene("init").With("count", fixed).Info("已为无主题工程补默认主题（后台风格色值）")
		}
		return nil
	}})

	caps.Provide(projectcontract.CapProjectService, svc)
	return svc
}

// SetupThemeRoutes 挂工程主题的后台入口。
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
