package userhttp

import (
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	usercontract "go_wp/internal/module/user/contract"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/auth"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupUserRoutes 只挂访客面与后台客户 API：服务由启动层构造后传入。
//
// 会话 CookieStore 与访问守卫登录探针是**启动期的包级状态**，已改成启动层显式调用
// （SetupVisitorSessionStore / SetVisitorLoginProbe），不在这里顺手装。
func SetupUserRoutes(engine *gin.Engine, api *mw.RouteGroup, svc *userservice.Service) {
	if svc == nil {
		return
	}
	h := NewHandle(svc)
	setupSiteUserRoutes(engine, h)

	// *userservice.Service 对 CustomerAdminPort 的实现由 service 包的编译期断言保证，
	// 这里直接传，不再做运行期断言。
	SetupCustomerAdminRoutes(api, svc)
}

func SetupCustomerAdminRoutes(rg *mw.RouteGroup, svc usercontract.CustomerAdminPort) {
	if rg == nil || svc == nil {
		return
	}
	h := NewCustomerHandle(svc)
	g := rg.Group("/customer")
	g.GET("/list", h.ListCustomers)
	g.GET("/get", h.GetCustomer)
	g.POST("/status", pageview.HTMLFragment, h.SetCustomerStatus)
	g.POST("/unlock", pageview.HTMLFragment, h.UnlockCustomer)
	g.POST("/bulk-status", pageview.HTMLFragment, h.BulkCustomerStatus)
	g.POST("/bulk-unlock", pageview.HTMLFragment, h.BulkCustomerUnlock)
}

// SetupVisitorSessionStore 建立访客会话 CookieStore（原包级副作用的显式入口）。
//
// 必须在注册访客路由之前调用：store 是包内唯一的会话读写通道。
func SetupVisitorSessionStore() error { return setupUserCookieStore() }

// SetVisitorLoginProbe 把访客会话读成「是否已登录」，供访问守卫判断登录态。
//
// 这是启动期的一次性接线（守卫在中间件包里等它），所以由启动层调用而不是路由装配。
func SetVisitorLoginProbe(svc usercontract.UserService) {
	builtin.SetAccessGuardLoginProbe(visitorLoginProbe(svc))
}

func visitorLoginProbe(svc usercontract.UserService) func(*gin.Context) bool {
	if svc == nil {
		return nil
	}
	store, err := auth.NamedCookieStore(userSessionCookieName)
	if err != nil {
		return nil
	}
	return func(c *gin.Context) bool {
		if c == nil || c.Request == nil {
			return false
		}
		sess, serr := store.Get(c.Request, userSessionCookieName)
		if serr != nil {
			return false
		}
		raw, ok := sess.Values[userSessionTokenKey].(string)
		if !ok {
			return false
		}
		token := strings.TrimSpace(raw)
		if token == "" {
			return false
		}
		id, ok := svc.ResolveVisitorID(c.Request.Context(), token)
		return ok && id != 0
	}
}
