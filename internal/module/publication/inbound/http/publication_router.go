package pubhttp

import (
	"net/http"

	pubcontract "go_wp/internal/module/publication/contract"
	pubenums "go_wp/internal/module/publication/enums"
	pubservice "go_wp/internal/module/publication/service"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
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
