package inventoryhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// InventorySKUCatalogPageTemplate 是 SKU 目录页。
const InventorySKUCatalogPageTemplate = "admin/inventory/inventory_sku_catalog.html"

const InventoryAlertsPageTemplate = "admin/inventory/inventory_alerts.html"

// InventorySettingsPageTemplate 是仓库设置页。
const InventorySettingsPageTemplate = "admin/inventory/inventory_settings.html"

type skuCatalogHandle struct {
	svc      inventoryContractSvc
	projects projectcontract.ProjectLister
}

// skuCatalogProjects 取工程上下文。
func (h *skuCatalogHandle) skuCatalogProjects(c *web.Ctx, projectID string) (
	[]projectcontract.ProjectResp, string, error) {
	list, err := h.projects.List(c.Request().Context())
	if err != nil {
		return nil, "", err
	}
	return list, projectcontract.PickSelected(projectID, list), nil
}

// InventorySKUCatalogPage 渲染 SKU 目录页。
func (h *skuCatalogHandle) InventorySKUCatalogPage(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.ListSKUReq](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	list, selected, perr := h.skuCatalogProjects(c, q.ProjectID)
	if perr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, perr)
		return
	}
	q.ProjectID = selected
	res, serr := h.svc.ListSKUs(c.Request().Context(), q)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, serr)
		return
	}
	pageview.RenderPage(c, InventorySKUCatalogPageTemplate, &inventorydto.SKUCatalogPageResp{
		Projects: list, SelectedProject: selected, Result: res, Keyword: q.Keyword,
	})
}

// InventoryCostRevalFormTemplate 是成本重估抽屉。
const InventoryCostRevalFormTemplate = "admin/inventory/drawers/inventory_cost_reval_form.html"

// CostRevalForm 渲染成本重估抽屉。
func (h *skuCatalogHandle) CostRevalForm(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.CostRevalQuery](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	pageview.RenderFragment(c, InventoryCostRevalFormTemplate, &inventorydto.CostRevalFormResp{
		SelectedProject: q.ProjectID, WarehouseID: q.WarehouseID, SKUCode: q.SKUCode,
	})
}

// CostRevalSubmit 提交成本重估单。
func (h *skuCatalogHandle) CostRevalSubmit(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.CostRevalForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	if _, serr := h.svc.RevalueCost(c.Request().Context(), &inventorycontract.CostRevaluationReq{
		ProjectID: form.ProjectID, WarehouseID: form.WarehouseID, SKUCode: form.SKUCode,
		AfterCost: form.AfterCost, Reason: form.Reason, AttachmentIDs: form.AttachmentIDs,
		OperatorID: operatorIDStr(c), OperatorName: builtin.OperatorName(c),
	}); serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.Success(c)
}

// InventorySKUCatalogNewTemplate 是新建 SKU 抽屉。
const InventorySKUCatalogNewTemplate = "admin/inventory/drawers/inventory_sku_catalog_new.html"

// InventorySKUCatalogEditTemplate 是 SKU 编辑抽屉（主档 + 预警覆盖）。
const InventorySKUCatalogEditTemplate = "admin/inventory/drawers/inventory_sku_catalog_edit.html"

// SKUCatalogNew 渲染新建 SKU 抽屉。
func (h *skuCatalogHandle) SKUCatalogNew(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.ListSKUReq](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	list, selected, perr := h.skuCatalogProjects(c, q.ProjectID)
	if perr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, perr)
		return
	}
	pageview.RenderFragment(c, InventorySKUCatalogNewTemplate, &inventorydto.ProjectScopedPageResp{
		Projects: list, SelectedProject: selected,
	})
}

// SKUCatalogCreate 建 SKU 主档（抽屉）。
func (h *skuCatalogHandle) SKUCatalogCreate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.CreateSKUReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	if _, serr := h.svc.CreateSKU(c.Request().Context(), form); serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.Success(c)
}

// SKUCatalogEdit 渲染 SKU 编辑抽屉（含预警覆盖字段）。
func (h *skuCatalogHandle) SKUCatalogEdit(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.GetSKUQuery](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	list, selected, perr := h.skuCatalogProjects(c, q.ProjectID)
	if perr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, perr)
		return
	}
	row, serr := h.svc.GetSKU(c.Request().Context(), selected, q.SKUCode)
	if serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.RenderFragment(c, InventorySKUCatalogEditTemplate, &inventorydto.SKUCatalogEditPageResp{
		Projects: list, SelectedProject: selected, Row: row,
	})
}

// SKUCatalogUpdate 改 SKU 主档（含预警覆盖）。
func (h *skuCatalogHandle) SKUCatalogUpdate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.UpdateSKUReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	if _, serr := h.svc.UpdateSKU(c.Request().Context(), form); serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.Success(c)
}

// SKUCatalogBulkDelete 批量删除未被引用的 SKU 主档。
func (h *skuCatalogHandle) SKUCatalogBulkDelete(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.BulkDeleteSKUReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	if _, _, serr := h.svc.BulkDeleteSKUs(c.Request().Context(), form); serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.Success(c)
}

// InventoryAlertsPage 渲染库存预警三 Tab 清单页。
func (h *skuCatalogHandle) InventoryAlertsPage(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.ListSKUReq](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	list, selected, perr := h.skuCatalogProjects(c, q.ProjectID)
	if perr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, perr)
		return
	}
	pageview.RenderPage(c, InventoryAlertsPageTemplate, h.alertsData(c, list, selected))
}

// alertsData 取三类预警分组（数据聚合在 service，控制器只组装视图事实）。
func (h *skuCatalogHandle) alertsData(c *web.Ctx, list []projectcontract.ProjectResp, selected string) *inventorydto.InventoryAlertsPageResp {
	out, low, over, err := h.svc.AlertsByLevel(c.Request().Context(), selected)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, err)
	}
	return &inventorydto.InventoryAlertsPageResp{
		Projects: list, SelectedProject: selected, OutOfStock: out, Low: low, Over: over,
	}
}

// InventorySettingsPage 渲染仓库设置页。
func (h *skuCatalogHandle) InventorySettingsPage(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.ListSKUReq](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	list, selected, perr := h.skuCatalogProjects(c, q.ProjectID)
	if perr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, perr)
		return
	}
	settings, serr := h.svc.GetInventorySettings(c.Request().Context(), selected)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, serr)
		return
	}
	pageview.RenderPage(c, InventorySettingsPageTemplate, &inventorydto.InventorySettingsPageResp{
		Projects: list, SelectedProject: selected, Settings: settings,
		Preview: inventorydto.BuildSettingsPreview(settings.DefaultLeadDays, settings.DefaultSafetyDays, settings.ReplenishCycleDays),
	})
}

// InventorySettingsSave 保存仓库设置。
func (h *skuCatalogHandle) InventorySettingsSave(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.InventorySettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	req := form.ToReq()
	if serr := h.svc.SaveInventorySettings(c.Request().Context(), strings.TrimSpace(form.ProjectID),
		toServiceSettings(req), operatorIDStr(c), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.Success(c)
}

func operatorIDStr(c *web.Ctx) string {
	return strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
}

func toServiceSettings(r *inventorydto.InventorySettingsReq) *inventorycontract.InventorySettings {
	return &inventorycontract.InventorySettings{
		AlertEnabled: r.AlertEnabled, DefaultLeadDays: r.DefaultLeadDays,
		DefaultSafetyDays: r.DefaultSafetyDays, ReplenishCycleDays: r.ReplenishCycleDays,
		OverstockDays:  r.OverstockDays,
		StatWindowDays: r.StatWindowDays, MinHistoryDays: r.MinHistoryDays,
		InTransitIncluded: r.InTransitIncluded, FallbackThreshold: r.FallbackThreshold,
		RequireShipVoucher:     r.RequireShipVoucher,
		RequireTransferVoucher: r.RequireTransferVoucher, RequireReturnVoucher: r.RequireReturnVoucher,
		RequireRevalVoucher: r.RequireRevalVoucher,
	}
}

// inventoryContractSvc 是 SKU 目录 / 预警 / 设置页需要的能力。
type inventoryContractSvc interface {
	ListSKUs(ctx context.Context, req *inventorydto.ListSKUReq) (*inventorydto.SKUPageResp, error)
	GetSKU(ctx context.Context, projectID, skuCode string) (*inventorydto.SKUResp, error)
	CreateSKU(ctx context.Context, req *inventorydto.CreateSKUReq) (*inventorydto.SKUResp, error)
	UpdateSKU(ctx context.Context, req *inventorydto.UpdateSKUReq) (*inventorydto.SKUResp, error)
	BulkDeleteSKUs(ctx context.Context, req *inventorydto.BulkDeleteSKUReq) (deleted, skipped int, err error)
	StockAlerts(ctx context.Context, projectID string) ([]*inventorydto.StockAlertRow, error)
	AlertsByLevel(ctx context.Context, projectID string) (out, low, over []*inventorydto.StockAlertRow, err error)
	GetInventorySettings(ctx context.Context, projectID string) (*inventorycontract.InventorySettings, error)
	SaveInventorySettings(ctx context.Context, projectID string, in *inventorycontract.InventorySettings, operatorID, operatorName string) error
	RevalueCost(ctx context.Context, req *inventorycontract.CostRevaluationReq) (string, error)
}
