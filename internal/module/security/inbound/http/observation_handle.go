package securityhttp

import (
	"errors"
	securityenums "go_wp/internal/module/security/enums"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/geoip"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/risk"
	"go_wp/pkg/view"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
	"net/http"
	"sync/atomic"
)

// Observer 先于路由注册挂载，装配结束前一次性接入成品服务。
type Observer struct {
	engine  *waf.Engine
	service atomic.Pointer[securityservice.Service]
	geoIP   *geoip.Reader
}

func NewObserver(engine *waf.Engine, locator *geoip.Reader) *Observer {
	return &Observer{engine: engine, geoIP: locator}
}
func (o *Observer) Link(svc *securityservice.Service) error {
	if svc == nil || !o.service.CompareAndSwap(nil, svc) {
		return errors.New("security: 观察服务必须且只能接线一次")
	}
	return nil
}

func (o *Observer) Middleware(publicationRead func(*web.Ctx) bool) web.Middleware {
	return func(c *web.Ctx) {
		svc := o.service.Load()
		if svc == nil || o.engine == nil {
			view.FailScene(c, "security", securityenums.Err(securityenums.ErrNotReady))
			c.Abort()
			return
		}
		route := c.FullPath()
		// 这些是 StaticFS 与探针注册的精确模式，不按请求后缀猜测静态资源。
		switch route {
		case "/static/{path...}", "/storage/{path...}", "/livez", "/readyz":
			c.Next()
			return
		}
		// 必须先确认服务就绪。仅让已认证网关的普通发布页读取省去本地观察。
		if publicationRead != nil && publicationRead(c) && c.TrustedEdge() != "" {
			svc.RecordEdgeRead()
			c.Next()
			return
		}
		if route == "" {
			route = "__unmatched__"
		}
		clientIP := c.ClientIP()
		result := o.engine.Inspect(c.Request(), waf.Metadata{RequestID: mw.RequestID(c), Route: route, ClientIP: clientIP, CountryCode: o.geoIP.CountryCode(clientIP)})
		svc.Record(result)
		// 只有业务写入会调用检查。GET、HEAD、静态与探针不创建关联状态。
		if c.Request().Method == http.MethodPost && svc.RiskEnabled() {
			edge := c.EdgeSignals()
			req := c.Request()
			ctx, finish := svc.Guard(req.Context(), result, risk.Signals{Provider: edge.Provider, BotScore: edge.BotScore, Fingerprint: edge.Fingerprint, UserAgent: req.UserAgent(), Language: req.Header.Get("Accept-Language")}, edge.TraceID)
			c.SetRequest(req.WithContext(ctx))
			c.AfterResponse(finish)
		}
		c.Next()
	}
}
