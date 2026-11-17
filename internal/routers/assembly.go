package routers

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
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
	wireViewPorts()
	if !a.buildPlatform(ready) {
		return
	}
	a.installModules()
	a.toolReg.Freeze()
	if err := a.fanout.RequireSources(publish.SourceTypePage, publish.SourceTypePresentation); err != nil {
		panic(err)
	}
	a.startBackgroundTasks()
}

// newAssembly 建立一次装配实例：登记索引、工具注册表与后台停止表都归它持有。
func newAssembly(ctx context.Context, router *gin.Engine) *assembly {
	if router == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// 每次装配建一个登记索引：它随本次的 RouteGroup / 模块装配下发。
	// 包级 mw.Snapshot()/Reset() 只服务于没有装配索引的模块单测，
	// 因此测试里的 Reset 不会清掉正在服务实例的索引。
	bgCtx, bgCancel := context.WithCancel(ctx)
	return &assembly{
		router:   router,
		registry: mw.NewRegistry(),
		toolReg:  mcp.NewRegistry(),
		bgCtx:    bgCtx,
		bgCancel: bgCancel,
		backlog:  readyz.NewRegistry(),
		fanout:   publish.NewFanout(),
	}
}

// handle 把装配实例投影成交给调用方的句柄。
func (a *assembly) handle() *Assembly {
	if a == nil {
		return nil
	}
	var stops []func()
	if a.backgroundStop != nil {
		stops = append(stops, a.backgroundStop)
	}
	return &Assembly{registry: a.registry, bgCancel: a.bgCancel, stops: stops}
}
