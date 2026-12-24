package inventoryhttp

import (
	"context"
	"net/http"

	builtin "go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

func (h *Handle) InventoryStockChange(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.StockChangeFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.ChangeStock(c.Request().Context(), form.ChangeReq(builtin.CurrentUserIDText(c), builtin.OperatorName(c))); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) InventoryExternalSKUUpdate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.ExternalSKUFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.BindExternalSKU(c.Request().Context(), form.BindReq()); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) InventoryStockTrackingUpdate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.StockTrackingFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateStockTracking(c.Request().Context(), form.TrackingReq()); err != nil {
		return nil, err
	}
	return web.Success(), nil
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

func (h *Handle) StockAlert(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[inventorydto.StockAlertQueryReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.StockAlert(c.Request().Context(), query.ProjectID)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OK(res), nil
}
