package contenthttp

import (
	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) ArticleHistory(c *web.Ctx) (any, error) {
	q, err := binding.Query[contentdto.ArticleHistoryQuery](c)
	if err != nil {
		return nil, err
	}
	return h.service.ArticleHistory(c.Context(), q)
}
