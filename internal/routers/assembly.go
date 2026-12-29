package routers

import (
	"context"
	"errors"
	"sync/atomic"

	projectservice "go_wp/internal/module/project/service"
	securityhttp "go_wp/internal/module/security/http"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/captcha"
	"go_wp/pkg/feature"
	"go_wp/pkg/geoip"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/publish"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
	"go_wp/pkg/web/readyz"
	"gorm.io/gorm"
)

// assembly 只持有平台实例与本次启动的生命周期，不承载服务查找。
type assembly struct {
	router                *web.Router
	db                    *gorm.DB
	dbReady               bool
	features              *feature.Manager
	api                   *web.Router
	authorizedAPI         *web.Router
	bgCtx                 context.Context
	bgCancel              context.CancelFunc
	backgroundStop        func()
	backlog               *readyz.Registry
	fanout                *publish.Fanout
	tasks                 []lifecycle.BackgroundTask
	runtimeOpts           RuntimeOptions
	hostRegistry          *projectservice.HostRegistry
	siteSvc               *projectservice.SiteService
	signVitalVersion      func(project, site, path, hash string) string
	reloadFeatures        func(context.Context) error
	cdnEdgeMaxAge         atomic.Int64
	cdnPurger             *publish.CloudflarePurger
	unregisterCDNObserver func()
	visitorChallenge      *captcha.VisitorChallenge
	securityEngine        *waf.Engine
	securityObserver      *securityhttp.Observer
	securityService       *securityservice.Service
	securityGeoIP         *geoip.Reader
}

func runAssembly(a *assembly, ready func() error, startTasks bool) (err error) {
	if a == nil {
		return errors.New("routers: assembly 不能为空")
	}
	defer func() {
		if err != nil && a.securityService != nil {
			err = errors.Join(err, a.securityService.CloseSpool())
			a.securityService = nil
		}
		if err != nil && a.securityGeoIP != nil {
			err = errors.Join(err, a.securityGeoIP.Close())
		}
	}()
	if err := a.installSecurityObserver(); err != nil {
		return err
	}
	wireViewPorts(a.router, appDebugMode())
	if !a.buildPlatform(ready) {
		return ErrPlatformNotReady
	}
	if err := a.installModules(); err != nil {
		return err
	}
	if err := a.router.BindViews(); err != nil {
		return err
	}
	if err := a.fanout.RequireSources(publish.SourceTypePage, publish.SourceTypePresentation); err != nil {
		return err
	}
	if startTasks {
		a.startBackgroundTasks()
	}
	return nil
}

// ErrPlatformNotReady 表示数据库或平台底座未就绪，业务模块无法装配。
var ErrPlatformNotReady = errors.New("数据库或平台底座未就绪，业务模块未装配")

// newAssembly 建立一次装配实例：登记索引、工具注册表与后台停止表都归它持有。
func newAssembly(ctx context.Context, router *web.Router) *assembly {
	return newAssemblyWithOptions(ctx, router, RuntimeOptions{})
}

func newAssemblyWithOptions(ctx context.Context, router *web.Router, opts RuntimeOptions) *assembly {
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
		router:      router,
		bgCtx:       bgCtx,
		bgCancel:    bgCancel,
		backlog:     readyz.NewRegistry(),
		fanout:      publish.NewFanout(),
		runtimeOpts: opts,
	}
}

// handle 把装配实例投影成交给调用方的句柄。
func (a *assembly) handle() *Assembly {
	if a == nil {
		return nil
	}
	return &Assembly{
		inner:    a,
		bgCancel: a.bgCancel,
	}
}
