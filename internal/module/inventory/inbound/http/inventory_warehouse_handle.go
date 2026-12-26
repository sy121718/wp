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
func (h *Handle) InventoryWarehousesPage(c *web.Ctx) (any, error) {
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
	resp := &inventorydto.WarehousesPageResp{
		Projects:        utils.AnySlice(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		WarehouseTypes:  warehouseTypeOptions(),

		ListQuery: binding.ListQuery(c, inventoryWarehouseBackKeys...),
	}
	return resp, nil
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
func (h *Handle) InventoryWarehouseNewPage(c *web.Ctx) (any, error) {
	d, _, _, err := h.warehouseFormPage(c)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// InventoryWarehouseEditPage 渲染仓库编辑抽屉片段：仓库事实由 service 读取。
func (h *Handle) InventoryWarehouseEditPage(c *web.Ctx) (any, error) {
	d, selected, id, err := h.warehouseFormPage(c)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	wh, err := h.svc.GetWarehouse(ctx, &inventorydto.GetWarehouseReq{
		ID: id, ProjectID: selected,
	})
	if err != nil {
		return nil, err
	}
	d.IsEdit = true
	d.HasRow = true
	d.Row = warehouseRow(wh)
	d.SelectedProject = wh.ProjectID
	return d, nil
}

func (h *Handle) InventoryWarehouseCreate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.WarehouseFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	_, err = h.svc.CreateWarehouse(ctx, form.CreateReq())
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryWarehouseUpdate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.WarehouseFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	_, err = h.svc.UpdateWarehouse(ctx, form.UpdateReq())
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryWarehouseDefault(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.WarehouseDefaultFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	yes := true
	req := &inventorydto.UpdateWarehouseReq{ProjectID: form.ProjectID, ID: form.ID, IsDefault: &yes}
	_, err = h.svc.UpdateWarehouse(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryWarehouseDelete(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.WarehouseDeleteFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	err = h.svc.DeleteWarehouse(ctx, &inventorydto.DeleteWarehouseReq{ID: form.ID, ProjectID: form.ProjectID})
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryWarehousesBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.WarehouseBulkFormReq](c)
	if err != nil {
		return err
	}

	req, err := form.BulkDeleteRequest()
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	err = h.svc.BulkDeleteWarehouses(ctx, req)
	if err != nil {
		return err
	}

	return nil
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
		CanSetDefault:  w.CanSetDefault,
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
