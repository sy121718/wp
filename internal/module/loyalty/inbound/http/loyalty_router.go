package loyaltyhttp

import (
	"context"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"time"
)

type LoyaltyDeps struct {
	Platform         *platform.Platform
	Orders           ordercontract.RewardOrderPort
	Projects         loyaltyservice.ProjectPort
	Sites            projectcontract.SiteReader
	PublicMiddleware []web.Middleware
}
type LoyaltyModule struct {
	Service *loyaltyservice.Service
	deps    LoyaltyDeps
}

func NewLoyaltyModule(d LoyaltyDeps) *LoyaltyModule {
	return &LoyaltyModule{Service: loyaltyservice.NewService(d.Platform.DB, d.Orders, d.Projects, d.Sites), deps: d}
}
func (m *LoyaltyModule) Setup() {
	h := NewHandle(m.Service)
	p := m.deps.Platform
	if p.AdminPages != nil {
		g := p.AdminPages.Scene("loyalty")
		g.GET("/loyalty", mw.PageAuthz("/admin/loyalty"), h.Workspace).Page("admin/loyalty/loyalty.html")
		g.POST("/loyalty/settings", mw.PageAuthzAs("/admin/loyalty/settings", "POST"), h.Save)
	}
	g := p.Router.Scene("loyalty").Group("/api/site/loyalty", m.deps.PublicMiddleware...)
	g.GET("/card", web.NoStore, h.Card).Fragment("site/loyalty_card.html")
	g.POST("/redeem", h.Redeem)
}
func (m *LoyaltyModule) Tasks() []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{{Name: "loyalty.orders", Start: func(ctx context.Context) func() {

		return lifecycle.PeriodicTask{Interval: 15 * time.Second, Timeout: time.Minute, Round: func(ctx context.Context) {
			projects, err := m.deps.Projects.ListProjectIDs(ctx)
			if err != nil {
				logger.Scene("loyalty").Error(err, "读取权益同步工程失败")
				return
			}
			for _, project := range projects {
				err := m.Service.SyncPending(ctx, project)
				if err != nil {
					logger.Scene("loyalty").Error(err, "同步订单权益失败")
				}

				if err := m.Service.ExpireDue(ctx, project); err != nil {
					logger.Scene("loyalty").Error(err, "积分到期处理失败")
				}
			}
		}}.Start(ctx)
	}}}
}
