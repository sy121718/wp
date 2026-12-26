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

func (h *Handle) CreateSource(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[purchasedto.CreateSourceReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.CreateSource(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgCreateSuccess, res), nil
}

func (h *Handle) UpdateSource(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[purchasedto.UpdateSourceReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.UpdateSource(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgUpdateSuccess, res), nil
}

func (h *Handle) GetSource(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[purchasedto.GetSourceReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetSource(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgDetailSuccess, res), nil
}

func (h *Handle) ListSources(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[purchasedto.ListSourceReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListSources(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgListSuccess, list), nil
}

func (h *Handle) DeleteSource(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[purchasedto.DeleteSourceReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = operatorFromContext(c)
	if err := h.svc.DeleteSource(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgDeleteSuccess, nil), nil
}

func (h *Handle) SourceSummary(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[purchasedto.SourceSummaryReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.SourceSummary(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgListSuccess, res), nil
}

func (h *Handle) CreatePurchaseOrder(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[purchasedto.CreatePurchaseOrderReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.CreatePurchaseOrder(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgCreateSuccess, res), nil
}

func (h *Handle) UpdatePurchaseOrder(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[purchasedto.UpdatePurchaseOrderReq](c)
	if err != nil {
		return nil, err
	}
	op := operatorFromContext(c)
	req.OperatorID = &op
	res, err := h.svc.UpdatePurchaseOrder(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgUpdateSuccess, res), nil
}

func (h *Handle) GetPurchaseOrder(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[purchasedto.GetPurchaseOrderReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetPurchaseOrder(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgDetailSuccess, res), nil
}

func (h *Handle) ListPurchaseOrders(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[purchasedto.ListPurchaseOrderReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListPurchaseOrders(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgListSuccess, list), nil
}

func (h *Handle) RegisterReceipt(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[purchasedto.RegisterReceiptReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.RegisterReceipt(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgReceiptSuccess, res), nil
}

func (h *Handle) RegisterProductionInbound(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[purchasedto.ProductionInboundReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = operatorFromContext(c)
	res, err := h.svc.RegisterProductionInbound(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgReceiptSuccess, res), nil
}

// setupPurchaseRoutes 挂采购 API：服务由应用启动层构造（库表、工程、库存批次端口、
// 成本价写回与主数据变更都在构造函数里给齐），这里只建句柄、声明路由。
// 它只由 PurchaseModule.Setup 调用。
func setupPurchaseRoutes(api *web.Router, svc purchasecontract.PurchaseService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Scene(purchaseErrScene).Group("/inventory")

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

func (h *Handle) ListPurchaseHistory(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[purchasedto.ListPurchaseHistoryReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListPurchaseHistory(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(purchaseenums.MsgListSuccess, list), nil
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
	pages = pages.Scene(purchaseErrScene)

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
	pages.GET("/inventory/sources", mw.PageAuthz("/api/inventory/source/list"), h.SourcesPage).Name("admin.purchase.sources")
	pages.GET("/inventory/sources/new", mw.PageAuthzAs("/api/inventory/source/create", "POST"), h.SourceNewPage).Fragment().Name("admin.purchase.sourcesNew")
	pages.GET("/inventory/sources/edit", mw.PageAuthzAs("/api/inventory/source/update", "POST"), h.SourceEditPage).Fragment().Name("admin.purchase.sourcesEdit")
	pages.POST("/inventory/sources/create", mw.CasbinMiddlewareForPath("/api/inventory/source/create"), h.SourceCreate).Name("admin.purchase.sourcesCreate")
	pages.POST("/inventory/sources/update", mw.CasbinMiddlewareForPath("/api/inventory/source/update"), h.SourceUpdate).Name("admin.purchase.sourcesUpdate")
	pages.POST("/inventory/sources/delete", mw.CasbinMiddlewareForPath("/api/inventory/source/delete"), h.SourceDelete).Name("admin.purchase.sourcesDelete")
	pages.POST("/inventory/sources/bulk-delete", mw.CasbinMiddlewareForPath("/api/inventory/source/delete"), h.SourcesBulkDelete).Name("admin.purchase.sourcesBulkDelete")
}

// setupPurchasePageRoutes 挂采购单列表 / 详情 / 新建 / 收货 / 生产入库页面。
func setupPurchasePageRoutes(pages *web.Router, h *Handle) {
	pages.GET("/my/purchases", mw.PageAuthz("/admin/my/purchases"), h.MyPurchasesPage).Name("admin.purchase.myPurchases")
	pages.GET("/inventory/purchases", mw.PageAuthz("/api/inventory/purchase/list"), h.PurchasesPage).Name("admin.purchase.purchases")
	pages.GET("/inventory/purchases/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/inventory/purchases/assign", http.MethodPost),
		h.PurchaseAssignForm).Fragment().Name("admin.purchase.purchasesAssignForm")
	pages.POST("/inventory/purchases/assign",
		mw.CasbinMiddlewareForPath("/admin/inventory/purchases/assign"),
		h.PurchaseAssignSave).Name("admin.purchase.purchasesAssign")
	pages.GET("/inventory/purchases/new", mw.PageAuthzAs("/api/inventory/purchase/create", "POST"), h.PurchaseNewPage).Name("admin.purchase.purchasesNew")
	pages.GET("/inventory/purchases/detail", mw.PageAuthz("/api/inventory/purchase/get"), h.PurchaseDetailPage).Name("admin.purchase.purchasesDetail")
	mw.GuardFragment(pages.GET("/inventory/purchases/detail/finance", h.PurchaseFinanceFragment).Fragment().Name("admin.purchase.purchasesDetailFinance"), "/api/inventory/purchase/get")
	mw.GuardFragment(pages.Scene(purchaseErrScene).GET("/inventory/purchases/detail/returns", h.PurchaseReturnsFragment).Fragment().Name("admin.purchase.purchasesDetailReturns"), "/api/inventory/purchase/get")
	pages.GET("/inventory/purchases/receipt", mw.PageAuthzAs("/api/inventory/purchase/receipt", "POST"), h.PurchaseReceiptPage).Fragment().Name("admin.purchase.purchasesReceipt")
	pages.GET("/inventory/purchases/return-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), h.PurchaseReturnForm).Fragment().Name("admin.purchase.purchasesReturnForm")
	pages.GET("/inventory/purchases/production", mw.PageAuthzAs("/api/inventory/purchase/production", "POST"), h.PurchaseProductionPage).Name("admin.purchase.purchasesProduction")
}

// setupPurchaseFinanceRoutes 挂采购设置 / 应付账龄 / 账单与付款记账。
func setupPurchaseFinanceRoutes(pages *web.Router, h *purchaseFinanceHandle) {
	pages.GET("/inventory/purchases/settings", mw.PageAuthz("/api/inventory/purchase/list"), h.PurchaseSettingsPage).Name("admin.purchase.purchasesSettings")
	pages.POST("/inventory/purchases/settings/save", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseSettingsSave).Name("admin.purchase.purchasesSettingsSave")
	pages.GET("/inventory/purchases/bill-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), h.PurchaseBillForm).Fragment().Name("admin.purchase.purchasesBillForm")
	pages.GET("/inventory/purchases/payment-form", mw.PageAuthzAs("/api/inventory/purchase/update", "POST"), h.PurchasePaymentForm).Fragment().Name("admin.purchase.purchasesPaymentForm")
	pages.POST("/inventory/purchases/bill", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.RecordBill).Name("admin.purchase.purchasesBill")
	pages.POST("/inventory/purchases/payment", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.RecordPayment).Name("admin.purchase.purchasesPayment")
}

// setupPurchaseActionRoutes 挂采购单写操作入口。
func setupPurchaseActionRoutes(pages *web.Router, h *Handle) {
	pages.POST("/inventory/purchases/create", mw.CasbinMiddlewareForPath("/api/inventory/purchase/create"), h.PurchaseCreate).Name("admin.purchase.purchasesCreate")
	pages.POST("/inventory/purchases/update", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseUpdate).Name("admin.purchase.purchasesUpdate")
	pages.POST("/inventory/purchases/receipt", mw.CasbinMiddlewareForPath("/api/inventory/purchase/receipt"), h.PurchaseReceipt).Name("admin.purchase.purchasesReceiptSave")
	pages.POST("/inventory/purchases/production", mw.CasbinMiddlewareForPath("/api/inventory/purchase/production"), h.PurchaseProduction).Name("admin.purchase.purchasesProductionSave")
	pages.POST("/inventory/purchases/finish", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseFinish).Name("admin.purchase.purchasesFinish")
	pages.POST("/inventory/purchases/cancel", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseCancel).Name("admin.purchase.purchasesCancel")
	pages.POST("/inventory/purchases/bulk-cancel", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseBulkCancel).Name("admin.purchase.purchasesBulkCancel")
	pages.POST("/inventory/purchases/place", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchasePlace).Name("admin.purchase.purchasesPlace")
	pages.POST("/inventory/purchases/exception", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseException).Name("admin.purchase.purchasesException")
	pages.POST("/inventory/purchases/resume", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseResume).Name("admin.purchase.purchasesResume")
	pages.POST("/inventory/purchases/return", mw.CasbinMiddlewareForPath("/api/inventory/purchase/update"), h.PurchaseReturn).Name("admin.purchase.purchasesReturn")
}

// Setup 挂载 purchase 的 API 与后台页面。
func (m *PurchaseModule) Setup() {
	if m == nil || m.Deps.Platform == nil {
		return
	}
	p := m.Deps.Platform
	setupPurchaseRoutes(p.API, m.Service)
	setupPurchaseOpenAPI(p.OpenAPI, m.Service)
	setupPurchasePages(p.AdminPages, m.Service, m.Deps.Inventory, m.Deps.Projects, m.Deps.Products, m.Deps.Assignables, assignment.NewStore(p.DB))
}

func setupPurchaseOpenAPI(api *web.Router, svc *purchaseservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := &purchaseOpenAPIHandle{svc: svc}
	g := api.Group("/purchase")
	g.GET("/sources", h.SourceCatalog).OpenAPI(web.APIMeta{Domain: "purchase", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/source/list", Method: "GET"}}, Summary: "按关键词分页列出采购来源 ID、名称、类型和启用状态，每页 30 条", Query: purchasedto.PurchaseCatalogQuery{}})
	g.GET("", h.OrderCatalog).OpenAPI(web.APIMeta{Domain: "purchase", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/purchase/list", Method: "GET"}}, Summary: "按关键词分页查询采购单进度及草稿备注，每页 30 条", Query: purchasedto.PurchaseCatalogQuery{}})
	g.POST("/drafts", h.PurchaseDraft).OpenAPI(web.APIMeta{Domain: "purchase", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/purchase/create", Method: "POST"}, {Path: "/api/inventory/source/list", Method: "GET"}, {Path: "/api/inventory/warehouse/list", Method: "GET"}}, Summary: "新建单 SKU 采购草稿，单价 unitPrice 为字符串，币种 currency 必填，不下单不入库", SupportsDryRun: true, RequiresIdem: true, Req: purchasedto.PurchaseDraftReq{}})
	g.POST("/drafts/remark", h.RevisePurchaseDraft).OpenAPI(web.APIMeta{Domain: "purchase", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/purchase/list", Method: "GET"}, {Path: "/api/inventory/purchase/update", Method: "POST"}}, Summary: "按原备注及 ID 修改采购草稿备注", SupportsDryRun: true, RequiresIdem: true, Req: purchasedto.PurchaseRemarkReq{}})
}
