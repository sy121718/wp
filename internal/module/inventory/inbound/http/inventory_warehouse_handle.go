package inventoryhttp

import (
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	bulkids "go_wp/pkg/bulkids"
)

// InventoryWarehousesPageTemplate 是仓库管理列表页模板。
const InventoryWarehousesPageTemplate = "admin/inventory/inventory_warehouses.html"

// InventoryWarehouseNewPageTemplate 是仓库新建页模板。
const InventoryWarehouseNewPageTemplate = "admin/inventory/inventory_warehouse_new.html"

// InventoryWarehouseEditPageTemplate 是仓库编辑页模板。
const InventoryWarehouseEditPageTemplate = "admin/inventory/inventory_warehouse_edit.html"

// InventoryWarehousesPage 渲染仓库管理页。
func (h *inventoryPageHandle) InventoryWarehousesPage(c *gin.Context) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	query, qerr := binding.ParseQuery[inventorydto.ProjectPageQuery](c)
	if qerr != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	selected := strings.TrimSpace(query.Project)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	pageview.RenderPage(c, InventoryWarehousesPageTemplate, &inventorydto.WarehousesPageResp{
		Projects:        toAnySlice(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		WarehouseTypes:  warehouseTypeOptions(),

		ListQuery: binding.ListQuery(c, inventoryWarehouseBackKeys...),
	})
}

// warehouseFormPage 取工程上下文，供仓库新建 / 编辑页共用。
func (h *inventoryPageHandle) warehouseFormPage(c *gin.Context) (*inventorydto.WarehouseFormPageResp, string, string) {
	projects, err := h.projects.List(c.Request.Context())
	if err != nil {
		inventoryFail(c, err)
		return nil, "", ""
	}
	query, qerr := binding.ParseQuery[inventorydto.ProjectPageQuery](c)
	if qerr != nil {
		pageview.FailParam(c, "inventory")
		return nil, "", ""
	}
	selected := strings.TrimSpace(query.Project)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	return &inventorydto.WarehouseFormPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		WarehouseTypes:  warehouseTypeOptions(),
		ListQuery:       binding.ListQuery(c, inventoryWarehouseBackKeys...),
	}, selected, strings.TrimSpace(query.ID)
}

// InventoryWarehouseNewPage 渲染仓库新建页。
func (h *inventoryPageHandle) InventoryWarehouseNewPage(c *gin.Context) {
	d, _, _ := h.warehouseFormPage(c)
	if d == nil {
		return
	}
	pageview.RenderPage(c, InventoryWarehouseNewPageTemplate, d)
}

// InventoryWarehouseEditPage 渲染仓库编辑页：仓库事实由 service 读取。
func (h *inventoryPageHandle) InventoryWarehouseEditPage(c *gin.Context) {
	d, selected, id := h.warehouseFormPage(c)
	if d == nil {
		return
	}
	if id == "" {
		pageview.FailParam(c, "inventory")
		return
	}
	wh, err := h.inventory.GetWarehouse(c.Request.Context(), &inventorydto.GetWarehouseReq{
		ID: id, ProjectID: selected,
	})
	if err != nil {
		inventoryFail(c, err)
		return
	}
	d.IsEdit = true
	d.HasRow = true
	d.Row = warehouseRow(wh)
	d.SelectedProject = wh.ProjectID
	pageview.RenderPage(c, InventoryWarehouseEditPageTemplate, d)
}

func (h *inventoryPageHandle) InventoryWarehouseCreate(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.WarehouseFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.inventory.CreateWarehouse(c.Request.Context(), form.CreateReq()); err != nil {
		h.warehouseFormFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryPageHandle) InventoryWarehouseUpdate(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.WarehouseFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.inventory.UpdateWarehouse(c.Request.Context(), form.UpdateReq()); err != nil {
		h.warehouseFormFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryPageHandle) InventoryWarehouseDefault(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.WarehouseDefaultFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	yes := true
	req := &inventorydto.UpdateWarehouseReq{ID: form.ID, IsDefault: &yes}
	if _, err := h.inventory.UpdateWarehouse(c.Request.Context(), req); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryPageHandle) InventoryWarehouseDelete(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.WarehouseDeleteFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if err := h.inventory.DeleteWarehouse(c.Request.Context(),
		&inventorydto.DeleteWarehouseReq{ID: form.ID, ProjectID: form.ProjectID}); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryPageHandle) InventoryWarehousesBulkDelete(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.WarehouseBulkFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	projectID := form.ProjectID

	ids, berr := bulkids.Normalize(form.IDs)
	if berr != nil {

		inventoryFailMsg(c, inventoryBulkIDsMsg(c, berr))
		return
	}
	if err := h.inventory.BulkDeleteWarehouses(c.Request.Context(), &inventorydto.BulkDeleteWarehouseReq{
		IDs: ids, ProjectID: projectID,
	}); err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryPageHandle) listWarehouses(c *gin.Context, projectID string) (out []inventorydto.WarehouseRowResp, err error) {
	ctx := c.Request.Context()
	out = []inventorydto.WarehouseRowResp{}
	if projectID == "" {
		return out, nil
	}
	rows, err := h.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: projectID})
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
		DeductPriority: w.DeductPriority,
		ThirdParty:     w.ThirdParty,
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

func (h *inventoryPageHandle) warehouseFormFail(c *gin.Context, err error) {

	if !isHXRequest(c) {
		inventoryFail(c, err)
		return
	}

	inventoryFail(c, err)
}

func toAnySlice[T any](in []T) []any {
	out := make([]any, 0, len(in))
	for i := range in {
		out = append(out, in[i])
	}
	return out
}
