package projecthttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
)

// SetupProjectRoutes 只挂端点：工程服务由应用启动层构造后传入。
func SetupProjectRoutes(g *mw.RouteGroup, svc *projectservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	theme := &ThemeHandle{svc: svc}
	themeGroup := g.Group("/theme", builtin.SessionAuthMiddleware())
	themeGroup.GET("/list", theme.List)
	themeGroup.POST("/create", theme.Create)
	themeGroup.POST("/update", theme.Update)
	themeGroup.POST("/activate", theme.Activate)
	themeGroup.POST("/delete", theme.Delete)
	themeGroup.GET("/active", theme.Active)

	group := g.Group("/project", builtin.SessionAuthMiddleware())
	group.POST("/create", handle.Create)
	group.GET("/list", handle.List)
	group.GET("/detail", handle.Detail)
	group.POST("/update", handle.Update)
}

// BackgroundTasks 交出启动期一次性的默认主题补齐；失败只记日志、不阻断启动。
// 启动与停止由应用启动层统一负责。
func BackgroundTasks(svc *projectservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{
		Name: "project.default-themes",
		Start: func(ctx context.Context) func() {
			fixed, err := svc.EnsureDefaultThemes(ctx)
			if err != nil {
				logger.Scene("init").Error(err, "默认主题补齐失败（不阻断启动）")
			} else if fixed > 0 {
				logger.Scene("init").With("count", fixed).Info("已为无主题工程补默认主题（后台风格色值）")
			}
			return nil
		},
	}}
}
