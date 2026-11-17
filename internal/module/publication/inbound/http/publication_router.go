package pubhttp

import (
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// PublicationConfig 是 publication 模块构造自身所需的依赖。
type PublicationConfig struct {
	DB *gorm.DB
}

// PublicationModule 是 publication 模块的装配结果。
type PublicationModule struct {
	Service *pubservice.Service
}

// NewPublicationModule 构造 publication 服务。
func NewPublicationModule(c PublicationConfig) *PublicationModule {
	return &PublicationModule{Service: pubservice.NewService(c.DB)}
}

// Setup 是 publication 模块唯一入口。
func (m *PublicationModule) Setup(p *platform.Platform) {
	if p == nil || m == nil || m.Service == nil || p.API == nil {
		return
	}
	group := p.API.Group("/publication", builtin.SessionAuthMiddleware())
	group.GET("/receipts/pending", PublicationPendingReceipts(m.Service))

	// 真实入口是 POST /api/publication/seo-audit，鉴权按复用的 /api/seo/audit 策略对象校验。
	group.RouterGroup.POST("/seo-audit", builtin.CasbinMiddlewareForPath("/api/seo/audit"),
		pageview.HTMLFragment, NewSeoAuditHandle(m.Service.RunSEOAudit).SeoAudit)
}
