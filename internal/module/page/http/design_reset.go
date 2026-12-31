package pagehttp

import (
	pagedto "go_wp/internal/module/page/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) DesignReset(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.DesignResetReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.DesignReset(c.Context(), req)
}
