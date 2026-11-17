package pubhttp

import (
	"net/http"

	"gorm.io/gorm"

	pubcontract "go_wp/internal/module/publication/contract"
	pubenums "go_wp/internal/module/publication/enums"
	pubservice "go_wp/internal/module/publication/service"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

func PublicationPendingReceipts(svc pubcontract.PublicationService) gin.HandlerFunc {
	return func(c *gin.Context) {
		list, err := svc.ListPendingReceipts(c.Request.Context())
		if err != nil {
			logger.Scene("publication").With("path", c.Request.URL.Path).Error(err, "待处理回执查询失败")
			response.ErrorWithMessage(c, http.StatusInternalServerError, pubenums.ErrInternal)
			return
		}
		response.Success(c, gin.H{"items": list, "total": len(list)})
	}
}

// SetupPublicationRoutes 只挂端点：发布服务由应用启动层构造后传入。
//
// SEO 审计入口的真实协议与守卫也在这里声明，启动层不必知道。
func SetupPublicationRoutes(g *mw.RouteGroup, svc *pubservice.Service) {
	if g == nil || svc == nil {
		return
	}
	group := g.Group("/publication", builtin.SessionAuthMiddleware())
	group.GET("/receipts/pending", PublicationPendingReceipts(svc))

	// 真实入口是 POST /api/publication/seo-audit，鉴权按复用的 /api/seo/audit 策略对象校验。
	group.RouterGroup.POST("/seo-audit", builtin.CasbinMiddlewareForPath("/api/seo/audit"),
		pageview.HTMLFragment, NewSeoAuditHandle(svc.RunSEOAudit).SeoAudit)
}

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

// Setup 挂载 publication 的 HTTP 入口。
func (m *PublicationModule) Setup(p *platform.Platform) {
	SetupPublicationRoutes(p.API, m.Service)
}
