package pubhttp

import (
	"go_wp/internal/middleware/builtin"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// PublicationDeps 是 publication 模块构造与挂载所需的依赖。
type PublicationDeps struct {
	Platform *platform.Platform
}

// PublicationModule 是 publication 模块的装配结果。
type PublicationModule struct {
	Service *pubservice.Service

	platform *platform.Platform
}

// NewPublicationModule 构造 publication 服务。
func NewPublicationModule(d PublicationDeps) *PublicationModule {
	return &PublicationModule{Service: pubservice.NewService(d.Platform.DB), platform: d.Platform}
}

// Setup 是 publication 模块唯一入口。
func (m *PublicationModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil || m.platform.API == nil {
		return
	}
	group := m.platform.API.Group("/publication", builtin.SessionAuthMiddleware())
	group.GET("/receipts/pending", PublicationPendingReceipts(m.Service))

	// 真实入口是 POST /api/publication/seo-audit，鉴权按复用的 /api/seo/audit 策略对象校验。
	group.POST("/seo-audit", builtin.CasbinMiddlewareForPath("/api/seo/audit"),
		pageview.HTMLFragment, NewSeoAuditHandle(m.Service.RunSEOAudit).SeoAudit)
}
