package purchasehttp

import (
	"net/http"

	"go_wp/pkg/web"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

type Handle struct {
	svc purchasecontract.PurchaseService
}

func NewHandle(svc purchasecontract.PurchaseService) *Handle { return &Handle{svc: svc} }

func (h *Handle) CreateSource(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.CreateSourceReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}

	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.CreateSource(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdateSource(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.UpdateSourceReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.UpdateSource(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgUpdateSuccess, res)
}

func (h *Handle) GetSource(c *web.Ctx) {
	req, err := binding.ParseQuery[purchasedto.GetSourceReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	res, err := h.svc.GetSource(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgDetailSuccess, res)
}

func (h *Handle) ListSources(c *web.Ctx) {
	req, err := binding.ParseQuery[purchasedto.ListSourceReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	list, err := h.svc.ListSources(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, list)
}

func (h *Handle) DeleteSource(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.DeleteSourceReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	req.OperatorID = operatorFromContext(c)
	if err := h.svc.DeleteSource(c.Request().Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgDeleteSuccess, nil)
}

func (h *Handle) SourceSummary(c *web.Ctx) {
	req, err := binding.ParseQuery[purchasedto.SourceSummaryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	res, err := h.svc.SourceSummary(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, res)
}

func (h *Handle) CreatePurchaseOrder(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.CreatePurchaseOrderReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	res, err := h.svc.CreatePurchaseOrder(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdatePurchaseOrder(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.UpdatePurchaseOrderReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	res, err := h.svc.UpdatePurchaseOrder(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgUpdateSuccess, res)
}

func (h *Handle) GetPurchaseOrder(c *web.Ctx) {
	req, err := binding.ParseQuery[purchasedto.GetPurchaseOrderReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	res, err := h.svc.GetPurchaseOrder(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgDetailSuccess, res)
}

func (h *Handle) ListPurchaseOrders(c *web.Ctx) {
	req, err := binding.ParseQuery[purchasedto.ListPurchaseOrderReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	list, err := h.svc.ListPurchaseOrders(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, list)
}

func (h *Handle) RegisterReceipt(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.RegisterReceiptReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	res, err := h.svc.RegisterReceipt(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgReceiptSuccess, res)
}

func (h *Handle) RegisterProductionInbound(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.ProductionInboundReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	res, err := h.svc.RegisterProductionInbound(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgReceiptSuccess, res)
}

// setupPurchaseRoutes 挂采购 API：服务由应用启动层构造（库表、工程、库存批次端口、
// 成本价写回与主数据变更都在构造函数里给齐），这里只建句柄、声明路由。
// 它只由 PurchaseModule.Setup 调用。
func setupPurchaseRoutes(api *mw.RouteGroup, svc purchasecontract.PurchaseService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/inventory")

	g.GET("/source/list", handle.ListSources)
	g.GET("/source/get", handle.GetSource)
	g.GET("/source/summary", handle.SourceSummary)
	g.POST("/source/create", handle.CreateSource)
	g.POST("/source/update", handle.UpdateSource)
	g.POST("/source/delete", handle.DeleteSource)

	g.GET("/purchase/list", handle.ListPurchaseOrders)
	g.GET("/purchase/get", handle.GetPurchaseOrder)
	g.GET("/purchase/history", handle.ListPurchaseHistory)
	g.POST("/purchase/create", handle.CreatePurchaseOrder)
	g.POST("/purchase/update", handle.UpdatePurchaseOrder)
	g.POST("/purchase/receipt", handle.RegisterReceipt)
	g.POST("/purchase/production", handle.RegisterProductionInbound)
}

func (h *Handle) ListPurchaseHistory(c *web.Ctx) {
	req, err := binding.ParseQuery[purchasedto.ListPurchaseHistoryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	list, err := h.svc.ListPurchaseHistory(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, list)
}

// PurchaseDeps 是 purchase 模块唯一的装配依赖声明。
type PurchaseDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Stock       purchasecontract.StockPort
	MasterData  masterdatacontract.MasterDataService
	Catalog     purchasecontract.VariantCatalog
	Assignables assignment.Directory

	// Attachments 校验收货凭证存在性；由启动层把媒体库端口注入。
	Attachments purchasecontract.AttachmentResolver
}

// PurchaseModule 是 purchase 模块的装配结果。
type PurchaseModule struct {
	Service *purchaseservice.Service
	Deps    PurchaseDeps
}

// NewPurchaseModule 构造 purchase 服务。
func NewPurchaseModule(d PurchaseDeps) *PurchaseModule {
	svc := purchaseservice.NewService(d.Platform.DB, d.Projects, d.Stock, d.MasterData)
	svc.SetAttachmentResolver(d.Attachments)
	return &PurchaseModule{
		Service: svc,
		Deps:    d,
	}
}

// setupPurchasePages 挂采购后台页面组：变体下拉目录由应用启动层构造后传入
// （product 的变体选项 + 库存裸 SKU 组合），模块内不再有包级消费者注册表。
// 它只由 PurchaseModule.Setup 调用。
func setupPurchasePages(pages *web.Router, svc purchasecontract.PurchaseService,
	stock purchasecontract.StockPort, project projectcontract.ProjectLister,
	catalog purchasecontract.VariantCatalog, assignables assignment.Directory, db *gorm.DB) {
	if pages == nil || svc == nil {
		return
	}

	sourcePages := NewSourcePageHandle(svc, project)
	purchases := NewPurchasePageHandle(svc, stock, project, catalog)
	purchases.assignments = assignment.NewStore(db)
	purchases.assignables = assignables

	setupSourceRoutes(pages, sourcePages)
	setupPurchasePageRoutes(pages, purchases)
	if concrete, ok := svc.(*purchaseservice.Service); ok {
		setupPurchaseFinanceRoutes(pages, &purchaseFinanceHandle{svc: concrete, projects: project})
	}
	setupPurchaseActionRoutes(pages, purchases)
}

// setupSourceRoutes 挂采购来源的页面与写入口。
func setupSourceRoutes(pages *web.Router, h *sourcePageHandle) {
	pages.GET("/inventory/sources", mw.PageAuthz("/api/inventory/source/list"), h.SourcesPage).Name("admin.purchase.sources")
	pages.GET("/inventory/sources/new", mw.PageAuthzAs("/api/inventory/source/create", "POST"), h.SourceNewPage).Name("admin.purchase.sourcesNew")
	pages.GET("/inventory/sources/edit", mw.PageAuthzAs("/api/inventory/source/update", "POST"), h.SourceEditPage).Name("admin.purchase.sourcesEdit")
	pages.POST("/inventory/sources/create", builtin.CasbinMiddlewareForPath("/api/inventory/source/create"), pageview.HTMLFragment, h.SourceCreate).Name("admin.purchase.sourcesCreate")
	pages.POST("/inventory/sources/update", builtin.CasbinMiddlewareForPath("/api/inventory/source/update"), pageview.HTMLFragment, h.SourceUpdate).Name("admin.purchase.sourcesUpdate")
	pages.POST("/inventory/sources/delete", builtin.CasbinMiddlewareForPath("/api/inventory/source/delete"), pageview.HTMLFragment, h.SourceDelete).Name("admin.purchase.sourcesDelete")
	pages.POST("/inventory/sources/bulk-delete", builtin.CasbinMiddlewareForPath("/api/inventory/source/delete"), pageview.HTMLFragment, h.SourcesBulkDelete).Name("admin.purchase.sourcesBulkDelete")
}

// setupPurchasePageRoutes 挂采购单列表 / 详情 / 新建 / 收货 / 生产入库页面。
func setupPurchasePageRoutes(pages *web.Router, h *purchasePageHandle) {
	pages.GET("/my/purchases", mw.PageAuthz("/admin/my/purchases"), h.MyPurchasesPage).Name("admin.purchase.myPurchases")
	pages.GET("/inventory/purchases", mw.PageAuthz("/api/inventory/purchase/list"), h.PurchasesPage).Name("admin.purchase.purchases")
	pages.GET("/inventory/purchases/assign-form",
		builtin.CasbinMiddlewareForPathAs("/admin/inventory/purchases/assign", http.MethodPost),
		h.PurchaseAssignForm).Name("admin.purchase.purchasesAssignForm")
	pages.POST("/inventory/purchases/assign",
		builtin.CasbinMiddlewareForPath("/admin/inventory/purchases/assign"),
		pageview.HTMLFragment, h.PurchaseAssignSave).Name("admin.purchase.purchasesAssign")
	pages.GET("/inventory/purchases/new", mw.PageAuthzAs("/api/inventory/purchase/create", "POST"), h.PurchaseNewPage).Name("admin.purchase.purchasesNew")
	pages.GET("/inventory/purchases/detail", mw.PageAuthz("/api/inventory/purchase/get"), h.PurchaseDetailPage).Name("admin.purchase.purchasesDetail")
	pages.GET("/inventory/purchases/receipt", mw.PageAuthzAs("/api/inventory/purchase/receipt", "POST"), pageview.HTMLFragment, h.PurchaseReceiptPage).Name("admin.purchase.purchasesReceipt")
	pages.GET("/inventory/purchases/production", mw.PageAuthzAs("/api/inventory/purchase/production", "POST"), h.PurchaseProductionPage).Name("admin.purchase.purchasesProduction")
}

// setupPurchaseFinanceRoutes 挂采购设置 / 应付账龄 / 账单与付款记账。
func setupPurchaseFinanceRoutes(pages *web.Router, h *purchaseFinanceHandle) {
	pages.GET("/inventory/purchases/settings", mw.PageAuthz("/api/inventory/purchase/list"), h.PurchaseSettingsPage).Name("admin.purchase.purchasesSettings")
	pages.POST("/inventory/purchases/settings/save", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchaseSettingsSave).Name("admin.purchase.purchasesSettingsSave")
	pages.GET("/inventory/payables", mw.PageAuthz("/api/inventory/purchase/list"), h.PayablesAgingPage).Name("admin.purchase.payables")
	pages.GET("/inventory/purchases/bill-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), pageview.HTMLFragment, h.PurchaseBillForm).Name("admin.purchase.purchasesBillForm")
	pages.GET("/inventory/purchases/payment-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), pageview.HTMLFragment, h.PurchasePaymentForm).Name("admin.purchase.purchasesPaymentForm")
	pages.POST("/inventory/purchases/bill", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.RecordBill).Name("admin.purchase.purchasesBill")
	pages.POST("/inventory/purchases/payment", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.RecordPayment).Name("admin.purchase.purchasesPayment")
}

// setupPurchaseActionRoutes 挂采购单写操作入口。
func setupPurchaseActionRoutes(pages *web.Router, h *purchasePageHandle) {
	pages.POST("/inventory/purchases/create", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/create"), pageview.HTMLFragment, h.PurchaseCreate).Name("admin.purchase.purchasesCreate")
	pages.POST("/inventory/purchases/update", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchaseUpdate).Name("admin.purchase.purchasesUpdate")
	pages.POST("/inventory/purchases/receipt", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/receipt"), pageview.HTMLFragment, h.PurchaseReceipt).Name("admin.purchase.purchasesReceiptSave")
	pages.POST("/inventory/purchases/production", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/production"), pageview.HTMLFragment, h.PurchaseProduction).Name("admin.purchase.purchasesProductionSave")
	pages.POST("/inventory/purchases/finish", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchaseFinish).Name("admin.purchase.purchasesFinish")
	pages.POST("/inventory/purchases/cancel", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchaseCancel).Name("admin.purchase.purchasesCancel")
	pages.POST("/inventory/purchases/place", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchasePlace).Name("admin.purchase.purchasesPlace")
	pages.POST("/inventory/purchases/exception", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchaseException).Name("admin.purchase.purchasesException")
	pages.POST("/inventory/purchases/resume", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchaseResume).Name("admin.purchase.purchasesResume")
	pages.POST("/inventory/purchases/return", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, h.PurchaseReturn).Name("admin.purchase.purchasesReturn")
}

// Setup 挂载 purchase 的 API 与后台页面。
func (m *PurchaseModule) Setup() {
	if m == nil || m.Deps.Platform == nil {
		return
	}
	p := m.Deps.Platform
	setupPurchaseRoutes(p.API, m.Service)
	setupPurchasePages(p.AdminPages, m.Service, m.Deps.Stock, m.Deps.Projects, m.Deps.Catalog, m.Deps.Assignables, p.DB)
}
