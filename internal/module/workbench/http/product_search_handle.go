package workbenchhttp

import (
	productcontract "go_wp/internal/module/product/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// ProductSearch 是检查器「指定商品」绑定与模板预览切换器的商品搜索端点。
func (h *Handle) ProductSearch(c *web.Ctx) (any, error) {
	if h == nil || h.svc == nil || !h.svc.ProductsReady() {
		return nil, response.ErrUnavailable
	}

	req, err := binding.JSON[workbenchdto.ProductSearchReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ProductSearchItems(c.Context(), req.ProjectID, req.Q, req.IDs, req.Limit)
}

// PreviewCatalog 只交付工作台商品预览所需的目录数据。
func (h *Handle) PreviewCatalog(c *web.Ctx) (any, error) {
	req, err := binding.Query[productcontract.PreviewCatalogReq](c)
	if err != nil {
		return nil, err
	}
	if h.catalog == nil {
		return nil, response.ErrUnavailable
	}
	return h.catalog.PreviewCatalog(c.Context(), req)
}
