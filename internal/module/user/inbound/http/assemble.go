package userhttp

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	mailcontract "go_wp/internal/module/mail/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	usermcp "go_wp/internal/module/user/inbound/mcp"
	"go_wp/pkg/auth"
	"go_wp/pkg/wiring"
)

// Assemble 是用户模块的装配入口：用邮件模块的事务发送构造服务，挂访客 / 后台
// 路由与后台客户页面组、注册客户工具、交出用户能力，并把访客登录探针交给访问守卫。
//
// 事务发送是构造型依赖（邮件在本模块之前装配）；后台客户页要的会员等级、订单
// 概况等来自本模块之后的模块，延迟到 Resolve 阶段挂载。
func Assemble(caps *wiring.Caps) {
	db := wiring.DB(caps)
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	mailSvc := wiring.Must[mailcontract.MailService](caps, mailcontract.CapMailService)
	sender, ok := mailSvc.(mailcontract.TransactionalSender)
	if !ok {
		panic("邮箱模块未实现 TransactionalSender（事务发送契约），装配缺陷")
	}

	svc := SetupUserRoutes(wiring.RouteRegistry(caps), wiring.Router(caps), db, sender, "go_wp")
	caps.Provide(usercontract.CapUserService, svc)

	admin, ok := svc.(usercontract.CustomerAdminPort)
	if !ok {
		panic("用户模块未实现 CustomerAdminPort（后台客户管理契约），装配缺陷")
	}
	SetupCustomerAdminRoutes(wiring.AuthorizedAPI(caps), admin)

	// 访问守卫只读访客会话：同一份 cookie 判断「是否已登录」，不查库之外的东西。
	builtin.SetAccessGuardLoginProbe(visitorLoginProbe(svc))

	if customerTools, err := usermcp.QueryTools(admin); err != nil {
		panic("客户工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(customerTools...); err != nil {
		panic("客户工具注册失败：" + err.Error())
	}

	customerWriter, ok := admin.(usercontract.CustomerWriter)
	if !ok {
		panic("user: 后台服务未实现 CustomerWriter（装配期接线错误）")
	}
	if customerWriteTools, err := usermcp.WriteTools(customerWriter); err != nil {
		panic("客户写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(customerWriteTools...); err != nil {
		panic("客户写工具注册失败：" + err.Error())
	}

	// 后台客户页面组：会员等级与订单概况由别的模块提供，延迟到 Resolve 再挂。
	wiring.Require[membershipcontract.MembershipService](caps, membershipcontract.CapMembershipService,
		"客户列表需要会员等级与筛选", func(membership membershipcontract.MembershipService) error {
			orders, ok := wiring.Try[ordercontract.OrderService](caps, ordercontract.CapOrderService)
			if !ok {
				return errors.New("缺少 order.OrderService：客户列表无法挂载")
			}
			assignments, ok := membership.(membershipcontract.AssignmentAdminPort)
			if !ok {
				return errors.New("会员模块未实现 AssignmentAdminPort（客户列表按等级筛选依赖它）")
			}
			tiers, ok := membership.(membershipcontract.TierAdminPort)
			if !ok {
				return errors.New("会员模块未实现 TierAdminPort（客户列表的等级下拉依赖它）")
			}
			SetupCustomerPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), admin, orders, projects,
				membership, orders, orders, orders, orders, assignments, tiers)
			return nil
		})
}

// visitorLoginProbe 把访客会话读成「是否已登录」，供访问守卫判断登录态。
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
