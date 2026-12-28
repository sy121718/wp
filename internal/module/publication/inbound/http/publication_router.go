package pubhttp

import (
	projectcontract "go_wp/internal/module/project/contract"
	pubservice "go_wp/internal/module/publication/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// PublicationDeps 是 publication 模块构造与挂载所需的依赖。
type PublicationDeps struct {
	Platform *platform.Platform
	Sites    projectcontract.SiteReader
	Projects pubservice.ProjectPort
}

// PublicationModule 是 publication 模块的装配结果。
type PublicationModule struct {
	Service *pubservice.Service

	platform *platform.Platform
	audit    *pubservice.SEOAuditService
}

// NewPublicationModule 构造 publication 服务。
func NewPublicationModule(d PublicationDeps) *PublicationModule {
	svc := pubservice.NewService(d.Platform.DB)
	svc.Link(pubservice.PublicationLinkDeps{Features: d.Projects})
	return &PublicationModule{Service: svc, platform: d.Platform, audit: pubservice.NewSEOAuditService(d.Platform.DB, d.Sites, d.Projects)}
}

// Setup 是 publication 模块唯一入口。
func (m *PublicationModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil || m.platform.API == nil {
		return
	}
	group := m.platform.API.Group("/publication", mw.SessionAuthMiddleware()).Scene("publication")
	group.JSON().GET("/receipts/pending", PublicationPendingReceipts(m.Service))

	// 父组检查体检动作权限，本入口还要求具备 SEO 控制台权限。
	group.Fragment().POST("/seo-audit", mw.CasbinMiddlewareForPath("/api/seo/audit"),
		NewSeoAuditHandle(m.audit.RunSEOAudit).SeoAudit)
}
