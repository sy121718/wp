package giftcardhttp

import (
	giftcardservice "go_wp/internal/module/giftcard/service"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

type Deps struct {
	Platform         *platform.Platform
	Projects         giftcardservice.Projects
	Sites            projectcontract.SiteReader
	Users            usercontract.BasicCustomerReader
	PublicMiddleware []web.Middleware `wire:"visitorIdentity"`
}
type Module struct {
	Service *giftcardservice.Service
	deps    Deps
}

func NewGiftCardModule(d Deps) *Module {
	return &Module{Service: giftcardservice.NewService(d.Platform.DB, d.Projects, d.Sites, d.Users), deps: d}
}
func (m *Module) Setup() {
	p := m.deps.Platform
	h := &Handle{svc: m.Service}
	if p.AdminPages != nil {
		g := p.AdminPages.Scene("giftcard")
		g.GET("/giftcards", mw.PageAuthz("/admin/giftcards"), h.Admin).Page("admin/giftcard/giftcards.html")
		g.POST("/giftcards/issue", mw.PageAuthzAs("/admin/giftcards/issue", "POST"), h.Issue)
		g.POST("/giftcards/change", mw.PageAuthzAs("/admin/giftcards/change", "POST"), h.Change)
	}
	p.Router.Scene("giftcard").Group("/api/site/giftcards", m.deps.PublicMiddleware...).GET("/card", web.NoStore, h.Card).Fragment("site/giftcard_card.html")
}
