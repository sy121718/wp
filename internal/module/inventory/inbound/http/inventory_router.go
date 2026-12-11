package inventoryhttp

import (
	"net/http"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorymcp "go_wp/internal/module/inventory/inbound/mcp"
	inventorytasks "go_wp/internal/module/inventory/inbound/tasks"
	inventoryservice "go_wp/internal/module/inventory/service"
	mediacontract "go_wp/internal/module/media/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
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

	g := api.Group("/inventory")

	g.JSON().GET("/warehouse/list", handle.ListWarehouses)
	g.JSON().GET("/warehouse/get", handle.GetWarehouse)
	g.JSON().POST("/warehouse/create", handle.CreateWarehouse)
	g.JSON().POST("/warehouse/update", handle.UpdateWarehouse)
	g.JSON().POST("/warehouse/delete", handle.DeleteWarehouse)

	g.JSON().GET("/stock/list", handle.ListStocks)
	g.JSON().GET("/stock/sku", handle.ListStocksBySKU)
	g.JSON().GET("/stock/get", handle.GetStock)
	g.JSON().POST("/stock/ensure", handle.EnsureStock)

	g.JSON().GET("/stock/alert", handle.StockAlert)

	g.JSON().POST("/stock/change", handle.ChangeStock)
	g.JSON().POST("/stock/deduct", handle.DeductStock)
	g.JSON().GET("/movement/list", handle.ListMovements)
	g.JSON().GET("/reason/list", handle.ListReasons)
	g.JSON().POST("/reason/create", handle.CreateReason)
	g.JSON().POST("/reason/update", handle.UpdateReason)
	g.JSON().POST("/reason/delete", handle.DeleteReason)

	transferPages := NewHandle(svc, InventoryPagePorts{Projects: project, Transfers: svc.(inventoryTransferContract)})
	tg := api.Group("/inventory/transfer")
	tg.JSON().GET("/list", transferPages.InventoryTransferListJSON)
	tg.JSON().GET("/get", transferPages.InventoryTransferDetail)

	tg.JSON().GET("/stock-options", transferPages.InventoryTransferStockOptions)
	tg.Fragment().POST("/create", transferPages.CreateTransfer)
	tg.Fragment().POST("/approve", transferPages.ApproveTransfer)
	tg.Fragment().POST("/reject", transferPages.RejectTransfer)
	tg.Fragment().POST("/ship", transferPages.ShipTransfer)
	tg.Fragment().POST("/receive", transferPages.ReceiveTransfer)
	tg.Fragment().POST("/cancel", transferPages.CancelTransfer)
}

// RegisterInventoryTools 注册库存工具：查询 / 变动原因 / 写工具。
// 写工具的幂等存储由应用启动层交出。
func RegisterInventoryTools(tools *mcp.Registry, idem mcp.IdempotencyStore,
	svc inventorycontract.InventoryService) {
	if tools == nil || svc == nil {
		return
	}
	if stockTools, err := inventorymcp.Tools(svc); err != nil {
		panic("库存工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(stockTools...); err != nil {
		panic("库存工具注册失败：" + err.Error())
	}

	stockWriter, ok := svc.(inventorycontract.StockWriter)
	if !ok {
		panic("库存模块未实现写工具所需的 ChangeStock，装配缺陷")
	}
	if stockWriteTools, err := inventorymcp.WriteTools(stockWriter, svc, idem); err != nil {
		panic("库存写工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(stockWriteTools...); err != nil {
		panic("库存写工具注册失败：" + err.Error())
	}

	reasonWriter, ok := svc.(inventorycontract.ReasonWriter)
	if !ok {
		panic("库存模块未实现写工具所需的变动原因能力，装配缺陷")
	}
	if reasonTools, err := inventorymcp.ReasonTools(reasonWriter); err != nil {
		panic("变动原因工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(reasonTools...); err != nil {
		panic("变动原因工具注册失败：" + err.Error())
	}
}

// InventoryDeps 是 inventory 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type InventoryDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	CipherSecret           string
	Media                  mediacontract.MediaService
	Products               productcontract.VariantOptionsReader
	VariantWarehouseStocks productcontract.VariantWarehouseStockPort
}

// InventoryModule 是 inventory 模块的装配结果：Service 供其他模块共享。
type InventoryModule struct {
	Service *inventoryservice.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
	products productcontract.VariantOptionsReader
}

// NewInventoryModule 构造 inventory 服务；商品侧端口由 Link 在商品就位后接入。
func NewInventoryModule(d InventoryDeps) *InventoryModule {
	return &InventoryModule{
		Service:  inventoryservice.NewService(d.Platform.DB, d.Projects, d.CipherSecret, d.Media),
		platform: d.Platform, projects: d.Projects,
		products: d.Products,
	}
}

// Link 接齐 inventory 的晚接端口与页面读口。
func (m *InventoryModule) Link(d InventoryDeps) {
	if d.Products != nil {
		m.products = d.Products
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
	setupInventoryPages(p.AdminPages, m.Service, m.projects, m.products)
	if p.Tools != nil {
		m.RegisterTools(p.Tools, p.Idem)
	}
}

// setupInventoryPages 挂库存后台页面；它只由 Setup 调用。
func setupInventoryPages(pages *web.Router, svc inventorycontract.InventoryService,
	project projectcontract.ProjectLister, products productcontract.VariantOptionsReader) {
	if pages == nil {
		return
	}

	inventoryPages := NewHandle(svc, InventoryPagePorts{Projects: project, Products: products})

	pages.Page().GET("/inventory", mw.PageAuthz("/api/inventory/warehouse/list"), inventoryPages.InventoryPage).Name("admin.inventory.index")
	pages.Fragment().GET("/inventory/adjust", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), inventoryPages.InventoryAdjustPage).Name("admin.inventory.adjust")
	pages.Page().GET("/inventory/stock", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), inventoryPages.InventoryStockDetailPage).Name("admin.inventory.stock")

	pages.Page().GET("/inventory/warehouses", mw.PageAuthz("/api/inventory/warehouse/list"), inventoryPages.InventoryWarehousesPage).Name("admin.inventory.warehouses")
	pages.Fragment().GET("/inventory/warehouses/new", mw.PageAuthzAs("/api/inventory/warehouse/create", "POST"), inventoryPages.InventoryWarehouseNewPage).Name("admin.inventory.warehousesNew")
	pages.Fragment().GET("/inventory/warehouses/edit", mw.PageAuthzAs("/api/inventory/warehouse/update", "POST"), inventoryPages.InventoryWarehouseEditPage).Name("admin.inventory.warehousesEdit")

	pages.Page().GET("/inventory/reasons", mw.PageAuthz("/api/inventory/reason/list"), inventoryPages.InventoryReasonsPage).Name("admin.inventory.reasons")
	pages.Fragment().GET("/inventory/reasons/new", mw.PageAuthzAs("/api/inventory/reason/create", "POST"), inventoryPages.InventoryReasonNewPage).Name("admin.inventory.reasonsNew")
	pages.Fragment().GET("/inventory/reasons/edit", mw.PageAuthzAs("/api/inventory/reason/update", "POST"), inventoryPages.InventoryReasonEditPage).Name("admin.inventory.reasonsEdit")

	pages.Page().GET("/inventory/skus", mw.PageAuthz("/api/inventory/stock/list"), inventoryPages.InventoryStockSKUsPage).Name("admin.inventory.skus")
	pages.Fragment().GET("/inventory/skus/new", mw.PageAuthzAs("/api/inventory/stock/ensure", "POST"), inventoryPages.InventoryStockSKUNewPage).Name("admin.inventory.skusNew")
	pages.Fragment().GET("/inventory/skus/edit", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), inventoryPages.InventoryStockSKUEditPage).Name("admin.inventory.skusEdit")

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
	pages.Fragment().GET("/inventory/skus/batch-import/new",
		mw.PageAuthzAs("/api/inventory/stock/change", "POST"),
		inventoryPages.InventoryStockImportForm).Name("admin.inventory.skusBatchImportNew")
	// 预览只读查询（GET + ParseQuery）；提交才写库（POST + ParseJSON）。
	pages.Fragment().GET("/inventory/skus/batch-import/template",
		mw.PageAuthz("/admin/inventory"),
		inventoryPages.InventoryStockImportTemplate).Name("admin.inventory.skusBatchImportTemplate")

	pages.Fragment().GET("/inventory/skus/batch-import/preview",
		mw.PageAuthzAs("/api/inventory/stock/change", "POST"),
		inventoryPages.InventoryStockImportPreview).Name("admin.inventory.skusBatchImportPreview")
	pages.Fragment().POST("/inventory/skus/batch-import/commit",
		mw.CasbinMiddlewareForPath("/api/inventory/stock/change"),
		inventoryPages.InventoryStockImportCommit).Name("admin.inventory.skusBatchImportCommit")
}

// setupInventoryWritePages 挂仓库 / 库存 / 原因字典的写端点。
func setupInventoryWritePages(pages *web.Router, inventoryPages *Handle) {
	pages.Fragment().POST("/inventory/warehouse/create", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/create"), inventoryPages.InventoryWarehouseCreate).Name("admin.inventory.warehouseCreate")
	pages.Fragment().POST("/inventory/warehouse/update", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), inventoryPages.InventoryWarehouseUpdate).Name("admin.inventory.warehouseUpdate")
	pages.Fragment().POST("/inventory/warehouse/default", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), inventoryPages.InventoryWarehouseDefault).Name("admin.inventory.warehouseDefault")
	pages.Fragment().POST("/inventory/warehouse/delete", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/delete"), inventoryPages.InventoryWarehouseDelete).Name("admin.inventory.warehouseDelete")
	pages.Fragment().POST("/inventory/warehouses/bulk-delete", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/delete"), inventoryPages.InventoryWarehousesBulkDelete).Name("admin.inventory.warehousesBulkDelete")

	pages.Fragment().POST("/inventory/stock/change", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockChange).Name("admin.inventory.stockChange")
	pages.Fragment().POST("/inventory/external-sku", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryExternalSKUUpdate).Name("admin.inventory.externalSku")
	pages.Fragment().POST("/inventory/stock/tracking", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockTrackingUpdate).Name("admin.inventory.stockTracking")
	pages.Fragment().POST("/inventory/stock/create", mw.CasbinMiddlewareForPath("/api/inventory/stock/ensure"), inventoryPages.InventoryStockCreate).Name("admin.inventory.stockCreate")
	pages.Fragment().POST("/inventory/stock/update", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockUpdate).Name("admin.inventory.stockUpdate")
	pages.Fragment().POST("/inventory/stock/status", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockStatus).Name("admin.inventory.stockStatus")
	pages.Fragment().POST("/inventory/skus/bulk-alert-threshold", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), inventoryPages.InventoryStockBulkAlertThreshold).Name("admin.inventory.skusBulkAlertThreshold")

	pages.Fragment().POST("/inventory/reason/create", mw.CasbinMiddlewareForPath("/api/inventory/reason/create"), inventoryPages.InventoryReasonCreate).Name("admin.inventory.reasonCreate")
	pages.Fragment().POST("/inventory/reason/update", mw.CasbinMiddlewareForPath("/api/inventory/reason/update"), inventoryPages.InventoryReasonUpdate).Name("admin.inventory.reasonUpdate")
	pages.Fragment().POST("/inventory/reason/delete", mw.CasbinMiddlewareForPath("/api/inventory/reason/delete"), inventoryPages.InventoryReasonDelete).Name("admin.inventory.reasonDelete")
	pages.Fragment().POST("/inventory/reasons/bulk-status", mw.CasbinMiddlewareForPath("/api/inventory/reason/update"), inventoryPages.InventoryReasonsBulkStatus).Name("admin.inventory.reasonsBulkStatus")
	pages.Fragment().POST("/inventory/reasons/bulk-delete", mw.CasbinMiddlewareForPath("/api/inventory/reason/delete"), inventoryPages.InventoryReasonsBulkDelete).Name("admin.inventory.reasonsBulkDelete")
}

// setupInventoryTransferPages 挂调拨与批量导入页面。
// 拆出来只为让两个装配函数都留在控制器方法长度上限内；装配语义与主函数一致。
func setupInventoryTransferPages(pages *web.Router, svc inventorycontract.InventoryService,
	project projectcontract.ProjectLister, inventoryPages *Handle) {
	transferPages := NewHandle(svc, InventoryPagePorts{Projects: project, Transfers: svc.(inventoryTransferContract), Warehouses: inventoryPages.listWarehouses})
	skuPages := &skuCatalogHandle{svc: svc, projects: project}
	pages.Page().GET("/inventory/skus-catalog", mw.PageAuthz("/api/inventory/stock/list"), skuPages.InventorySKUCatalogPage).Name("admin.inventory.skusCatalog")
	pages.Fragment().GET("/inventory/skus-catalog/new", mw.PageAuthzAs("/api/inventory/stock/ensure", "POST"), skuPages.SKUCatalogNew).Name("admin.inventory.skusCatalogNew")
	pages.Fragment().POST("/inventory/skus-catalog/create", mw.CasbinMiddlewareForPath("/api/inventory/stock/ensure"), skuPages.SKUCatalogCreate).Name("admin.inventory.skusCatalogCreate")
	pages.Fragment().GET("/inventory/skus-catalog/edit", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), skuPages.SKUCatalogEdit).Name("admin.inventory.skusCatalogEdit")
	pages.Fragment().POST("/inventory/skus-catalog/update", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), skuPages.SKUCatalogUpdate).Name("admin.inventory.skusCatalogUpdate")
	pages.Fragment().POST("/inventory/skus-catalog/bulk-delete", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), skuPages.SKUCatalogBulkDelete).Name("admin.inventory.skusCatalogBulkDelete")
	pages.Fragment().GET("/inventory/cost-reval/new", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), skuPages.CostRevalForm).Name("admin.inventory.costRevalNew")
	pages.Fragment().POST("/inventory/cost-reval", mw.CasbinMiddlewareForPath("/api/inventory/stock/change"), skuPages.CostRevalSubmit).Name("admin.inventory.costReval")
	pages.Page().GET("/inventory/alerts", mw.PageAuthz("/api/inventory/stock/list"), skuPages.InventoryAlertsPage).Name("admin.inventory.alerts")
	pages.Page().GET("/inventory/settings", mw.PageAuthz("/api/inventory/warehouse/list"), skuPages.InventorySettingsPage).Name("admin.inventory.settings")
	pages.Fragment().POST("/inventory/settings/save", mw.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), skuPages.InventorySettingsSave).Name("admin.inventory.settingsSave")

	outboundPages := &inventoryOutboundHandle{svc: svc, projects: project}
	pages.Page().GET("/inventory/outbound", mw.PageAuthz("/admin/inventory/outbound"), outboundPages.PendingOutboundPage).Name("admin.inventory.outbound")
	pages.Page().GET("/inventory/return-inbound", mw.PageAuthz("/admin/inventory/return-inbound"), outboundPages.ReturnInboundPage).Name("admin.inventory.returnInbound")
	pages.Fragment().GET("/inventory/outbound/ship-form", mw.PageAuthzAs("/api/inventory/outbound/ship", "POST"), outboundPages.OutboundShipForm).Name("admin.inventory.outboundShipForm")
	pages.Fragment().POST("/inventory/outbound/ship", mw.CasbinMiddlewareForPath("/api/inventory/outbound/ship"), outboundPages.ShipOutbound).Name("admin.inventory.outboundShip")
	// 只读详情挂在两个列表页各自的授权下：从哪个页面点开，就按那个页面的权限判。
	pages.Fragment().GET("/inventory/outbound/detail", mw.PageAuthz("/admin/inventory/outbound"), outboundPages.OutboundDetailForm).Name("admin.inventory.outboundDetail")
	pages.Fragment().GET("/inventory/return-inbound/detail", mw.PageAuthz("/admin/inventory/return-inbound"), outboundPages.OutboundDetailForm).Name("admin.inventory.returnInboundDetail")
	pages.Fragment().GET("/inventory/return-inbound/receive-form", mw.PageAuthzAs("/api/inventory/return-inbound/receive", "POST"), outboundPages.ReturnInboundReceiveForm).Name("admin.inventory.returnInboundReceiveForm")
	pages.Fragment().POST("/inventory/return-inbound/receive", mw.CasbinMiddlewareForPath("/api/inventory/return-inbound/receive"), outboundPages.ReceiveReturnInbound).Name("admin.inventory.returnInboundReceive")

	pages.Page().GET("/inventory/transfers", mw.PageAuthz("/api/inventory/transfer/list"), transferPages.InventoryTransfersPage).Name("admin.inventory.transfers")
	pages.Page().GET("/inventory/transfers/detail", mw.PageAuthz("/api/inventory/transfer/get"), transferPages.InventoryTransferDetailPage).Name("admin.inventory.transfersDetail")
	pages.Fragment().GET("/inventory/transfers/new", mw.PageAuthzAs("/api/inventory/transfer/create", "POST"), transferPages.InventoryTransferNewPage).Name("admin.inventory.transfersNew")
	pages.Fragment().GET("/inventory/transfers/action/:action",
		mw.CasbinMiddlewareForPathAs("/api/inventory/transfer/get", http.MethodGet),
		transferPages.InventoryTransferActionPage).Name("admin.inventory.transfersActionAction")
	pages.Fragment().POST("/inventory/transfers/bulk-approve", mw.CasbinMiddlewareForPath("/api/inventory/transfer/approve"), transferPages.InventoryTransfersBulkApprove).Name("admin.inventory.transfersBulkApprove")
	pages.Fragment().POST("/inventory/transfers/bulk-cancel", mw.CasbinMiddlewareForPath("/api/inventory/transfer/cancel"), transferPages.InventoryTransfersBulkCancel).Name("admin.inventory.transfersBulkCancel")
}

// Tasks 交出仓库的后台循环（夜间 SKU 出库汇总）。
func (m *InventoryModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil || m.Service == nil {
		return nil
	}
	return inventorytasks.Tasks(m.Service)
}

// RegisterTools 把 inventory 的 MCP 工具注册到应用工具表。
func (m *InventoryModule) RegisterTools(tools *mcp.Registry, idem mcp.IdempotencyStore) {
	RegisterInventoryTools(tools, idem, m.Service)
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
			"inventory_transfer_attachments",
			"inventory_transfer_items",
			"inventory_transfers",
			"inventory_warehouses",
			// 阶段 E：仓库出库单 / 退货入库单（source_ref 与订单交互）。
			"inventory_outbound_orders",
			"inventory_outbound_order_items",
			"inventory_return_inbounds",
			"inventory_return_inbound_items",
		},
		I18nShards: []string{"inventory"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *InventoryModule) ModuleManifest() modulekit.Manifest { return Manifest() }
