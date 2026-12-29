package pubhttp

import (
	pubenums "go_wp/internal/module/publication/enums"
	publicationservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

func PublicationPendingReceipts(svc *publicationservice.Service) func(c *web.Ctx) (any, error) {
	return func(c *web.Ctx) (any, error) {
		list, err := svc.ListPendingReceipts(c.Context())
		if err != nil {
			logger.Scene("publication").With("path", c.Request().URL.Path).Error(err, "待处理回执查询失败")
			return nil, pubenums.Err(pubenums.ErrInternal)
		}

		return map[string]any{"items": list, "total": len(list)}, nil
	}
}
