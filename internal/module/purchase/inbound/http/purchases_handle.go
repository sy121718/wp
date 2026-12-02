package purchasehttp

import (
	"context"
	"strconv"
	"strings"

	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	pageview "go_wp/pkg/view"
)

const (
	purchasePageSize = 100

	purchaseMaxPageSize = 200

	purchasesPath = "/admin/inventory/purchases"

	purchaseDraftLineCount = 3

	// PurchasesPageTemplate 是采购单列表整页模板。
	PurchasesPageTemplate = "admin/purchase/purchases.html"
	// PurchaseNewPageTemplate 是采购单新建整页模板。
	PurchaseNewPageTemplate = "admin/purchase/purchase_new.html"
	// PurchaseDetailPageTemplate 是采购单详情整页模板。
	PurchaseDetailPageTemplate = "admin/purchase/purchase_detail.html"
	// PurchaseReceiptPageTemplate 是采购单登记入库整页模板。
	PurchaseReceiptPageTemplate = "admin/purchase/purchase_receipt.html"
	// PurchaseProductionPageTemplate 是生产入库整页模板。
	PurchaseProductionPageTemplate = "admin/purchase/purchase_production.html"
)

type purchasePageHandle struct {
	purchase purchasecontract.PurchaseService
	stock    purchasecontract.StockPort
	projects projectcontract.ProjectLister

	catalog purchasecontract.VariantCatalog

	assignments *assignment.Store
	assignables assignment.Directory
}

func NewPurchasePageHandle(purchase purchasecontract.PurchaseService, stock purchasecontract.StockPort,
	projects projectcontract.ProjectLister, catalog purchasecontract.VariantCatalog) *purchasePageHandle {
	return &purchasePageHandle{purchase: purchase, stock: stock, projects: projects, catalog: catalog}
}

func draftLines() []purchasedto.DraftLineViewResp {
	out := make([]purchasedto.DraftLineViewResp, 0, purchaseDraftLineCount)
	for i := 0; i < purchaseDraftLineCount; i++ {
		out = append(out, purchasedto.DraftLineViewResp{Index: i})
	}
	return out
}

// selectProject 解析工程列表与当前工程：查询参数为空时取第一个工程。
func (h *purchasePageHandle) selectProject(c *gin.Context, projectID string) (projects []projectcontract.ProjectResp, selected string, err error) {
	projects, err = h.projects.List(c.Request.Context())
	if err != nil {
		return nil, "", err
	}
	selected = projectcontract.PickSelected(projectID, projects)
	return projects, selected, nil
}

func (h *purchasePageHandle) PurchasesPage(c *gin.Context) {
	h.purchasesPage(c, false)
}

// MyPurchasesPage 渲染分配给我的采购单。
func (h *purchasePageHandle) MyPurchasesPage(c *gin.Context) {
	h.purchasesPage(c, true)
}

func (h *purchasePageHandle) purchasesPage(c *gin.Context, mineOnly bool) {
	q, err := binding.ParseQuery[purchasedto.PurchaseListQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	projects, selected, err := h.selectProject(c, q.ProjectID)
	d := &purchasedto.PurchasesPageResp{
		Title:           purchaseenums.MsgInventoryPurchasesTitle,
		Projects:        projects,
		SelectedProject: selected,
		Sources:         []purchasedto.SourceOptionViewResp{},
		Orders:          []purchasedto.PurchaseOrderViewResp{},
		FilterStatus:    strings.TrimSpace(q.Status),
		FilterSource:    strings.TrimSpace(q.SourceID),
		FilterKeyword:   strings.TrimSpace(q.Keyword),
		StatusOptions:   purchaseStatusOptions(),
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
	}
	if err != nil {
		// 装载失败降级成整页提示：页面结构完整，空态走 LoadFailed 档。
		d.Projects, d.LoadFailed = nil, true
		d.Err = purchaseErrText(c, err)
		pageview.RenderPage(c, PurchasesPageTemplate, d)
		return
	}
	d.Sources = h.sourceOptions(c.Request.Context(), selected, "")
	if selected == "" {
		pageview.RenderPage(c, PurchasesPageTemplate, d)
		return
	}
	page, limit := pagination.NormalizePageParams(q.Page, q.Limit, purchasePageSize, purchaseMaxPageSize)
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
	orders, total, curPage := h.purchaseOrderRows(c, selected, d.FilterStatus, d.FilterSource, d.FilterKeyword,
		page, limit, ids, &d.Err)
	d.Orders = orders
	d.Pagination = pagination.Page{Total: total, Page: curPage, Limit: limit}
	d.MineOnly = mineOnly
	d.BasePath = purchaseListPath(mineOnly)
	d.Pagination.Base = reqparams.FilterBaseURL(purchaseListPath(mineOnly), map[string]string{
		"project":  selected,
		"status":   d.FilterStatus,
		"sourceId": d.FilterSource,
		"keyword":  d.FilterKeyword,
	})
	pageview.RenderPage(c, PurchasesPageTemplate, d)
}

func (h *purchasePageHandle) PurchaseNewPage(c *gin.Context) {
	q, err := binding.ParseQuery[purchasedto.PurchaseListQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, err)
		return
	}
	d := &purchasedto.PurchaseCreatePageResp{
		Projects:        projects,
		SelectedProject: selected,
		Sources:         h.sourceOptions(c.Request.Context(), selected, ""),
		Warehouses:      h.warehouseOptions(c.Request.Context(), selected),
		VariantOptions:  h.variantOptions(c.Request.Context(), selected),
		DraftLines:      draftLines(),
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
		CancelHref:      purchasesPath + "?project=" + selected,
	}
	pageview.RenderPage(c, PurchaseNewPageTemplate, d)
}

func (h *purchasePageHandle) PurchaseDetailPage(c *gin.Context) {
	q, err := binding.ParseQuery[purchasedto.GetPurchaseOrderReq](c)
	if err != nil || strings.TrimSpace(q.ID) == "" {
		pageview.FailParam(c, "purchase")
		return
	}
	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, err)
		return
	}
	q.ProjectID = selected
	order, err := h.purchase.GetPurchaseOrder(c.Request.Context(), q)
	if err != nil {
		purchaseFail(c, err)
		return
	}
	view := purchaseOrderRowView(order)
	d := &purchasedto.PurchaseDetailPageResp{
		Projects:        projects,
		SelectedProject: selected,
		Order:           view,
		HasOrder:        true,
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
	}
	if m, merr := h.purchase.ThreeWayCompare(c.Request.Context(), selected, q.ID); merr == nil {
		d.Match = m
	}
	d.CanPlace = view.Status == purchaseenums.PurchaseStatusDraft
	d.CanReceipt = purchaseenums.IsReceivableStatus(view.Status)
	d.CanFinish = view.Status == purchaseenums.PurchaseStatusReceived ||
		view.Status == purchaseenums.PurchaseStatusPartial
	d.CanException = view.Status == purchaseenums.PurchaseStatusOrdered ||
		view.Status == purchaseenums.PurchaseStatusPartial ||
		view.Status == purchaseenums.PurchaseStatusReceived
	d.CanResume = view.Status == purchaseenums.PurchaseStatusException
	d.CanCancel = view.Status == purchaseenums.PurchaseStatusDraft ||
		view.Status == purchaseenums.PurchaseStatusOrdered ||
		view.Status == purchaseenums.PurchaseStatusPartial ||
		view.Status == purchaseenums.PurchaseStatusException
	pageview.RenderPage(c, PurchaseDetailPageTemplate, d)
}

func (h *purchasePageHandle) PurchaseReceiptPage(c *gin.Context) {
	q, err := binding.ParseQuery[purchasedto.GetPurchaseOrderReq](c)
	if err != nil || strings.TrimSpace(q.ID) == "" {
		pageview.FailParam(c, "purchase")
		return
	}
	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, err)
		return
	}
	q.ProjectID = selected
	order, err := h.purchase.GetPurchaseOrder(c.Request.Context(), q)
	if err != nil {
		purchaseFail(c, err)
		return
	}
	if !purchaseenums.IsReceivableStatus(order.Status) {
		purchaseFail(c, purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotReceivable))
		return
	}
	warehouses, werr := h.stock.Warehouses(c.Request.Context(), selected)
	if werr != nil {
		purchaseFail(c, werr)
		return
	}
	options := make([]purchasedto.ReceiptWarehouseOption, 0, len(warehouses))
	for _, w := range warehouses {
		options = append(options, purchasedto.ReceiptWarehouseOption{
			ID: w.ID, Code: w.Code, Name: w.Name, IsDefault: w.IsDefault,
		})
	}
	// 收货抽屉：宽抽屉装下逐行数量 / 到货价 + 落仓与凭证。
	pageview.RenderFragment(c, PurchaseReceiptPageTemplate, &purchasedto.PurchaseReceiptPageResp{
		Projects:        projects,
		SelectedProject: selected,
		Order:           purchaseOrderRowView(order),
		HasOrder:        true,
		RequestID:       uuid.NewString(),
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
		Warehouses:      options,
	})
}

func (h *purchasePageHandle) PurchaseProductionPage(c *gin.Context) {
	q, err := binding.ParseQuery[purchasedto.PurchaseListQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, err)
		return
	}
	pageview.RenderPage(c, PurchaseProductionPageTemplate, &purchasedto.PurchaseProductionPageResp{
		Projects:        projects,
		SelectedProject: selected,
		InternalSources: h.sourceOptions(c.Request.Context(), selected, purchaseenums.SourceTypeInternal),
		Warehouses:      h.warehouseOptions(c.Request.Context(), selected),
		VariantOptions:  h.variantOptions(c.Request.Context(), selected),
		RequestID:       uuid.NewString(),
		ListQuery:       binding.ListQuery(c, purchaseOrderBackKeys...),
		CancelHref:      purchasesPath + "?project=" + selected,
	})
}

func (h *purchasePageHandle) PurchaseCreate(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	req := form.CreateReq(builtin.GetUsername(c))
	if _, err := h.purchase.CreatePurchaseOrder(c.Request.Context(), req); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchaseUpdate(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}

	req := form.CreateReq(builtin.GetUsername(c))
	if _, err := h.purchase.UpdatePurchaseOrder(c.Request.Context(), &purchasedto.UpdatePurchaseOrderReq{
		ID:           strings.TrimSpace(form.ID),
		ProjectID:    req.ProjectID,
		SourceID:     &req.SourceID,
		WarehouseID:  &req.WarehouseID,
		Remark:       &req.Remark,
		OperatorID:   &req.OperatorID,
		ReplaceLines: true,
		Lines:        req.Lines,
	}); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchaseReceipt(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseReceiptFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, err := h.purchase.RegisterReceipt(c.Request.Context(), form.RegisterReq(builtin.GetUsername(c))); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchaseProduction(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.ProductionFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, err := h.purchase.RegisterProductionInbound(c.Request.Context(), form.ProductionReq(builtin.GetUsername(c))); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchaseFinish(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, err := h.purchase.FinishPurchaseOrder(c.Request.Context(), form.StatusReq()); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchaseCancel(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, err := h.purchase.CancelPurchaseOrder(c.Request.Context(), form.StatusReq()); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchasePlace(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, err := h.purchase.PlacePurchaseOrder(c.Request.Context(), form.StatusReq()); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchaseException(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, err := h.purchase.MarkPurchaseOrderException(c.Request.Context(), form.StatusReq()); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) PurchaseResume(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseStatusFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, err := h.purchase.ResumePurchaseOrder(c.Request.Context(), form.StatusReq()); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *purchasePageHandle) purchaseOrderRows(c *gin.Context, projectID, status, sourceID, keyword string,
	page, limit int, ids []string, pageErr *string) (out []purchasedto.PurchaseOrderViewResp, total int64, curPage int) {
	ctx := c.Request.Context()
	out = []purchasedto.PurchaseOrderViewResp{}
	if projectID == "" {
		return out, 0, 1
	}

	res, err := h.purchase.ListPurchaseOrdersPage(ctx, &purchasedto.ListPurchaseOrderReq{
		ProjectID: projectID, Status: status, SourceID: sourceID, Keyword: keyword, IDs: ids,
		Page: page, Size: limit,
	})
	if err != nil {
		if *pageErr == "" {
			*pageErr = purchaseErrText(c, err)
		}
		return out, 0, page
	}
	for _, o := range res.List {
		out = append(out, purchaseOrderRowView(o))
	}
	return out, res.Total, res.Page
}

func purchaseOrderRowView(o *purchasedto.PurchaseOrderResp) purchasedto.PurchaseOrderViewResp {
	lines := make([]purchasedto.PurchaseOrderLineViewResp, 0, len(o.Lines))
	for _, l := range o.Lines {
		lines = append(lines, purchasedto.PurchaseOrderLineViewResp{
			ID: l.ID, SKUCode: l.SKUCode,
			Quantity: l.Quantity, ReceivedQuantity: l.ReceivedQuantity,
			OutstandingQuantity: l.OutstandingQuantity,
			UnitPrice:           strconv.FormatFloat(l.UnitPrice, 'f', 2, 64),
			Remark:              l.Remark,
			Open:                l.OutstandingQuantity > 0,
			OutstandingTone:     outstandingTone(l.OutstandingQuantity),
		})
	}
	return purchasedto.PurchaseOrderViewResp{
		ID: o.ID, Code: o.Code,
		SourceName: o.SourceName, SourceType: o.SourceType,
		WarehouseName: o.WarehouseName,
		Status:        o.Status,
		OrderedAt:     o.OrderedAt, ExpectedAt: o.ExpectedAt,
		Remark: o.Remark, OperatorID: o.OperatorID,
		TotalQuantity: o.TotalQuantity, ReceivedQuantity: o.ReceivedQuantity,
		OutstandingQuantity: o.OutstandingQuantity, ProgressPercent: o.ProgressPercent,
		OutstandingTone: outstandingTone(o.OutstandingQuantity),

		ProgressLabel:   strconv.Itoa(o.ProgressPercent) + "%",
		Lines:           lines,
		ShippingFeeText: moneyText(o.ShippingFee),
		TaxFeeText:      moneyText(o.TaxFee),
		OtherFeeText:    moneyText(o.OtherFee),
		HasFees:         o.ShippingFee > 0 || o.TaxFee > 0 || o.OtherFee > 0,
		RequestID:       uuid.NewString(),
	}
}

func (h *purchasePageHandle) sourceOptions(ctx context.Context, projectID, sourceType string) (out []purchasedto.SourceOptionViewResp) {
	out = []purchasedto.SourceOptionViewResp{}
	if projectID == "" {
		return out
	}
	rows, err := h.purchase.ListSources(ctx, &purchasedto.ListSourceReq{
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

func (h *purchasePageHandle) warehouseOptions(ctx context.Context, projectID string) (out []purchasedto.WarehouseOptionViewResp) {
	out = []purchasedto.WarehouseOptionViewResp{}
	if projectID == "" || h.stock == nil {
		return out
	}
	rows, err := h.stock.Warehouses(ctx, projectID)
	if err != nil {
		return out
	}
	for _, w := range rows {
		out = append(out, purchasedto.WarehouseOptionViewResp{
			ID: w.ID, Name: w.Name, Code: w.Code, IsDefault: w.IsDefault,
		})
	}
	return out
}

func (h *purchasePageHandle) variantOptions(ctx context.Context, projectID string) (out []purchasedto.VariantOptionViewResp) {
	out = []purchasedto.VariantOptionViewResp{}

	if projectID == "" || h.catalog == nil {
		return out
	}
	options, err := h.catalog.ListAllVariantOptions(ctx, projectID)
	if err != nil {
		return out
	}

	bare, berr := h.catalog.BareSKUsByVariant(ctx, projectID)
	if berr != nil {
		bare = map[string]string{}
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

// moneyText 把整单费用格式化成两位小数，供详情页直接显示。
func moneyText(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
