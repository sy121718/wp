package affiliatehttp

import (
	"context"
	affiliateservice "go_wp/internal/module/affiliate/service"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"time"
)

type AffiliateDeps struct {
	Platform         *platform.Platform
	Orders           ordercontract.BenefitConsumerPort
	Projects         affiliateservice.ProjectPort
	Sites            projectcontract.SiteReader
	PublicMiddleware []web.Middleware
}
type AffiliateModule struct {
	Service *affiliateservice.Service
	deps    AffiliateDeps
}

func NewAffiliateModule(d AffiliateDeps) *AffiliateModule {
	return &AffiliateModule{Service: affiliateservice.NewService(d.Platform.DB, d.Orders, d.Projects, d.Sites), deps: d}
}
func (m *AffiliateModule) Setup() {
	h := NewHandle(m.Service)
	p := m.deps.Platform
	if p.AdminPages != nil {
		g := p.AdminPages.Scene("affiliate")
		g.GET("/affiliate", mw.PageAuthz("/admin/affiliate"), h.Workspace).Page("admin/affiliate/affiliate.html")
		g.POST("/affiliate/settings", mw.PageAuthzAs("/admin/affiliate/settings", "POST"), h.Save)
		g.POST("/affiliate/member", mw.PageAuthzAs("/admin/affiliate/member", "POST"), h.Member)
		g.POST("/affiliate/settle", mw.PageAuthzAs("/admin/affiliate/settle", "POST"), h.Settle)
	}
	g := p.Router.Scene("affiliate").Group("/api/site/affiliate", m.deps.PublicMiddleware...)
	g.GET("/card", web.NoStore, h.Card).Fragment("site/affiliate_card.html")
	g.POST("/join", h.Join)
	g.GET("/invite", web.NoStore, h.Invite).Fragment("site/affiliate_invite.html")
}
func (m *AffiliateModule) Tasks() []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{{Name: "affiliate.orders", Start: func(ctx context.Context) func() {

		return lifecycle.PeriodicTask{Interval: 15 * time.Second, Timeout: time.Minute, Round: func(ctx context.Context) {
			projects, err := m.deps.Projects.ListProjectIDs(ctx)
			if err != nil {
				logger.Scene("affiliate").Error(err, "读取权益同步工程失败")
				return
			}
			for _, project := range projects {
				err := m.Service.SyncPending(ctx, project)
				if err != nil {
					logger.Scene("affiliate").Error(err, "同步订单权益失败")
					continue
				}

			}
		}}.Start(ctx)
	}}}
}
