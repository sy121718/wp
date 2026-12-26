package inventoryhttp

import (
	"context"

	builtin "go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) InventoryStockChange(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.StockChangeFormReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.ChangeStock(c.Context(), form.ChangeReq(builtin.CurrentUserIDText(c), builtin.OperatorName(c)))
	return err
}

func (h *Handle) InventoryExternalSKUUpdate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ExternalSKUFormReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.BindExternalSKU(c.Context(), form.BindReq())
	return err
}

func (h *Handle) InventoryStockTrackingUpdate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.StockTrackingFormReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.UpdateStockTracking(c.Context(), form.TrackingReq())
	return err
}

func (h *Handle) loadVariantOptions(ctx context.Context, projectID string) (out []inventorydto.VariantOptionResp, err error) {
	out = []inventorydto.VariantOptionResp{}
	if projectID == "" || h.variantOptions == nil {
		return out, nil
	}
	options, err := h.variantOptions(ctx, projectID)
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

func (h *Handle) StockAlert(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.StockAlertQueryReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.StockAlert(c.Context(), query.ProjectID)
}
