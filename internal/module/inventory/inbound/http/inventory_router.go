package inventoryhttp

import (
	"context"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	"net/http"

	"go_wp/pkg/platform"
	"go_wp/pkg/web"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryservice "go_wp/internal/module/inventory/service"
	mediacontract "go_wp/internal/module/media/contract"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
)

// setupInventoryRoutes 把库存 API 挂到给定路由组上，只由 Setup 调用。
//
// Service 由应用启动层构造：数据库、工程契约与跨模块端口都在启动层给齐；这里只建
// 句柄、挂路由，不构造 service、不取容器、不做跨模块接线。
func setupInventoryRoutes(api *web.Router, svc inventorycontract.InventoryService,
	project projectcontract.ProjectLister) {
	if api == nil || svc == nil {
		return
	}

	handle := NewHandle(svc)

	g := api.Scene(inventoryErrScene).Group("/inventory")

	g.JSON().GET("/warehouse/list", handle.ListWarehouses).OnSuccess(inventoryenums.MsgListSuccess)
	g.JSON().GET("/warehouse/get", handle.GetWarehouse).OnSuccess(inventoryenums.MsgDetailSuccess)
	g.JSON().POST("/warehouse/create", handle.CreateWarehouse).OnSuccess(inventoryenums.MsgCreateSuccess)
	g.JSON().POST("/warehouse/update", handle.UpdateWarehouse).OnSuccess(inventoryenums.MsgUpdateSuccess)
	g.JSON().POST("/warehouse/delete", handle.DeleteWarehouse).OnSuccess(inventoryenums.MsgDeleteSuccess)

	g.JSON().GET("/stock/list", handle.ListStocks).OnSuccess(inventoryenums.MsgListSuccess)
	g.JSON().GET("/stock/sku", handle.ListStocksBySKU).OnSuccess(inventoryenums.MsgListSuccess)
	g.JSON().GET("/stock/get", handle.GetStock).OnSuccess(inventoryenums.MsgDetailSuccess)
	g.JSON().POST("/stock/ensure", handle.EnsureStock).OnSuccess(inventoryenums.MsgCreateSuccess)

	g.JSON().GET("/stock/alert", handle.StockAlert)

	g.JSON().POST("/stock/change", handle.ChangeStock).OnSuccess(inventoryenums.MsgChangeSuccess)
	g.JSON().POST("/stock/deduct", handle.DeductStock).OnSuccess(inventoryenums.MsgDeductSuccess)
	g.JSON().GET("/movement/list", handle.ListMovements).OnSuccess(inventoryenums.MsgListSuccess)
	g.JSON().GET("/reason/list", handle.ListReasons).OnSuccess(inventoryenums.MsgListSuccess)
	g.JSON().POST("/reason/create", handle.CreateReason).OnSuccess(inventoryenums.MsgCreateSuccess)
	g.JSON().POST("/reason/update", handle.UpdateReason).OnSuccess(inventoryenums.MsgUpdateSuccess)
	g.JSON().POST("/reason/delete", handle.DeleteReason).OnSuccess(inventoryenums.MsgDeleteSuccess)

	transferPages := NewHandle(svc, InventoryPagePorts{Projects: project, Transfers: svc.(inventoryTransferContract)})
	tg := api.Scene(inventoryErrScene).Group("/inventory/transfer")
	tg.JSON().GET("/list", transferPages.InventoryTransferListJSON)
	tg.JSON().GET("/get", transferPages.InventoryTransferDetail)

	tg.JSON().GET("/stock-options", transferPages.InventoryTransferStockOptions)
	tg.SuccessFragment().POST("/create", transferPages.CreateTransfer)
	tg.POST("/approve", transferPages.ApproveTransfer)
	tg.POST("/reject", transferPages.RejectTransfer)
	tg.POST("/ship", transferPages.ShipTransfer)
	tg.POST("/receive", transferPages.ReceiveTransfer)
	tg.POST("/return", transferPages.ReturnTransfer)
	tg.POST("/cancel", transferPages.CancelTransfer)
}

// InventoryDeps 是 inventory 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type InventoryDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	CipherSecret           string
	Media                  mediacontract.MediaService
	VariantOptions         func(ctx context.Context, projectID string) ([]VariantOptionItem, error)
	VariantWarehouseStocks inventorycontract.VariantWarehouseStockPort
}

// InventoryModule 是 inventory 模块的装配结果：Service 供其他模块共享。
type InventoryModule struct {
	Service *inventoryservice.Service

	platform       *platform.Platform
	projects       projectcontract.ProjectReader
	variantOptions func(ctx context.Context, projectID string) ([]VariantOptionItem, error)
}

// NewInventoryModule 构造 inventory 服务；商品侧端口由 Link 在商品就位后接入。
func NewInventoryModule(d InventoryDeps) *InventoryModule {
	return &InventoryModule{
		Service:        inventoryservice.NewService(d.Platform.DB, d.Projects, d.CipherSecret, d.Media),
		platform:       d.Platform,
		projects:       d.Projects,
		variantOptions: d.VariantOptions,
	}
}

// Link 接齐 inventory 的晚接端口与页面读口。
func (m *InventoryModule) Link(d InventoryDeps) {
	if d.VariantOptions != nil {
		m.variantOptions = d.VariantOptions
	}
	m.Service.Link(inventoryservice.InventoryLinkDeps{
		VariantWarehouseStocks: d.VariantWarehouseStocks,
	})
}

// Setup 是 inventory 模块唯一出口：API 与后台页面都在这里一次挂完。
func (m *InventoryModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupInventoryRoutes(p.API, m.Service, m.projects)
	setupInventoryOpenAPI(p.OpenAPI, m.Service)
	setupInventoryPages(p.AdminPages, m.Service, m.projects, m.variantOptions)
}

// setupInventoryPages 挂库存后台页面；它只由 Setup 调用。
func setupInventoryPages(pages *web.Router, svc inventorycontract.InventoryService,
	project projectcontract.ProjectLister,
	variantOptions func(ctx context.Context, projectID string) ([]VariantOptionItem, error)) {
	if pages == nil {
		return
	}
	pages = pages.Scene(inventoryErrScene)

	inventoryPages := NewHandle(svc, InventoryPagePorts{Projects: project, VariantOptions: variantOptions})

	mw.GuardPageAs(pages.GET("/inventory/adjust", inventoryPages.InventoryAdjustPage).Fragment().Name("admin.inventory.adjust"), "/api/inventory/stock/change", http.MethodPost)
	pages.GET("/inventory/adjust/batch", mw.PageAuthzAs("/api/inventory/stock/change", http.MethodPost), inventoryPages.InventoryBatchAdjustPage).Fragment().Name("admin.inventory.adjustBatch")
	mw.GuardPageAs(pages.GET("/inventory/stock", inventoryPages.InventoryStockDetailPage).Name("admin.inventory.stock"), "/api/inventory/stock/change", http.MethodPost)

	pages.GET("/inventory/warehouses", mw.PageAuthz("/api/inventory/warehouse/list"), inventoryPages.InventoryWarehousesPage).Name("admin.inventory.warehouses")
	pages.GET("/inventory/warehouses/new", mw.PageAuthzAs("/api/inventory/warehouse/create", "POST"), inventoryPages.InventoryWarehouseNewPage).Fragment().Name("admin.inventory.warehousesNew")
	pages.GET("/inventory/warehouses/edit", mw.PageAuthzAs("/api/inventory/warehouse/update", "POST"), inventoryPages.InventoryWarehouseEditPage).Fragment().Name("admin.inventory.warehousesEdit")

	pages.GET("/inventory/reasons", mw.PageAuthz("/api/inventory/reason/list"), inventoryPages.InventoryReasonsPage).Page().Name("admin.inventory.reasons")
	pages.GET("/inventory/reasons/new", mw.PageAuthzAs("/api/inventory/reason/create", "POST"), inventoryPages.InventoryReasonNewPage).Fragment().Name("admin.inventory.reasonsNew")
	pages.GET("/inventory/reasons/edit", mw.PageAuthzAs("/api/inventory/reason/update", "POST"), inventoryPages.InventoryReasonEditPage).Fragment().Name("admin.inventory.reasonsEdit")

	pages.Page().GET("/inventory/skus", mw.PageAuthz("/api/inventory/stock/list"), inventoryPages.InventoryStockSKUsWithBatchesPage).Name("admin.inventory.skus")
	pages.JSON().GET("/inventory/batches/options", mw.CasbinMiddlewareForPathAs("/api/inventory/stock/list", http.MethodGet), inventoryPages.BatchOptionsJSON).Name("admin.inventory.batchesOptions")
	pages.GET("/inventory/batches/drawer", mw.PageAuthz("/api/inventory/stock/list"), inventoryPages.InventoryBatchDrawerPage).Fragment().Name("admin.inventory.batchesDrawer")
	pages.Page().GET("/inventory/reconcile", mw.PageAuthz("/api/inventory/stock/list"), inventoryPages.InventoryReconcilePage).Name("admin.inventory.reconcile")
	pages.POST("/inventory/reconcile/repair", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.RepairBatchMismatch).Name("admin.inventory.reconcileRepair")
	pages.Stream().GET("/inventory/skus/export", web.NoStore, mw.PageAuthz("/api/inventory/stock/list"), inventoryPages.InventoryStockSKUsExport).Name("admin.inventory.skusExport")
	pages.GET("/inventory/skus/new", mw.PageAuthzAs("/api/inventory/stock/ensure", "POST"), inventoryPages.InventoryStockSKUNewPage).Fragment().Name("admin.inventory.skusNew")
	pages.GET("/inventory/skus/edit", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), inventoryPages.InventoryStockSKUEditPage).Fragment().Name("admin.inventory.skusEdit")

	pages.Page().GET("/inventory/movements", mw.PageAuthz("/api/inventory/movement/list"), inventoryPages.InventoryMovementsPage).Name("admin.inventory.movements")

	setupInventoryBatchImportPages(pages, inventoryPages)
	setupInventoryWritePages(pages, inventoryPages)

	setupInventoryTransferPages(pages, svc, project, inventoryPages)
}

// setupInventoryBatchImportPages 挂 Excel 批量更新库存的四段页面端点。
// 拆出来只为让 setupInventoryPages 留在控制器方法长度上限内，装配语义不变。
func setupInventoryBatchImportPages(pages *web.Router, inventoryPages *Handle) {
	// Excel 批量更新库存：预览出核对表（宽抽屉），提交整批同一事务。
	// 两个端点都是 HTML 片段（HTMX 两步），因此跟本模块其它写端点一样挂在 /admin 下。
	// 第一步：选目标仓 + 从媒体库选表格（抽屉片段）。
	pages.GET("/inventory/skus/batch-import/new",
		mw.PageAuthzAs("/api/inventory/stock/change", "POST"),
		inventoryPages.InventoryStockImportForm).Fragment().Name("admin.inventory.skusBatchImportNew")
	// 预览只读查询（GET + Query）；提交才写库（POST + JSON）。
	pages.Stream().GET("/inventory/skus/batch-import/template",
		web.NoStore,
		mw.PageAuthzAs("/api/inventory/stock/list", "GET"),
		inventoryPages.InventoryStockImportTemplate).Name("admin.inventory.skusBatchImportTemplate")

	pages.GET("/inventory/skus/batch-import/preview",
		mw.PageAuthzAs("/api/inventory/stock/change", "POST"),
		inventoryPages.InventoryStockImportPreview).Fragment().Name("admin.inventory.skusBatchImportPreview")
	pages.POST("/inventory/skus/batch-import/commit",
		mw.CasbinMiddlewareForPath("/api/inventory/stock/change"),
		inventoryPages.InventoryStockImportCommit).Name("admin.inventory.skusBatchImportCommit")
}

// setupInventoryWritePages 挂仓库 / 库存 / 原因字典的写端点。
func setupInventoryWritePages(pages *web.Router, inventoryPages *Handle) {
	pages.POST("/inventory/warehouse/create", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/create"), inventoryPages.InventoryWarehouseCreate).Name("admin.inventory.warehouseCreate")
	pages.POST("/inventory/warehouse/update", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), inventoryPages.InventoryWarehouseUpdate).Name("admin.inventory.warehouseUpdate")
	pages.POST("/inventory/warehouse/default", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), inventoryPages.InventoryWarehouseDefault).Name("admin.inventory.warehouseDefault")
	pages.POST("/inventory/warehouse/delete", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/delete"), inventoryPages.InventoryWarehouseDelete).Name("admin.inventory.warehouseDelete")
	pages.POST("/inventory/warehouses/bulk-delete", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/delete"), inventoryPages.InventoryWarehousesBulkDelete).Name("admin.inventory.warehousesBulkDelete")

	pages.POST("/inventory/stock/change", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockChange).Name("admin.inventory.stockChange")
	pages.POST("/inventory/stock/batch-change", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockBatchChange).Name("admin.inventory.stockBatchChange")
	pages.POST("/inventory/external-sku", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryExternalSKUUpdate).Name("admin.inventory.externalSku")
	pages.POST("/inventory/stock/tracking", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockTrackingUpdate).Name("admin.inventory.stockTracking")
	pages.POST("/inventory/stock/create", mw.CasbinMiddlewareForPath("/api/inventory/stock/ensure"), inventoryPages.InventoryStockCreate).Name("admin.inventory.stockCreate")
	pages.POST("/inventory/stock/update", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockUpdate).Name("admin.inventory.stockUpdate")
	pages.POST("/inventory/stock/status", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockStatus).Name("admin.inventory.stockStatus")
	pages.POST("/inventory/skus/bulk-alert-threshold", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockBulkAlertThreshold).Name("admin.inventory.skusBulkAlertThreshold")

	pages.POST("/inventory/reason/create", mw.CasbinMiddlewareForPath("/api/inventory/reason/create"), inventoryPages.InventoryReasonCreate).Name("admin.inventory.reasonCreate")
	pages.POST("/inventory/reason/update", mw.CasbinMiddlewareForPath("/api/inventory/reason/update"), inventoryPages.InventoryReasonUpdate).Name("admin.inventory.reasonUpdate")
	pages.POST("/inventory/reason/delete", mw.CasbinMiddlewareForPath("/api/inventory/reason/delete"), inventoryPages.InventoryReasonDelete).Name("admin.inventory.reasonDelete")
	pages.POST("/inventory/reasons/bulk-status", mw.CasbinMiddlewareForPath("/api/inventory/reason/update"), inventoryPages.InventoryReasonsBulkStatus).Name("admin.inventory.reasonsBulkStatus")
	pages.POST("/inventory/reasons/bulk-delete", mw.CasbinMiddlewareForPath("/api/inventory/reason/delete"), inventoryPages.InventoryReasonsBulkDelete).Name("admin.inventory.reasonsBulkDelete")
}

// setupInventoryTransferPages 挂调拨、出入库与库存设置页面。
func setupInventoryTransferPages(pages *web.Router, svc inventorycontract.InventoryService,
	project projectcontract.ProjectLister, inventoryPages *Handle) {
	transferPages := NewHandle(svc, InventoryPagePorts{Projects: project, Transfers: svc.(inventoryTransferContract), Warehouses: inventoryPages.listWarehouses})
	skuPages := &skuCatalogHandle{svc: svc, projects: project}
	pages.GET("/inventory/cost-reval/new", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), skuPages.CostRevalForm).Fragment().Name("admin.inventory.costRevalNew")
	pages.POST("/inventory/cost-reval", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), skuPages.CostRevalSubmit).Name("admin.inventory.costReval")
	pages.GET("/inventory/alerts", mw.PageAuthz("/api/inventory/stock/list"), skuPages.InventoryAlertsPage).Name("admin.inventory.alerts")
	pages.GET("/inventory/settings", mw.PageAuthz("/api/inventory/warehouse/list"), skuPages.InventorySettingsPage).Name("admin.inventory.settings")
	pages.POST("/inventory/settings/save", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), skuPages.InventorySettingsSave).Name("admin.inventory.settingsSave")

	outboundPages := &inventoryOutboundHandle{svc: svc, projects: project}
	pages.GET("/inventory/outbound", mw.PageAuthz("/admin/inventory/outbound"), outboundPages.PendingOutboundPage).Name("admin.inventory.outbound")
	pages.GET("/inventory/return-inbound", mw.PageAuthz("/admin/inventory/return-inbound"), outboundPages.ReturnInboundPage).Name("admin.inventory.returnInbound")
	pages.GET("/inventory/outbound/ship-form", mw.PageAuthzAs("/api/inventory/outbound/ship", "POST"), outboundPages.OutboundShipForm).Fragment().Name("admin.inventory.outboundShipForm")
	pages.POST("/inventory/outbound/ship", mw.CasbinMiddlewareForPath("/api/inventory/outbound/ship"), outboundPages.ShipOutbound).Name("admin.inventory.outboundShip")
	pages.POST("/inventory/outbound/reverse", mw.CasbinMiddlewareForPath("/api/inventory/outbound/ship"), outboundPages.ReverseOutbound).Name("admin.inventory.outboundReverse")
	// 只读详情挂在两个列表页各自的授权下：从哪个页面点开，就按那个页面的权限判。
	pages.GET("/inventory/outbound/detail", mw.PageAuthz("/admin/inventory/outbound"), outboundPages.OutboundDetailForm).Fragment().Name("admin.inventory.outboundDetail")
	pages.GET("/inventory/return-inbound/detail", mw.PageAuthz("/admin/inventory/return-inbound"), outboundPages.ReturnInboundDetailForm).Fragment().Name("admin.inventory.returnInboundDetail")
	pages.GET("/inventory/return-inbound/receive-form", mw.PageAuthzAs("/api/inventory/return-inbound/receive", "POST"), outboundPages.ReturnInboundReceiveForm).Fragment().Name("admin.inventory.returnInboundReceiveForm")
	pages.POST("/inventory/return-inbound/receive", mw.CasbinMiddlewareForPath("/api/inventory/return-inbound/receive"), outboundPages.ReceiveReturnInbound).Name("admin.inventory.returnInboundReceive")

	pages.Page().GET("/inventory/transfers", mw.PageAuthz("/api/inventory/transfer/list"), transferPages.InventoryTransfersPage).Name("admin.inventory.transfers")
	pages.GET("/inventory/transfers/detail", mw.PageAuthz("/api/inventory/transfer/get"), transferPages.InventoryTransferDetailPage).Name("admin.inventory.transfersDetail")
	pages.GET("/inventory/transfers/new", mw.PageAuthzAs("/api/inventory/transfer/create", "POST"), transferPages.InventoryTransferNewPage).Fragment().Name("admin.inventory.transfersNew")
	setupTransferActionDrawers(pages, transferPages)
	pages.POST("/inventory/transfers/bulk-approve", mw.CasbinMiddlewareForPath("/api/inventory/transfer/approve"), transferPages.InventoryTransfersBulkApprove).Name("admin.inventory.transfersBulkApprove")
	pages.POST("/inventory/transfers/bulk-cancel", mw.CasbinMiddlewareForPath("/api/inventory/transfer/cancel"), transferPages.InventoryTransfersBulkCancel).Name("admin.inventory.transfersBulkCancel")
}

// 每个抽屉按对应动作授权，打开前还必须具备调拨单读取权限。
func setupTransferActionDrawers(pages *web.Router, h *Handle) {
	read := mw.CasbinMiddlewareForPathAs("/api/inventory/transfer/get", http.MethodGet)
	pages.GET("/inventory/transfers/action/approve",
		mw.CasbinMiddlewareForPathAs("/api/inventory/transfer/approve", http.MethodPost), read,
		h.transferActionPage("approve")).Fragment().Name("admin.inventory.transfers.action.approve")
	pages.GET("/inventory/transfers/action/reject",
		mw.CasbinMiddlewareForPathAs("/api/inventory/transfer/reject", http.MethodPost), read,
		h.transferActionPage("reject")).Fragment().Name("admin.inventory.transfers.action.reject")
	pages.GET("/inventory/transfers/action/ship",
		mw.CasbinMiddlewareForPathAs("/api/inventory/transfer/ship", http.MethodPost), read,
		h.transferActionPage("ship")).Fragment().Name("admin.inventory.transfers.action.ship")
	pages.GET("/inventory/transfers/action/receive",
		mw.CasbinMiddlewareForPathAs("/api/inventory/transfer/receive", http.MethodPost), read,
		h.transferActionPage("receive")).Fragment().Name("admin.inventory.transfers.action.receive")
	pages.GET("/inventory/transfers/action/return",
		mw.CasbinMiddlewareForPathAs("/api/inventory/transfer/return", http.MethodPost), read,
		h.transferActionPage("return")).Fragment().Name("admin.inventory.transfers.action.return")
}

// RegisterTaskHandlers 注册库存异步任务消费者（由组合根统一调用）。
func (m *InventoryModule) RegisterTaskHandlers() {
	if m != nil && m.Service != nil {
		m.Service.RegisterTaskHandlers()
	}
}

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// setting_audit_logs 等跨模块共享表不在此声明（一张表只能有一个属主）。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "inventory",
		Tables: []string{
			"inventory_change_reasons",
			"inventory_cost_revaluations",
			"inventory_settings",
			"inventory_skus",
			"inventory_stock_movements",
			"inventory_stock_movements_default",
			"inventory_stocks",
			"inventory_reservations",
			"inventory_transfer_attachments",
			"inventory_transfer_items",
			"inventory_transfers",
			"inventory_warehouses",
			// 阶段 E：仓库出库单 / 退货入库单（source_ref 与订单交互）。
			"inventory_outbound_orders",
			"inventory_outbound_order_items",
			"inventory_return_inbounds",
			"inventory_return_inbound_items",
			"inventory_batches",
			"inventory_batch_allocations",
			"inventory_cost_adjustments",
		},
		I18nShards: []string{"inventory"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *InventoryModule) ModuleManifest() modulekit.Manifest { return Manifest() }

func setupInventoryOpenAPI(api *web.Router, svc *inventoryservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := &inventoryOpenAPIHandle{svc: svc}
	g := api.Group("/inventory")
	g.GET("/warehouses", h.WarehouseCatalog).OpenAPI(web.APIMeta{Domain: "inventory", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/warehouse/list", Method: "GET"}}, Summary: "查询工程仓库编码、状态、是否可售及默认仓", Query: inventorydto.WarehouseQuery{}})
	g.GET("/stocks", h.StockCatalog).OpenAPI(web.APIMeta{Domain: "inventory", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/stock/list", Method: "GET"}}, Summary: "按仓库、SKU 分页查询可用、预留和实物数量，每页 30 条", Query: inventorydto.StockQuery{}})
	g.GET("/alerts", h.StockAlert).OpenAPI(web.APIMeta{Domain: "inventory", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/stock/alert", Method: "GET"}}, Summary: "查询工程库存预警与缺货统计", Query: inventorydto.WarehouseQuery{}})
	g.POST("/warehouses", h.CreateSelfWarehouse).OpenAPI(web.APIMeta{Domain: "inventory", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/warehouse/create", Method: "POST"}}, Summary: "新建自营可售仓库，首仓自动成为默认仓", SupportsDryRun: true, RequiresIdem: true, Req: inventorydto.WarehouseCreate{}})
	g.POST("/warehouses/rename", h.RenameWarehouse).OpenAPI(web.APIMeta{Domain: "inventory", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/warehouse/list", Method: "GET"}, {Path: "/api/inventory/warehouse/update", Method: "POST"}}, Summary: "按原名和 ID 修改仓库名称，不变更仓库编码和配置", SupportsDryRun: true, RequiresIdem: true, Req: inventorydto.WarehouseRename{}})
	g.POST("/transfers", h.RequestTransfer).OpenAPI(web.APIMeta{Domain: "inventory", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/inventory/transfer/create", Method: "POST"}, {Path: "/api/inventory/stock/list", Method: "GET"}, {Path: "/api/inventory/warehouse/list", Method: "GET"}}, Summary: "申请单项库存调拨，待审批，不直接扣减库存", SupportsDryRun: true, RequiresIdem: true, Req: inventorydto.TransferRequest{}})
}
