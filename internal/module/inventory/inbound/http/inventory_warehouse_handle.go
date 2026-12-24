package inventoryhttp

import (
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"

	"net/http"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/web"
)

// InventoryWarehousesPage 渲染仓库管理页。
func (h *Handle) InventoryWarehousesPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	query, qerr := binding.Query[inventorydto.ProjectPageQuery](c)
	if qerr != nil {
		return nil, qerr
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, err
	}
	return c.Respond(&inventorydto.WarehousesPageResp{
		Projects:        utils.AnySlice(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		WarehouseTypes:  warehouseTypeOptions(),

		ListQuery: binding.ListQuery(c, inventoryWarehouseBackKeys...),
	}, nil)
}

// warehouseFormPage 取工程上下文，供仓库新建 / 编辑页共用。
func (h *Handle) warehouseFormPage(c *web.Ctx) (*inventorydto.WarehouseFormPageResp, string, string, error) {
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		return nil, "", "", err
	}
	query, qerr := binding.Query[inventorydto.ProjectPageQuery](c)
	if qerr != nil {
		return nil, "", "", qerr
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	return &inventorydto.WarehouseFormPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		WarehouseTypes:  warehouseTypeOptions(),
		ListQuery:       binding.ListQuery(c, inventoryWarehouseBackKeys...),
	}, selected, strings.TrimSpace(query.ID), nil
}

// InventoryWarehouseNewPage 渲染仓库新建抽屉片段。
func (h *Handle) InventoryWarehouseNewPage(c *web.Ctx) (web.Result, error) {
	d, _, _, err := h.warehouseFormPage(c)
	return c.Respond(d, err)
}

// InventoryWarehouseEditPage 渲染仓库编辑抽屉片段：仓库事实由 service 读取。
func (h *Handle) InventoryWarehouseEditPage(c *web.Ctx) (web.Result, error) {
	d, selected, id, err := h.warehouseFormPage(c)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	wh, err := h.svc.GetWarehouse(c.Request().Context(), &inventorydto.GetWarehouseReq{
		ID: id, ProjectID: selected,
	})
	if err != nil {
		return nil, err
	}
	d.IsEdit = true
	d.HasRow = true
	d.Row = warehouseRow(wh)
	d.SelectedProject = wh.ProjectID
	return c.Respond(d, nil)
}

func (h *Handle) InventoryWarehouseCreate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.WarehouseFormReq](c)
	if err != nil {
		return nil, err
	}

	_, err = h.svc.CreateWarehouse(c.Request().Context(), form.CreateReq())
	return web.Done(err)
}

func (h *Handle) InventoryWarehouseUpdate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.WarehouseFormReq](c)
	if err != nil {
		return nil, err
	}

	_, err = h.svc.UpdateWarehouse(c.Request().Context(), form.UpdateReq())
	return web.Done(err)
}

func (h *Handle) InventoryWarehouseDefault(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.WarehouseDefaultFormReq](c)
	if err != nil {
		return nil, err
	}

	yes := true
	req := &inventorydto.UpdateWarehouseReq{ProjectID: form.ProjectID, ID: form.ID, IsDefault: &yes}
	_, err = h.svc.UpdateWarehouse(c.Request().Context(), req)
	return web.Done(err)
}

func (h *Handle) InventoryWarehouseDelete(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.WarehouseDeleteFormReq](c)
	if err != nil {
		return nil, err
	}

	return web.Done(h.svc.DeleteWarehouse(c.Request().Context(),
		&inventorydto.DeleteWarehouseReq{ID: form.ID, ProjectID: form.ProjectID}))
}

func (h *Handle) InventoryWarehousesBulkDelete(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.WarehouseBulkFormReq](c)
	if err != nil {
		return nil, err
	}

	req, err := form.BulkDeleteRequest()
	if err != nil {
		return nil, err
	}
	return web.Done(h.svc.BulkDeleteWarehouses(c.Request().Context(), req))
}

func (h *Handle) listWarehouses(c *web.Ctx, projectID string) (out []inventorydto.WarehouseRowResp, err error) {
	ctx := c.Request().Context()
	out = []inventorydto.WarehouseRowResp{}
	if projectID == "" {
		return out, nil
	}
	rows, err := h.svc.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	for _, w := range rows {
		out = append(out, warehouseRow(w))
	}
	return out, nil
}

func warehouseRow(w *inventorydto.WarehouseResp) inventorydto.WarehouseRowResp {
	return inventorydto.WarehouseRowResp{
		ID: w.ID, Code: w.Code, Name: w.Name, Type: w.Type, Status: w.Status,
		IsDefault:      w.IsDefault,
		Sort:           w.Sort,
		DeductPriority: w.DeductPriority, Sellable: w.Sellable,
		ThirdParty: w.ThirdParty,
	}
}

// warehouseTypeOptions 只交值与顺序；标签由模板按请求语言取词。
func warehouseTypeOptions() []inventorydto.WarehouseTypeOptionResp {
	return []inventorydto.WarehouseTypeOptionResp{
		{Value: inventoryenums.WarehouseTypeSelf},
		{Value: inventoryenums.WarehouseTypeThirdParty},
		{Value: inventoryenums.WarehouseTypeVirtual},
	}
}
