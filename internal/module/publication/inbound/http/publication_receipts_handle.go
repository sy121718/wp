package pubhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	pubcontract "go_wp/internal/module/publication/contract"
	pubenums "go_wp/internal/module/publication/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

func PublicationPendingReceipts(svc pubcontract.PublicationService) gin.HandlerFunc {
	return func(c *gin.Context) {
		list, err := svc.ListPendingReceipts(c.Request.Context())
		if err != nil {
			logger.Scene("publication").With("path", c.Request.URL.Path).Error(err, "待处理回执查询失败")
			pageview.FailStatus(c, http.StatusInternalServerError, "publication", facing.New(pubenums.ErrInternal))
			return
		}
		response.Success(c, gin.H{"items": list, "total": len(list)})
	}
}
