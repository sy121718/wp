package routers

import (
	"fmt"

	"go_wp/config"
	securityhttp "go_wp/internal/module/security/inbound/http"
	"go_wp/pkg/geoip"
	"go_wp/pkg/waf"
)

// installSecurityObserver 必须先于 buildPlatform 注册的静态面、探针和业务路由。
// web.Router 在注册时固定中间件链；观察器只归本次装配持有，服务就绪后一次接齐。
func (a *assembly) installSecurityObserver() error {
	snap, err := config.Current()
	if err != nil {
		return err
	}
	locator, err := geoip.Open(snap.GeoIP.DatabasePath)
	if err != nil {
		return fmt.Errorf("初始化离线 GeoIP 失败: %w", err)
	}
	a.securityGeoIP = locator
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		return fmt.Errorf("初始化 WAF 检测引擎失败: %w", err)
	}
	a.securityEngine = engine
	a.securityObserver = securityhttp.NewObserver(engine, locator)
	a.router.Use(a.securityObserver.Middleware())
	return nil
}

func (a *assembly) installSecurityModule(w *moduleWiring) error {
	w.security = securityhttp.NewSecurityModule(securityhttp.SecurityDeps{
		Platform: w.platform,
		Engine:   a.securityEngine,
		Admins:   w.admin.Service,
		GeoIP:    a.securityGeoIP,
	})
	svc := w.security.Service
	if err := svc.Initialize(a.bgCtx); err != nil {
		return fmt.Errorf("装载 WAF 安全配置失败: %w", err)
	}
	if err := a.securityObserver.Link(svc); err != nil {
		return err
	}
	a.securityService = svc
	return nil
}
