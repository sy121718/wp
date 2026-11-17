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
	"go_wp/pkg/response"
)

// InventoryWarehousesPageTemplate 是仓库管理页模板。
const InventoryWarehousesPageTemplate = "admin/inventory/inventory_warehouses.html"

// WarehousesPageResp 是仓库管理页的渲染数据。
type WarehousesPageResp struct {
	Title           string
	Menu            string
	Projects        []any
	SelectedProject string

	Warehouses          []WarehouseRowResp
	WarehouseTypes      []WarehouseTypeOptionResp
	WarehouseCreateForm *WarehouseFormResp

	ListQuery string
}

// WarehouseTypeOptionResp 是仓库类型下拉项。
type WarehouseTypeOptionResp struct {
	Value string
	Label string
}

// WarehouseFormResp 是仓库表单的渲染数据。
type WarehouseFormResp struct {
	IsEdit          bool
	Row             *WarehouseRowResp
	SelectedProject string
	WarehouseTypes  []WarehouseTypeOptionResp
}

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
		response.ParamError(c)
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
	pageview.RenderPage(c, InventoryWarehousesPageTemplate, &WarehousesPageResp{
		Menu:                "inventory-warehouses",
		Projects:            toAnySlice(projects),
		SelectedProject:     selected,
		Warehouses:          warehouses,
		WarehouseTypes:      warehouseTypeOptions(),
		WarehouseCreateForm: warehouseFormData(c, selected, false, nil),

		ListQuery: binding.ListQuery(c, inventoryWarehouseBackKeys...),
	})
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

func (h *inventoryPageHandle) listWarehouses(c *gin.Context, projectID string) (out []WarehouseRowResp, err error) {
	ctx := c.Request.Context()
	out = []WarehouseRowResp{}
	if projectID == "" {
		return out, nil
	}
	rows, err := h.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	for _, w := range rows {
		item := WarehouseRowResp{
			ID: w.ID, Code: w.Code, Name: w.Name, Type: w.Type, Status: w.Status,
			IsDefault:      w.IsDefault,
			Sort:           w.Sort,
			DeductPriority: w.DeductPriority,
			ThirdParty:     w.ThirdParty,
		}
		out = append(out, item)
	}
	return out, nil
}

// warehouseTypeOptions 只交值与顺序；标签由模板按请求语言取词。
func warehouseTypeOptions() []WarehouseTypeOptionResp {
	return []WarehouseTypeOptionResp{
		{Value: inventoryenums.WarehouseTypeSelf},
		{Value: inventoryenums.WarehouseTypeThirdParty},
		{Value: inventoryenums.WarehouseTypeVirtual},
	}
}

func warehouseFormData(c *gin.Context, projectID string, edit bool, row *WarehouseRowResp) *WarehouseFormResp {
	return &WarehouseFormResp{
		IsEdit: edit, Row: row, SelectedProject: projectID,
		WarehouseTypes: warehouseTypeOptions(),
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

// WarehouseRowResp 是仓库行的渲染数据。
type WarehouseRowResp struct {
	ID        string
	Code      string
	Name      string
	Type      string
	Status    string
	IsDefault bool
	Sort      int

	DeductPriority int

	ThirdParty *inventorydto.WarehouseThirdPartyResp
}
