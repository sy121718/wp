package userhttp

import (
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	usermcp "go_wp/internal/module/user/inbound/mcp"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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

// UserConfig 是 user 模块构造自身所需的依赖。
type UserConfig struct {
	DB *gorm.DB

	Mail     usercontract.MailSender
	SiteName string
}

// UserModule 是 user 模块的装配结果。
type UserModule struct {
	Service *userservice.Service
}

// NewUserModule 构造 user 服务。
func NewUserModule(c UserConfig) *UserModule {
	return &UserModule{Service: userservice.NewService(c.DB, c.Mail, c.SiteName)}
}

// UserSetupDeps 是挂载 user 入口时需要的平台句柄与客户页读口。
type UserSetupDeps struct {
	*platform.Platform

	Orders          ordercontract.CustomerOrderSummaryReader
	Growth          ordercontract.CustomerGrowthReader
	Segments        ordercontract.CustomerSegmentReader
	Rfm             ordercontract.CustomerRfmReader
	Cohort          ordercontract.CustomerCohortReader
	Projects        projectcontract.ProjectService
	Membership      membershipcontract.Reader
	MembershipAdmin membershipcontract.AssignmentAdminPort
	MembershipTiers membershipcontract.TierAdminPort
}

// Setup 初始化访客会话，并挂载 user 的访客面、后台 API 与客户页面。
func (m *UserModule) Setup(d UserSetupDeps) error {
	if err := SetupVisitorSessionStore(); err != nil {
		return err
	}
	SetupUserRoutes(d.Router, d.API, m.Service)
	SetVisitorLoginProbe(m.Service)
	SetupCustomerPages(d.AdminPages, m.Service, d.Orders, d.Projects, d.Membership,
		d.Growth, d.Segments, d.Rfm, d.Cohort, d.MembershipAdmin, d.MembershipTiers)
	if d.Tools != nil {
		if err := m.RegisterTools(d.Tools); err != nil {
			return err
		}
	}
	return nil
}

// RegisterTools 把 user 的 MCP 工具注册到应用工具表。
func (m *UserModule) RegisterTools(reg *mcp.Registry) error {
	return usermcp.RegisterCustomerTools(reg, m.Service)
}
