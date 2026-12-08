package inventoryhttp

import (
	"context"
	builtin "go_wp/internal/middleware/builtin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"net/http"

	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/web"
)

func (h *Handle) InventoryStockChange(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.StockChangeFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	stockRespond(c, func() error {
		if err := form.Validate(); err != nil {
			return err
		}
		_, err := h.svc.ChangeStock(c.Request().Context(), form.ChangeReq(mw.GetUsername(c), builtin.OperatorName(c)))
		return err
	})
}

func (h *Handle) InventoryExternalSKUUpdate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ExternalSKUFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.svc.BindExternalSKU(c.Request().Context(), form.BindReq()); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *Handle) InventoryStockTrackingUpdate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.StockTrackingFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	stockRespond(c, func() error {
		if err := form.Validate(); err != nil {
			return err
		}
		_, err := h.svc.UpdateStockTracking(c.Request().Context(), form.TrackingReq())
		return err
	})
}

func (h *Handle) variantOptions(ctx context.Context, projectID string) (out []inventorydto.VariantOptionResp, err error) {
	out = []inventorydto.VariantOptionResp{}
	if projectID == "" || h.products == nil {
		return out, nil
	}
	options, err := h.products.ListAllVariantOptions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, o := range options {
		out = append(out, inventorydto.VariantOptionResp{
			VariantID: o.VariantID, ProductID: o.ProductID, SKUCode: o.SKUCode,
			Label: o.ProductName + " · " + o.SKUCode,
		})
	}
	return out, nil
}

func skuOfVariant(options []inventorydto.VariantOptionResp, variantID string) string {
	for _, o := range options {
		if o.VariantID == variantID {
			return o.SKUCode
		}
	}
	return ""
}

// stockRespond 是库存写端点的公共出口：失败交共享失败出口，成功给统一提示。
func stockRespond(c *web.Ctx, run func() error) {
	if err := run(); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *Handle) StockAlert(c *web.Ctx) {
	query, err := binding.ParseQuery[inventorydto.StockAlertQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.StockAlert(c.Request().Context(), query.ProjectID)
	if err != nil {
		pageview.FailStatus(c, 400, "inventory", err)
		return
	}
	response.Success(c, res)
}
