package inventoryhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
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
func (h *skuCatalogHandle) skuCatalogProjects(c *gin.Context, projectID string) (
	[]projectcontract.ProjectResp, string, error) {
	list, err := h.projects.List(c.Request.Context())
	if err != nil {
		return nil, "", err
	}
	return list, projectcontract.PickSelected(projectID, list), nil
}

// InventorySKUCatalogPage 渲染 SKU 目录页。
func (h *skuCatalogHandle) InventorySKUCatalogPage(c *gin.Context) {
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
	res, serr := h.svc.ListSKUs(c.Request.Context(), q)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, serr)
		return
	}
	pageview.RenderPage(c, InventorySKUCatalogPageTemplate, gin.H{
		"Projects": list, "SelectedProject": selected, "Result": res, "Keyword": q.Keyword,
	})
}

// InventorySKUCatalogNewTemplate 是新建 SKU 抽屉。
const InventorySKUCatalogNewTemplate = "admin/inventory/inventory_sku_catalog_new.html"

// SKUCatalogNew 渲染新建 SKU 抽屉。
func (h *skuCatalogHandle) SKUCatalogNew(c *gin.Context) {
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
	pageview.RenderFragment(c, InventorySKUCatalogNewTemplate, gin.H{"Projects": list, "SelectedProject": selected})
}

// SKUCatalogCreate 建 SKU 主档（抽屉）。
func (h *skuCatalogHandle) SKUCatalogCreate(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.CreateSKUReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	if _, serr := h.svc.CreateSKU(c.Request.Context(), form); serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.Success(c)
}

// InventoryAlertsPage 渲染库存预警三 Tab 清单页。
func (h *skuCatalogHandle) InventoryAlertsPage(c *gin.Context) {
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
	alerts, aerr := h.svc.StockAlerts(c.Request.Context(), selected)
	if aerr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, aerr)
		return
	}
	out := make([]*inventorydto.StockAlertRow, 0)
	low := make([]*inventorydto.StockAlertRow, 0)
	over := make([]*inventorydto.StockAlertRow, 0)
	for _, a := range alerts {
		switch a.Level {
		case "out":
			out = append(out, a)
		case "low":
			low = append(low, a)
		case "over":
			over = append(over, a)
		}
	}
	pageview.RenderPage(c, InventoryAlertsPageTemplate, gin.H{
		"Projects": list, "SelectedProject": selected,
		"OutOfStock": out, "Low": low, "Over": over,
	})
}

// InventorySettingsPage 渲染仓库设置页。
func (h *skuCatalogHandle) InventorySettingsPage(c *gin.Context) {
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
	settings, serr := h.svc.GetInventorySettings(c.Request.Context(), selected)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, inventoryErrScene, serr)
		return
	}
	pageview.RenderPage(c, InventorySettingsPageTemplate, gin.H{
		"Projects": list, "SelectedProject": selected, "Settings": settings,
	})
}

// InventorySettingsSave 保存仓库设置。
func (h *skuCatalogHandle) InventorySettingsSave(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.InventorySettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	req := form.ToReq()
	if serr := h.svc.SaveInventorySettings(c.Request.Context(), strings.TrimSpace(form.ProjectID),
		toServiceSettings(req), operatorIDStr(c), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, inventoryErrScene, serr)
		return
	}
	pageview.Success(c)
}

func operatorIDStr(c *gin.Context) string {
	return strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
}

func toServiceSettings(r *inventorydto.InventorySettingsReq) *inventorycontract.InventorySettings {
	return &inventorycontract.InventorySettings{
		AlertEnabled: r.AlertEnabled, DefaultLeadDays: r.DefaultLeadDays,
		DefaultSafetyDays: r.DefaultSafetyDays, ReplenishCycleDays: r.ReplenishCycleDays,
		OverstockDays: r.OverstockDays, RequireShipVoucher: r.RequireShipVoucher,
		RequireTransferVoucher: r.RequireTransferVoucher, RequireReturnVoucher: r.RequireReturnVoucher,
		RequireRevalVoucher: r.RequireRevalVoucher,
	}
}

// inventoryContractSvc 是 SKU 目录 / 预警 / 设置页需要的能力。
type inventoryContractSvc interface {
	ListSKUs(ctx context.Context, req *inventorydto.ListSKUReq) (*inventorydto.SKUPageResp, error)
	CreateSKU(ctx context.Context, req *inventorydto.CreateSKUReq) (*inventorydto.SKUResp, error)
	StockAlerts(ctx context.Context, projectID string) ([]*inventorydto.StockAlertRow, error)
	GetInventorySettings(ctx context.Context, projectID string) (*inventorycontract.InventorySettings, error)
	SaveInventorySettings(ctx context.Context, projectID string, in *inventorycontract.InventorySettings, operatorID, operatorName string) error
}
