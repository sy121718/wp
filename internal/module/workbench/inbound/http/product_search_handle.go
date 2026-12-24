package workbenchhttp

import (
	"net/http"

	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// ProductSearch 是检查器「指定商品」绑定与模板预览切换器的商品搜索端点。
func (h *Handle) ProductSearch(c *web.Ctx) (any, error) {
	if h == nil || h.svc == nil || !h.svc.ProductsReady() {
		return nil, facing.WithStatus(facing.New(response.InternalKey), http.StatusServiceUnavailable)
	}

	req, err := binding.JSON[workbenchdto.ProductSearchReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()

	items, err := h.svc.ProductSearchItems(ctx, req.ProjectID, req.Q, req.IDs, req.Limit)
	if err != nil {
		return nil, err
	}

	return items, nil
}
