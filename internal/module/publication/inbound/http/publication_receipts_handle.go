package pubhttp

import (
	pubcontract "go_wp/internal/module/publication/contract"
	pubenums "go_wp/internal/module/publication/enums"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

func PublicationPendingReceipts(svc pubcontract.PublicationService) func(c *web.Ctx) (any, error) {
	return func(c *web.Ctx) (any, error) {
		list, err := svc.ListPendingReceipts(c.Context())
		if err != nil {
			logger.Scene("publication").With("path", c.Request().URL.Path).Error(err, "待处理回执查询失败")
			return nil, pubenums.Err(pubenums.ErrInternal)
		}

		return map[string]any{"items": list, "total": len(list)}, nil
	}
}
