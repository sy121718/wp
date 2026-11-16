package pubhttp

import (
	"net/http"

	pubcontract "go_wp/internal/module/publication/contract"
	pubenums "go_wp/internal/module/publication/enums"
	pubmodel "go_wp/internal/module/publication/model"
	pubservice "go_wp/internal/module/publication/service"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"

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

// init 登记本模块的构造配方：容器第一次取用发布能力时才真正构造。
func init() {
	wiring.Register[pubcontract.PublicationService](pubcontract.CapPublicationService, SetupPublicationRoutes)
}

// SetupPublicationRoutes 是发布模块唯一入口：取依赖、构造服务、挂路由、交出能力。
//
// SEO 审计入口在这个函数内部登记，装配层不必知道。
func SetupPublicationRoutes(caps *wiring.Caps) pubcontract.PublicationService {
	db := wiring.DB(caps)
	svc := pubservice.NewService(pubmodel.NewPublicationModel(db))
	g := wiring.AuthorizedAPI(caps).Group("/publication", builtin.SessionAuthMiddleware())

	g.GET("/receipts/pending", PublicationPendingReceipts(svc))

	// 真实入口是 POST /api/publication/seo-audit，鉴权按复用的 /api/seo/audit 策略对象校验。
	g.RouterGroup.POST("/seo-audit", builtin.CasbinMiddlewareForPath("/api/seo/audit"),
		pageview.HTMLFragment, NewSeoAuditHandle(svc.RunSEOAudit).SeoAudit)
	caps.Provide(pubcontract.CapPublicationService, svc)
	return svc
}
