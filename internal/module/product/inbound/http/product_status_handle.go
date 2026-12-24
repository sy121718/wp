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

	ctx := c.Request().Context()
	err = h.svc.UpdateStatus(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// BulkProductStatus 是批量上架 / 下架 / 归档。
func (h *ProductHandle) BulkProductStatus(c *web.Ctx) error {
	req, err := binding.Form[productdto.BulkProductStatusReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	ctx := c.Request().Context()
	_, err = h.svc.BulkUpdateStatus(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// BulkProductCategory 是批量改分类。
func (h *ProductHandle) BulkProductCategory(c *web.Ctx) error {
	req, err := binding.Form[productdto.BulkProductCategoryReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	ctx := c.Request().Context()
	_, err = h.svc.BulkUpdateCategory(ctx, req)
	if err != nil {
		return err
	}

	return nil
}
