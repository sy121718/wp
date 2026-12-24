package purchasehttp

import (
	"context"
	"net/http"

	"strconv"
	"strings"

	"github.com/google/uuid"
	"go_wp/pkg/web"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

const (
	purchasesPath = "/admin/inventory/purchases"

	// PurchasesPageTemplate 是采购单列表整页模板。
	PurchasesPageTemplate = "admin/purchase/purchases.html"
	// PurchaseNewPageTemplate 是采购单新建整页模板。
	PurchaseNewPageTemplate = "admin/purchase/purchase_new.html"
	// PurchaseDetailPageTemplate 是采购单详情整页模板。
	PurchaseDetailPageTemplate = "admin/purchase/purchase_detail.html"
	// PurchaseFinanceFragmentTemplate 是采购单财务明细（账单与付款）按需片段。
	PurchaseFinanceFragmentTemplate = "admin/purchase/components/purchase_finance_records.html"
	// PurchaseReturnsFragmentTemplate 是采购单退货与附件按需片段。
	PurchaseReturnsFragmentTemplate = "admin/purchase/components/purchase_returns_panel.html"
	// PurchaseReceiptPageTemplate 是采购单登记入库整页模板。
	PurchaseReceiptPageTemplate = "admin/purchase/drawers/purchase_receipt.html"
	// PurchaseProductionPageTemplate 是生产入库整页模板。
	PurchaseProductionPageTemplate = "admin/purchase/purchase_production.html"
)

// selectProject 解析工程列表与当前工程：查询参数为空时取第一个工程。
func (h *Handle) selectProject(c *web.Ctx, projectID string) (projects []projectcontract.ProjectResp, selected string, err error) {
	projects, err = h.projects.List(c.Request().Context())
	if err != nil {
		return nil, "", err
	}
	selected = projectcontract.PickSelected(projectID, projects)
	return projects, selected, nil
}

func (h *Handle) PurchasesPage(c *web.Ctx) (any, error) {
	data, err := h.purchasesPage(c, false)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// MyPurchasesPage 渲染分配给我的采购单。
func (h *Handle) MyPurchasesPage(c *web.Ctx) (any, error) {
	data, err := h.purchasesPage(c, true)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *Handle) purchasesPage(c *web.Ctx, mineOnly bool) (*purchasedto.PurchasesPageResp, error) {
	q, err := binding.Query[purchasedto.PurchaseListQueryReq](c)
	if err != nil {
		return nil, err
	}
	projects, selected, err := h.selectProject(c, q.ProjectID)
	statuses := utils.MergeTrimmed(q.Status, q.Statuses)
	sources := utils.MergeTrimmed(q.SourceID, q.SourceIDs)
	d := &purchasedto.PurchasesPageResp{
		Title:           purchaseenums.MsgInventoryPurchasesTitle,
		Projects:        projects,
		SelectedProject: selected,
		Sources:         []purchasedto.SourceOptionViewResp{},
		Orders:          []purchasedto.PurchaseOrderViewResp{},
		FilterStatus:    firstStringOrEmpty(statuses),
		FilterStatuses:  statuses,
		FilterSource:    firstStringOrEmpty(sources),
		FilterSources:   sources,
		FilterKeyword:   strings.TrimSpace(q.Keyword),
		StatusOptions:   purchaseStatusOptions(),
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
	}
	if err != nil {
		// 装载失败降级成整页提示：页面结构完整，空态走 LoadFailed 档。
		d.Projects, d.LoadFailed = nil, true
		d.Err = purchaseErrText(c, err)
		return d, nil
	}
	d.Sources = h.sourceOptions(c.Request().Context(), selected, "")
	if selected == "" {
		return d, nil
	}
	var ids []string
	if mineOnly {
		var idsErr error
		ids, idsErr = h.myPurchaseIDs(c)
		if idsErr != nil {
			if d.Err == "" {
				d.Err = purchaseErrText(c, idsErr)
			}
			ids = []string{}
		}
	}
	d.Orders, d.Pagination = h.purchaseOrderRows(c, selected, d.FilterStatuses, d.FilterSources, d.FilterKeyword, q.Page, q.Limit, ids, &d.Err)
	d.MineOnly = mineOnly
	d.BasePath = purchaseListPath(mineOnly)
	return d, nil
}

func (h *Handle) PurchaseNewPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseNewQueryReq](c)
	if err != nil {
		return nil, err
	}

	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}

	ctx := c.Request().Context()
	d := &purchasedto.PurchaseCreatePageResp{
		Projects:        projects,
		SelectedProject: selected,
		Sources:         h.sourceOptions(ctx, selected, ""),
		Warehouses:      h.warehouseOptions(ctx, selected),
		VariantOptions:  h.variantOptions(ctx, selected),
		DraftLines:      purchasedto.PrefillDraftLines(strings.TrimSpace(q.SKUCode), strings.TrimSpace(q.Qty)),
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
	}

	return d, nil
}

func (h *Handle) PurchaseDetailPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseOrderPageQuery](c)
	if err != nil {
		return nil, err
	}

	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}

	ctx := c.Request().Context()

	d, err := h.svc.PurchaseDetailPage(ctx, q.ID, selected, projects,
		binding.ListQuery(c, purchaseOrderBackKeys...))
	if err != nil {
		return nil, purchaseErr(c, err)
	}

	return d, nil
}

// PurchaseFinanceFragment 渲染采购单「账单与付款」按需片段（pd-finance 页签首次激活时请求）。
// 仅复用 /api/inventory/purchase/get 读权限；写按钮在片段内单独受 /api/inventory/purchase/update POST 保护。
func (h *Handle) PurchaseFinanceFragment(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseOrderPageQuery](c)
	if err != nil {
		return nil, err
	}

	_, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}

	ctx := c.Request().Context()

	panel, err := h.svc.OrderFinancePanel(ctx, selected, q.ID)
	if err != nil {
		return nil, purchaseErr(c, err)
	}

	return panel, nil
}

// PurchaseReturnsFragment 渲染采购单「退货与附件」按需片段（pd-extra 页签首次激活时请求）。
func (h *Handle) PurchaseReturnsFragment(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseOrderPageQuery](c)
	if err != nil {
		return nil, err
	}

	_, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}

	ctx := c.Request().Context()

	panel, err := h.svc.OrderReturnsPanel(ctx, selected, q.ID)
	if err != nil {
		return nil, err
	}

	return panel, nil
}

func (h *Handle) PurchaseReceiptPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseOrderPageQuery](c)
	if err != nil {
		return nil, err
	}

	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}

	ctx := c.Request().Context()

	d, err := h.svc.PurchaseReceiptPage(ctx, q.ID, selected, projects,
		binding.ListQuery(c, purchaseOrderBackKeys...))
	if err != nil {
		return nil, purchaseErr(c, err)
	}

	// 收货抽屉：宽抽屉装下逐行数量 / 到货价 + 落仓与凭证。
	return d, nil
}

func (h *Handle) PurchaseProductionPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseListQueryReq](c)
	if err != nil {
		return nil, err
	}

	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}

	ctx := c.Request().Context()

	return &purchasedto.PurchaseProductionPageResp{
		Projects:        projects,
		SelectedProject: selected,
		InternalSources: h.sourceOptions(ctx, selected, purchaseenums.SourceTypeInternal),
		Warehouses:      h.warehouseOptions(ctx, selected),
		VariantOptions:  h.variantOptions(ctx, selected),
		RequestID:       uuid.NewString(),
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
	}, nil
}

func (h *Handle) PurchaseCreate(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseCreateFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	req := form.CreateReq(mw.GetUsername(c))
	ctx := c.Request().Context()

	_, err = h.svc.CreatePurchaseOrder(ctx, req)
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) PurchaseUpdate(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseCreateFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	req := form.CreateReq(mw.GetUsername(c))
	ctx := c.Request().Context()

	_, err = h.svc.UpdatePurchaseOrder(ctx, &purchasedto.UpdatePurchaseOrderReq{
		ID:           strings.TrimSpace(form.ID),
		ProjectID:    req.ProjectID,
		SourceID:     &req.SourceID,
		WarehouseID:  &req.WarehouseID,
		Remark:       &req.Remark,
		OperatorID:   &req.OperatorID,
		ShippingFee:  req.ShippingFee,
		TaxFee:       req.TaxFee,
		OtherFee:     req.OtherFee,
		ReplaceLines: true,
		Lines:        req.Lines,
	})
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) PurchaseReceipt(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseReceiptFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.SubmitReceipt(ctx, form, mw.GetUsername(c))
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) PurchaseProduction(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.ProductionFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.RegisterProductionInbound(ctx, form.ProductionReq(mw.GetUsername(c)))
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) PurchaseFinish(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.FinishPurchaseOrder(ctx, form.StatusReq())
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) PurchaseCancel(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.CancelPurchaseOrder(ctx, form.StatusReq())
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

// PurchaseBulkCancel 批量取消采购单（列表页批量栏提交）。
func (h *Handle) PurchaseBulkCancel(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseBulkCancelReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	err = h.svc.BulkCancelPurchaseOrders(ctx, form)
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) PurchasePlace(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.PlacePurchaseOrder(ctx, form.StatusReq())
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) PurchaseException(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.MarkPurchaseOrderException(ctx, form.StatusReq())
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) PurchaseResume(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.ResumePurchaseOrder(ctx, form.StatusReq())
	if err != nil {
		return purchaseErr(c, err)
	}

	return nil
}

func (h *Handle) purchaseOrderRows(c *web.Ctx, projectID string, statuses, sourceIDs []string, keyword string,
	page, limit int, ids []string, pageErr *string) (out []purchasedto.PurchaseOrderViewResp, pg pagination.Page) {
	ctx := c.Request().Context()
	out = []purchasedto.PurchaseOrderViewResp{}
	if projectID == "" {
		return out, pg
	}

	res, err := h.svc.ListPurchaseOrdersPage(ctx, &purchasedto.ListPurchaseOrderReq{
		ProjectID: projectID, Statuses: statuses, SourceIDs: sourceIDs, Keyword: keyword, IDs: ids,
		Page: page, Size: limit,
	})
	if err != nil {
		if *pageErr == "" {
			*pageErr = purchaseErrText(c, err)
		}
		return out, pg
	}
	for _, o := range res.List {
		out = append(out, purchasedto.BuildOrderView(o))
	}
	return out, res.Pagination
}

func (h *Handle) sourceOptions(ctx context.Context, projectID, sourceType string) (out []purchasedto.SourceOptionViewResp) {
	out = []purchasedto.SourceOptionViewResp{}
	if projectID == "" {
		return out
	}
	rows, err := h.svc.ListSources(ctx, &purchasedto.ListSourceReq{
		ProjectID: projectID, Type: sourceType,
	})
	if err != nil {
		return out
	}
	for _, s := range rows {
		out = append(out, purchasedto.SourceOptionViewResp{
			ID: s.ID, Code: s.Code, Name: s.Name, Type: s.Type,
		})
	}
	return out
}

func (h *Handle) warehouseOptions(ctx context.Context, projectID string) (out []purchasedto.WarehouseOptionViewResp) {
	out = []purchasedto.WarehouseOptionViewResp{}
	if projectID == "" || h.inventory == nil {
		return out
	}
	rows, err := h.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return out
	}
	for _, w := range rows {
		if w == nil {
			continue
		}
		out = append(out, purchasedto.WarehouseOptionViewResp{
			ID: w.ID, Name: w.Name, Code: w.Code, IsDefault: w.IsDefault,
		})
	}
	return out
}

func (h *Handle) variantOptions(ctx context.Context, projectID string) (out []purchasedto.VariantOptionViewResp) {
	out = []purchasedto.VariantOptionViewResp{}

	if projectID == "" || h.products == nil {
		return out
	}
	options, err := h.products.ListAllVariantOptions(ctx, projectID)
	if err != nil {
		return out
	}

	bare := map[string]string{}
	if h.inventory != nil {
		if got, berr := h.inventory.BareSKUsByVariant(ctx, projectID); berr == nil {
			bare = got
		}
	}

	for _, o := range options {
		cost := ""
		if o.CostPrice != nil {
			cost = strconv.FormatFloat(*o.CostPrice, 'f', 2, 64)
		}
		sku := bare[o.VariantID]
		if sku == "" {
			sku = o.SKUCode
		}
		out = append(out, purchasedto.VariantOptionViewResp{
			VariantID: o.VariantID, ProductID: o.ProductID, SKUCode: o.SKUCode, BareSKU: sku,
			Label: o.ProductName + " · " + o.SKUCode,
			Cost:  cost,
		})
	}
	return out
}

// purchaseStatusOptions 只交值与顺序；标签由模板按请求语言取词。
func purchaseStatusOptions() []purchasedto.OptionResp {
	out := make([]purchasedto.OptionResp, 0, len(purchaseenums.PurchaseStatuses))
	for _, status := range purchaseenums.PurchaseStatuses {
		out = append(out, purchasedto.OptionResp{Value: status})
	}
	return out
}

// PurchaseReturnForm 渲染采购退货抽屉（按已收 SKU 与原成本给可退行）。
func (h *Handle) PurchaseReturnForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseReturnQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.PurchaseReturnPage(ctx, q, q.ProjectID)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// PurchaseReturn 提交采购退货（质量退回走这里，录错走更正）。
func (h *Handle) PurchaseReturn(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseReturnForm](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	_, err = h.svc.SubmitPurchaseReturn(ctx, form,
		builtin.CurrentUserIDText(c), builtin.OperatorName(c))
	if err != nil {
		return err
	}

	return nil
}

func firstStringOrEmpty(vals []string) string {
	if len(vals) > 0 {
		return vals[0]
	}
	return ""
}
