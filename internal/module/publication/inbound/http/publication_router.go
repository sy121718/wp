package pubhttp

import (
	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	pubservice "go_wp/internal/module/publication/service"
	pageview "go_wp/pkg/view"
)

// PublicationDeps 是 publication 模块构造与挂载所需的依赖。
type PublicationDeps struct {
	Core *appcore.Core
}

// PublicationModule 是 publication 模块的装配结果。
type PublicationModule struct {
	Service *pubservice.Service

	core *appcore.Core
}

// NewPublicationModule 构造 publication 服务。
func NewPublicationModule(d PublicationDeps) *PublicationModule {
	return &PublicationModule{Service: pubservice.NewService(d.Core.DB), core: d.Core}
}

// Setup 是 publication 模块唯一入口。
func (m *PublicationModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil || m.core.API == nil {
		return
	}
	group := m.core.API.Group("/publication", builtin.SessionAuthMiddleware())
	group.GET("/receipts/pending", PublicationPendingReceipts(m.Service))

	// 真实入口是 POST /api/publication/seo-audit，鉴权按复用的 /api/seo/audit 策略对象校验。
	group.RouterGroup.POST("/seo-audit", builtin.CasbinMiddlewareForPath("/api/seo/audit"),
		pageview.HTMLFragment, NewSeoAuditHandle(m.Service.RunSEOAudit).SeoAudit)
}
