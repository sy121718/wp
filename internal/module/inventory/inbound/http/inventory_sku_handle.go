package inventoryhttp

import (
	"context"
	"strconv"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

// InventorySKUCatalogPageTemplate 是 SKU 目录页。

type skuCatalogHandle struct {
	svc      inventoryContractSvc
	projects projectcontract.ProjectLister
}

// skuCatalogProjects 取工程上下文。
func (h *skuCatalogHandle) skuCatalogProjects(c *web.Ctx, projectID string) (
	[]projectcontract.ProjectResp, string, error) {
	list, err := h.projects.List(c.Context())
	if err != nil {
		return nil, "", err
	}
	return list, projectcontract.PickSelected(projectID, list), nil
}

// CostRevalForm 渲染成本重估抽屉。
func (h *skuCatalogHandle) CostRevalForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.CostRevalQuery](c)
	if err != nil {
		return nil, err
	}
	return &inventorydto.CostRevalFormResp{
		SelectedProject: q.ProjectID, WarehouseID: q.WarehouseID, SKUCode: q.SKUCode,
	}, nil
}

// CostRevalSubmit 提交成本重估单。
func (h *skuCatalogHandle) CostRevalSubmit(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.CostRevalForm](c)
	if err != nil {
		return err
	}

	_, err = h.svc.RevalueCost(c.Context(), &inventorycontract.CostRevaluationReq{
		ProjectID: form.ProjectID, WarehouseID: form.WarehouseID, SKUCode: form.SKUCode,
		AfterCost: form.AfterCost, Reason: form.Reason, AttachmentIDs: form.AttachmentIDs,
		OperatorID: operatorIDStr(c), OperatorName: builtin.OperatorName(c),
	})
	return err
}

// InventoryAlertsPage 渲染库存预警三 Tab 清单页。
func (h *skuCatalogHandle) InventoryAlertsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.ProjectPageQuery](c)
	if err != nil {
		return nil, err
	}
	list, selected, err := h.skuCatalogProjects(c, q.Project)
	if err != nil {
		return nil, err
	}
	return h.alertsData(c, list, selected)
}

// alertsData 取三类预警分组（数据聚合在 service，控制器只组装视图事实）。
func (h *skuCatalogHandle) alertsData(c *web.Ctx, list []projectcontract.ProjectResp, selected string) (*inventorydto.InventoryAlertsPageResp, error) {
	out, low, over, err := h.svc.AlertsByLevel(c.Context(), selected)
	if err != nil {
		return nil, err
	}
	view := &inventorydto.InventoryAlertsPageResp{
		Projects: list, SelectedProject: selected, OutOfStock: out, Low: low, Over: over,
		OutCount: len(out), LowCount: len(low), OverCount: len(over),
	}
	if view.OutCount+view.LowCount+view.OverCount > 0 {
		w, x := utils.StackedSegmentLayout([]float64{float64(view.OutCount), float64(view.LowCount), float64(view.OverCount)})
		if len(w) == 3 {
			view.OutWidth, view.LowWidth, view.OverWidth = w[0], w[1], w[2]
			view.LowX, view.OverX = x[1], x[2]
		}
	}
	return view, nil
}

// InventorySettingsPage 渲染仓库设置页。
func (h *skuCatalogHandle) InventorySettingsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.ProjectPageQuery](c)
	if err != nil {
		return nil, err
	}
	list, selected, err := h.skuCatalogProjects(c, q.Project)
	if err != nil {
		return nil, err
	}
	settings, err := h.svc.GetInventorySettings(c.Context(), selected)
	if err != nil {
		return nil, err
	}
	return &inventorydto.InventorySettingsPageResp{
		Projects: list, SelectedProject: selected, Settings: settings,
		Preview: inventorydto.BuildSettingsPreview(settings.DefaultLeadDays, settings.DefaultSafetyDays, settings.ReplenishCycleDays),
	}, nil
}

// InventorySettingsSave 保存仓库设置。
func (h *skuCatalogHandle) InventorySettingsSave(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.InventorySettingsForm](c)
	if err != nil {
		return err
	}
	return h.svc.SaveInventorySettings(c.Context(), form.ProjectID, &form.InventorySettingsReq, operatorIDStr(c), builtin.OperatorName(c))
}

func operatorIDStr(c *web.Ctx) string {
	return strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
}

// inventoryContractSvc 是 SKU 目录 / 预警 / 设置页需要的能力。
type inventoryContractSvc interface {
	AlertsByLevel(ctx context.Context, projectID string) (out, low, over []*inventorydto.StockAlertRow, err error)
	GetInventorySettings(ctx context.Context, projectID string) (*inventorycontract.InventorySettings, error)
	SaveInventorySettings(ctx context.Context, projectID string, in *inventorycontract.InventorySettings, operatorID, operatorName string) error
	RevalueCost(ctx context.Context, req *inventorycontract.CostRevaluationReq) (string, error)
}
