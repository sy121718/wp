package pubhttp

import (
	"net/http"

	pubcontract "go_wp/internal/module/publication/contract"
	pubenums "go_wp/internal/module/publication/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

func PublicationPendingReceipts(svc pubcontract.PublicationService) func(c *web.Ctx) (any, error) {
	return func(c *web.Ctx) (any, error) {
		ctx := c.Request().Context()

		list, err := svc.ListPendingReceipts(ctx)
		if err != nil {
			logger.Scene("publication").With("path", c.Request().URL.Path).Error(err, "待处理回执查询失败")
			return nil, facing.WithStatus(facing.New(pubenums.ErrInternal), http.StatusInternalServerError)
		}

		return map[string]any{"items": list, "total": len(list)}, nil
	}
}
