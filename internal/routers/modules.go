package routers

import (
	"context"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// assembly 只持有平台实例与本次启动的生命周期，不承载服务查找。
type assembly struct {
	router         *gin.Engine
	registry       *mw.Registry
	toolReg        *mcp.Registry
	db             *gorm.DB
	dbReady        bool
	api            *gin.RouterGroup
	authorizedAPI  *mw.RouteGroup
	bgCtx          context.Context
	bgCancel       context.CancelFunc
	backgroundStop func()
	backlog        *readyz.Registry
	fanout         *publish.Fanout
	tasks          []lifecycle.BackgroundTask
}

func runAssembly(a *assembly, ready func() error) {
	if a == nil {
		return
	}
	wireAdminViewPort()
	wireViewRenderScope()
	if !a.buildPlatform(ready) {
		return
	}
	a.mountModules()
	a.toolReg.Freeze()
	if err := a.fanout.RequireSources(publish.SourceTypePage, publish.SourceTypePresentation); err != nil {
		panic(err)
	}
	a.startBackgroundTasks()
}
