package producthttp

import (
	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// ProductStatusUpdate 是列表行内快捷上架 / 下架 / 归档。
func (h *ProductHandle) ProductStatusUpdate(c *web.Ctx) error {
	req, err := binding.Form[productdto.ProductStatusReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	return h.svc.UpdateStatus(c.Context(), req)
}

// BulkProductStatus 是批量上架 / 下架 / 归档。
func (h *ProductHandle) BulkProductStatus(c *web.Ctx) error {
	req, err := binding.Form[productdto.BulkProductStatusReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	_, err = h.svc.BulkUpdateStatus(c.Context(), req)
	return err
}

// BulkProductCategory 是批量改分类。
func (h *ProductHandle) BulkProductCategory(c *web.Ctx) error {
	req, err := binding.Form[productdto.BulkProductCategoryReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	_, err = h.svc.BulkUpdateCategory(c.Context(), req)
	return err
}
