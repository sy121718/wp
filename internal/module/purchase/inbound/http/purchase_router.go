package purchasehttp

import (
	"net/http"

	correctioncontract "go_wp/internal/module/correction/contract"
	fxcontract "go_wp/internal/module/fx/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	mediacontract "go_wp/internal/module/media/contract"
	productcontract "go_wp/internal/module/product/contract"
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
	"go_wp/pkg/web"
)

type Handle struct {
	svc purchasecontract.PurchaseService

	// 后台页面用：工程筛选、库存读口、变体目录与计划分配抽屉。
	projects    projectcontract.ProjectLister
	inventory   inventorycontract.InventoryService
	products    productcontract.VariantOptionsReader
	assignments *assignment.Store
	assignables assignment.Directory
}

// PurchasePagePorts 是采购后台页面所需的读口；只在装配页面路由时传。
type PurchasePagePorts struct {
	Projects    projectcontract.ProjectLister
	Inventory   inventorycontract.InventoryService
	Products    productcontract.VariantOptionsReader
	Assignments *assignment.Store
	Assignables assignment.Directory
}

func NewHandle(svc purchasecontract.PurchaseService, pages ...PurchasePagePorts) *Handle {
	h := &Handle{svc: svc}
	if len(pages) > 0 {
		h.projects = pages[0].Projects
		h.inventory = pages[0].Inventory
		h.products = pages[0].Products
		h.assignments = pages[0].Assignments
		h.assignables = pages[0].Assignables
	}
	return h
}

func (h *Handle) CreateSource(c *web.Ctx) {
	req, err := binding.ParseJSON[purchasedto.CreateSourceReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}

	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.CreateSource(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.CreatePurchaseOrder(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
	op := operatorFromContext(c)
	req.OperatorID = &op
	res, err := h.svc.UpdatePurchaseOrder(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.RegisterReceipt(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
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
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.RegisterProductionInbound(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgReceiptSuccess, res)
}

// setupPurchaseRoutes 挂采购 API：服务由应用启动层构造（库表、工程、库存批次端口、
// 成本价写回与主数据变更都在构造函数里给齐），这里只建句柄、声明路由。
// 它只由 PurchaseModule.Setup 调用。
func setupPurchaseRoutes(api *web.Router, svc purchasecontract.PurchaseService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/inventory")

	g.JSON().GET("/source/list", handle.ListSources)
	g.JSON().GET("/source/get", handle.GetSource)
	g.JSON().GET("/source/summary", handle.SourceSummary)
	g.JSON().POST("/source/create", handle.CreateSource)
	g.JSON().POST("/source/update", handle.UpdateSource)
	g.JSON().POST("/source/delete", handle.DeleteSource)

	g.JSON().GET("/purchase/list", handle.ListPurchaseOrders)
	g.JSON().GET("/purchase/get", handle.GetPurchaseOrder)
	g.JSON().GET("/purchase/history", handle.ListPurchaseHistory)
	g.JSON().POST("/purchase/create", handle.CreatePurchaseOrder)
	g.JSON().POST("/purchase/update", handle.UpdatePurchaseOrder)
	g.JSON().POST("/purchase/receipt", handle.RegisterReceipt)
	g.JSON().POST("/purchase/production", handle.RegisterProductionInbound)
}

func (h *Handle) ListPurchaseHistory(c *web.Ctx) {
	req, err := binding.ParseQuery[purchasedto.ListPurchaseHistoryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	list, err := h.svc.ListPurchaseHistory(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, response.ErrorStatus(err), purchaseErrScene, err)
		return
	}
	response.SuccessWithMessage(c, purchaseenums.MsgListSuccess, list)
}

// PurchaseDeps 是 purchase 模块唯一的装配依赖声明。
type PurchaseDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Inventory   inventorycontract.InventoryService
	MasterData  masterdatacontract.MasterDataService
	Products    productcontract.VariantOptionsReader
	Assignables assignment.Directory

	// Media 校验收货凭证存在性；由启动层把媒体库端口注入。
	Media mediacontract.MediaService
	// FX 冻结采购单/账单/付款汇率。
	FX fxcontract.Service
	// Corrections 提供冻结单据的字段白名单与版本历史。
	Corrections correctioncontract.Service
}

// PurchaseModule 是 purchase 模块的装配结果。
type PurchaseModule struct {
	Service *purchaseservice.Service
	Deps    PurchaseDeps
}

// NewPurchaseModule 构造 purchase 服务；晚接端口由 Link 统一接入。
func NewPurchaseModule(d PurchaseDeps) *PurchaseModule {
	m := &PurchaseModule{
		Service: purchaseservice.NewService(d.Platform.DB, d.Projects, d.Inventory, d.MasterData),
		Deps:    d,
	}
	if d.Media != nil {
		m.Service.Link(purchaseservice.PurchaseLinkDeps{Media: d.Media})
	}
	return m
}

// Link 接齐 purchase 的晚接端口；必需端口缺一即 panic（组合根装配缺陷）。
func (m *PurchaseModule) Link(d PurchaseDeps) {
	if m == nil {
		return
	}
	if d.FX != nil {
		m.Deps.FX = d.FX
	}
	if d.Corrections != nil {
		m.Deps.Corrections = d.Corrections
	}
	if d.Media != nil {
		m.Deps.Media = d.Media
	}
	if m.Deps.FX == nil || m.Deps.Corrections == nil || m.Deps.Media == nil {
		panic("purchase.Link 缺少必需依赖：FX / Corrections / Media 必须由组合根显式接线")
	}
	m.Service.Link(purchaseservice.PurchaseLinkDeps{
		FX:          m.Deps.FX,
		Corrections: m.Deps.Corrections,
		Media:       m.Deps.Media,
	})
}

// setupPurchasePages 挂采购后台页面组；变体下拉目录由应用启动层直连 product 与 inventory 读口。
// 它只由 PurchaseModule.Setup 调用。
func setupPurchasePages(pages *web.Router, svc purchasecontract.PurchaseService,
	inventory inventorycontract.InventoryService, project projectcontract.ProjectLister,
	products productcontract.VariantOptionsReader, assignables assignment.Directory, store *assignment.Store) {
	if pages == nil || svc == nil {
		return
	}

	deps := PurchasePagePorts{Projects: project, Inventory: inventory, Products: products,
		Assignments: store, Assignables: assignables}
	sourcePages := NewHandle(svc, deps)
	purchases := sourcePages

	setupSourceRoutes(pages, sourcePages)
	setupPurchasePageRoutes(pages, purchases)
	if concrete, ok := svc.(*purchaseservice.Service); ok {
		setupPurchaseFinanceRoutes(pages, &purchaseFinanceHandle{svc: concrete, projects: project})
	}
	setupPurchaseActionRoutes(pages, purchases)
}

// setupSourceRoutes 挂采购来源的页面与写入口。
func setupSourceRoutes(pages *web.Router, h *Handle) {
	pages.Page().GET("/inventory/sources", mw.PageAuthz("/api/inventory/source/list"), h.SourcesPage).Name("admin.purchase.sources")
	pages.Fragment().GET("/inventory/sources/new", mw.PageAuthzAs("/api/inventory/source/create", "POST"), h.SourceNewPage).Name("admin.purchase.sourcesNew")
	pages.Fragment().GET("/inventory/sources/edit", mw.PageAuthzAs("/api/inventory/source/update", "POST"), h.SourceEditPage).Name("admin.purchase.sourcesEdit")
	pages.Fragment().POST("/inventory/sources/create", mw.CasbinMiddlewareForPath("/api/inventory/source/create"), h.SourceCreate).Name("admin.purchase.sourcesCreate")
	pages.Fragment().POST("/inventory/sources/update", mw.CasbinMiddlewareForPath("/api/inventory/source/update"), h.SourceUpdate).Name("admin.purchase.sourcesUpdate")
	pages.Fragment().POST("/inventory/sources/delete", mw.CasbinMiddlewareForPath("/api/inventory/source/delete"), h.SourceDelete).Name("admin.purchase.sourcesDelete")
	pages.Fragment().POST("/inventory/sources/bulk-delete", mw.CasbinMiddlewareForPath("/api/inventory/source/delete"), h.SourcesBulkDelete).Name("admin.purchase.sourcesBulkDelete")
}

// setupPurchasePageRoutes 挂采购单列表 / 详情 / 新建 / 收货 / 生产入库页面。
func setupPurchasePageRoutes(pages *web.Router, h *Handle) {
	pages.Page().GET("/my/purchases", mw.PageAuthz("/admin/my/purchases"), h.MyPurchasesPage).Name("admin.purchase.myPurchases")
	pages.Page().GET("/inventory/purchases", mw.PageAuthz("/api/inventory/purchase/list"), h.PurchasesPage).Name("admin.purchase.purchases")
	pages.Fragment().GET("/inventory/purchases/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/inventory/purchases/assign", http.MethodPost),
		h.PurchaseAssignForm).Name("admin.purchase.purchasesAssignForm")
	pages.Fragment().POST("/inventory/purchases/assign",
		mw.CasbinMiddlewareForPath("/admin/inventory/purchases/assign"),
		h.PurchaseAssignSave).Name("admin.purchase.purchasesAssign")
	pages.Page().GET("/inventory/purchases/new", mw.PageAuthzAs("/api/inventory/purchase/create", "POST"), h.PurchaseNewPage).Name("admin.purchase.purchasesNew")
	pages.Page().GET("/inventory/purchases/detail", mw.PageAuthz("/api/inventory/purchase/get"), h.PurchaseDetailPage).Name("admin.purchase.purchasesDetail")
	mw.GuardFragment(pages.Fragment().GET("/inventory/purchases/detail/finance", h.PurchaseFinanceFragment).Name("admin.purchase.purchasesDetailFinance"), "/api/inventory/purchase/get")
	mw.GuardFragment(pages.Scene(purchaseErrScene).Fragment().GET("/inventory/purchases/detail/returns", h.PurchaseReturnsFragment).Name("admin.purchase.purchasesDetailReturns"), "/api/inventory/purchase/get")
	pages.Fragment().GET("/inventory/purchases/receipt", mw.PageAuthzAs("/api/inventory/purchase/receipt", "POST"), h.PurchaseReceiptPage).Name("admin.purchase.purchasesReceipt")
	pages.GET("/inventory/purchases/return-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), h.PurchaseReturnForm).Fragment().Name("admin.purchase.purchasesReturnForm")
	pages.Page().GET("/inventory/purchases/production", mw.PageAuthzAs("/api/inventory/purchase/production", "POST"), h.PurchaseProductionPage).Name("admin.purchase.purchasesProduction")
}

// setupPurchaseFinanceRoutes 挂采购设置 / 应付账龄 / 账单与付款记账。
func setupPurchaseFinanceRoutes(pages *web.Router, h *purchaseFinanceHandle) {
	pages.Page().GET("/inventory/purchases/settings", mw.PageAuthz("/api/inventory/purchase/list"), h.PurchaseSettingsPage).Name("admin.purchase.purchasesSettings")
	pages.Fragment().POST("/inventory/purchases/settings/save", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseSettingsSave).Name("admin.purchase.purchasesSettingsSave")
	pages.Fragment().GET("/inventory/purchases/bill-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), h.PurchaseBillForm).Name("admin.purchase.purchasesBillForm")
	pages.Fragment().GET("/inventory/purchases/payment-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), h.PurchasePaymentForm).Name("admin.purchase.purchasesPaymentForm")
	pages.Fragment().POST("/inventory/purchases/bill", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.RecordBill).Name("admin.purchase.purchasesBill")
	pages.Fragment().POST("/inventory/purchases/payment", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.RecordPayment).Name("admin.purchase.purchasesPayment")
}

// setupPurchaseActionRoutes 挂采购单写操作入口。
func setupPurchaseActionRoutes(pages *web.Router, h *Handle) {
	pages.Fragment().POST("/inventory/purchases/create", mw.CasbinMiddlewareForPath("/api/inventory/purchase/create"), h.PurchaseCreate).Name("admin.purchase.purchasesCreate")
	pages.Fragment().POST("/inventory/purchases/update", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseUpdate).Name("admin.purchase.purchasesUpdate")
	pages.Fragment().POST("/inventory/purchases/receipt", mw.CasbinMiddlewareForPath("/api/inventory/purchase/receipt"), h.PurchaseReceipt).Name("admin.purchase.purchasesReceiptSave")
	pages.Fragment().POST("/inventory/purchases/production", mw.CasbinMiddlewareForPath("/api/inventory/purchase/production"), h.PurchaseProduction).Name("admin.purchase.purchasesProductionSave")
	pages.Fragment().POST("/inventory/purchases/finish", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseFinish).Name("admin.purchase.purchasesFinish")
	pages.Fragment().POST("/inventory/purchases/cancel", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseCancel).Name("admin.purchase.purchasesCancel")
	pages.Fragment().POST("/inventory/purchases/bulk-cancel", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseBulkCancel).Name("admin.purchase.purchasesBulkCancel")
	pages.Fragment().POST("/inventory/purchases/place", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchasePlace).Name("admin.purchase.purchasesPlace")
	pages.Fragment().POST("/inventory/purchases/exception", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseException).Name("admin.purchase.purchasesException")
	pages.Fragment().POST("/inventory/purchases/resume", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseResume).Name("admin.purchase.purchasesResume")
	pages.Fragment().POST("/inventory/purchases/return", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseReturn).Name("admin.purchase.purchasesReturn")
}

// Setup 挂载 purchase 的 API 与后台页面。
func (m *PurchaseModule) Setup() {
	if m == nil || m.Deps.Platform == nil {
		return
	}
	p := m.Deps.Platform
	setupPurchaseRoutes(p.API, m.Service)
	setupPurchasePages(p.AdminPages, m.Service, m.Deps.Inventory, m.Deps.Projects, m.Deps.Products, m.Deps.Assignables, assignment.NewStore(p.DB))
}
