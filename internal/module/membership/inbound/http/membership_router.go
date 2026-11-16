package membershiphttp

import (
	"context"
	"errors"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipmcp "go_wp/internal/module/membership/inbound/mcp"
	membershipmodel "go_wp/internal/module/membership/model"
	membershipservice "go_wp/internal/module/membership/service"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[membershipcontract.MembershipService](membershipcontract.CapMembershipService, SetupMembershipRoutes)
}

// SetupMembershipRoutes 是会员模块唯一入口：取依赖、构造服务、挂 API 与后台页面组、
// 注册会员工具、登记等级重算循环，交出会员能力。
//
// 消费额批量只读来自订单模块，两者相互取用会成环，延迟到 Resolve 阶段接线。
func SetupMembershipRoutes(caps *wiring.Caps) membershipcontract.MembershipService {
	db := wiring.DB(caps)
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc := membershipservice.NewService(membershipmodel.NewModel(db), projects)
	var member membershipcontract.MembershipService = svc
	handle := NewHandle(member)

	g := wiring.AuthorizedAPI(caps).Group("/membership")

	g.GET("/tier/list", handle.ListTiers)
	g.GET("/tier/get", handle.GetTier)
	g.POST("/tier/create", pageview.HTMLFragment, handle.CreateTier)
	g.POST("/tier/update", pageview.HTMLFragment, handle.UpdateTier)
	g.POST("/tier/delete", pageview.HTMLFragment, handle.DeleteTier)
	g.POST("/entitlement/save", pageview.HTMLFragment, handle.SaveEntitlements)

	g.GET("/assign/list", handle.ListAssignments)
	g.POST("/assign/set", pageview.HTMLFragment, handle.AssignSet)
	g.POST("/assign/unlock", pageview.HTMLFragment, handle.AssignUnlock)

	g.GET("/resolve", handle.Resolve)

	g.POST("/recalc", pageview.HTMLFragment, handle.Recalc)

	SetupMembershipPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc, projects)

	if memberTools, err := membershipmcp.Tools(member); err != nil {
		panic("会员工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(memberTools...); err != nil {
		panic("会员工具注册失败：" + err.Error())
	}

	memberWriter, ok := member.(membershipcontract.Writer)
	if !ok {
		panic("会员模块未实现写工具所需的 Writer，装配缺陷")
	}
	if memberWriteTools, err := membershipmcp.WriteTools(memberWriter); err != nil {
		panic("会员写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(memberWriteTools...); err != nil {
		panic("会员写工具注册失败：" + err.Error())
	}

	// 消费额来源：等级重算按订单的已付金额累计（必需）。
	wiring.Require[membershipcontract.PurchaseSource](caps, ordercontract.CapOrderService,
		"会员等级重算需要订单消费额", func(source membershipcontract.PurchaseSource) error {
			setter, ok := member.(interface {
				SetPurchaseSource(membershipcontract.PurchaseSource)
			})
			if !ok {
				return errors.New("会员模块未提供消费额来源注入点（SetPurchaseSource）")
			}
			setter.SetPurchaseSource(source)
			return nil
		})

	concrete, ok := member.(*membershipservice.Service)
	if !ok {
		panic("会员模块装配返回的不是具体 service（等级重算循环无法启动）")
	}
	caps.AddTasks(lifecycle.BackgroundTask{Name: "membership.recalc", Start: func(ctx context.Context) func() {
		return concrete.StartRecalcScheduler(ctx)
	}})

	caps.Provide(membershipcontract.CapMembershipService, member)
	return member
}
