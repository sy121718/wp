package producthttp

import (
	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// ProductStatusUpdate 是列表行内快捷上架 / 下架 / 归档。
func (h *ProductHandle) ProductStatusUpdate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.ProductStatusReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if err := h.svc.UpdateStatus(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkProductStatus 是批量上架 / 下架 / 归档。
func (h *ProductHandle) BulkProductStatus(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.BulkProductStatusReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if _, err := h.svc.BulkUpdateStatus(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkProductCategory 是批量改分类。
func (h *ProductHandle) BulkProductCategory(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.BulkProductCategoryReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if _, err := h.svc.BulkUpdateCategory(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
