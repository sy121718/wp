package membershiphttp

import (
	"context"
	"errors"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipmcp "go_wp/internal/module/membership/inbound/mcp"
	membershipservice "go_wp/internal/module/membership/service"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/wiring"
)

// Assemble 是会员模块的装配入口：构造服务、挂 API 与后台页面组、注册会员工具，
// 交出会员能力，并登记等级重算循环。
//
// 消费额批量只读来自订单模块（订单在本模块之后装配），延迟到 Resolve 阶段接线。
func Assemble(caps *wiring.Caps) {
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc := SetupMembershipRoutes(wiring.AuthorizedAPI(caps), wiring.AdminPages(caps), wiring.DB(caps), projects)
	caps.Provide(membershipcontract.CapMembershipService, svc)

	if memberTools, err := membershipmcp.Tools(svc); err != nil {
		panic("会员工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(memberTools...); err != nil {
		panic("会员工具注册失败：" + err.Error())
	}

	memberWriter, ok := svc.(membershipcontract.Writer)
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
			setter, ok := svc.(interface {
				SetPurchaseSource(membershipcontract.PurchaseSource)
			})
			if !ok {
				return errors.New("会员模块未提供消费额来源注入点（SetPurchaseSource）")
			}
			setter.SetPurchaseSource(source)
			return nil
		})

	concrete, ok := svc.(*membershipservice.Service)
	if !ok {
		panic("会员模块装配返回的不是具体 service（等级重算循环无法启动）")
	}
	caps.AddTasks(lifecycle.BackgroundTask{Name: "membership.recalc", Start: func(ctx context.Context) func() {
		return concrete.StartRecalcScheduler(ctx)
	}})
}
