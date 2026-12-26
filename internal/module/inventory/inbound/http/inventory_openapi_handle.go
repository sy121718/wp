package inventoryhttp

import (
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type inventoryOpenAPIHandle struct{ svc *inventoryservice.Service }

func (h *inventoryOpenAPIHandle) WarehouseCatalog(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.WarehouseQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.WarehouseCatalog(c.Request().Context(), q)
}

func (h *inventoryOpenAPIHandle) StockCatalog(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.StockQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.StockCatalog(c.Request().Context(), q)
}

func (h *inventoryOpenAPIHandle) StockAlert(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.WarehouseQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.StockAlert(c.Request().Context(), q.ProjectID)
}

func (h *inventoryOpenAPIHandle) CreateSelfWarehouse(c *web.Ctx) (any, error) {
	q, err := binding.JSON[inventorydto.WarehouseCreate](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.CreateSelfWarehouse(c.Request().Context(), q, mw.IsDryRun(c))
}

func (h *inventoryOpenAPIHandle) RenameWarehouse(c *web.Ctx) (any, error) {
	q, err := binding.JSON[inventorydto.WarehouseRename](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.RenameWarehouse(c.Request().Context(), q, mw.IsDryRun(c))
}

func (h *inventoryOpenAPIHandle) RequestTransfer(c *web.Ctx) (any, error) {
	q, err := binding.JSON[inventorydto.TransferRequest](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.RequestTransfer(c.Request().Context(), q, mw.IsDryRun(c))
}
