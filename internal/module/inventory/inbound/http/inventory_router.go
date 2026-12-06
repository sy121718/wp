package inventoryhttp

import (
	"net/http"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorymcp "go_wp/internal/module/inventory/inbound/mcp"
	inventorytasks "go_wp/internal/module/inventory/inbound/tasks"
	inventoryservice "go_wp/internal/module/inventory/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	pageview "go_wp/pkg/view"
)

// setupInventoryRoutes 把库存 API 挂到给定路由组上，只由 Setup 调用。
//
// Service 由应用启动层构造：数据库、工程契约与跨模块端口都在启动层给齐；这里只建
// 句柄、挂路由，不构造 service、不取容器、不做跨模块接线。
func setupInventoryRoutes(api *mw.RouteGroup, svc inventorycontract.InventoryService,
	project projectcontract.ProjectLister) {
	if api == nil || svc == nil {
		return
	}

	handle := NewHandle(svc)

	g := api.Group("/inventory")

	g.GET("/warehouse/list", handle.ListWarehouses)
	g.GET("/warehouse/get", handle.GetWarehouse)
	g.POST("/warehouse/create", handle.CreateWarehouse)
	g.POST("/warehouse/update", handle.UpdateWarehouse)
	g.POST("/warehouse/delete", handle.DeleteWarehouse)

	g.GET("/stock/list", handle.ListStocks)
	g.GET("/stock/sku", handle.ListStocksBySKU)
	g.GET("/stock/get", handle.GetStock)
	g.POST("/stock/ensure", handle.EnsureStock)

	g.GET("/stock/alert", handle.StockAlert)

	g.POST("/stock/change", handle.ChangeStock)
	g.POST("/stock/deduct", handle.DeductStock)
	g.GET("/movement/list", handle.ListMovements)
	g.GET("/reason/list", handle.ListReasons)
	g.POST("/reason/create", handle.CreateReason)
	g.POST("/reason/update", handle.UpdateReason)

	transferPages := NewInventoryTransferPageHandle(svc, project, nil)
	tg := api.Group("/inventory/transfer")
	tg.GET("/list", transferPages.InventoryTransferListJSON)
	tg.GET("/get", transferPages.InventoryTransferDetail)

	tg.GET("/stock-options", transferPages.InventoryTransferStockOptions)
	tg.POST("/create", pageview.HTMLFragment, transferPages.CreateTransfer)
	tg.POST("/approve", pageview.HTMLFragment, transferPages.ApproveTransfer)
	tg.POST("/reject", pageview.HTMLFragment, transferPages.RejectTransfer)
	tg.POST("/ship", pageview.HTMLFragment, transferPages.ShipTransfer)
	tg.POST("/receive", pageview.HTMLFragment, transferPages.ReceiveTransfer)
	tg.POST("/cancel", pageview.HTMLFragment, transferPages.CancelTransfer)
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
	Attachments            inventorycontract.AttachmentResolver
	Products               productcontract.VariantOptionsReader
	VariantWarehouseStocks productcontract.VariantWarehouseStockPort
	// SheetReader 读媒体库表格附件（Excel 批量导入用）；由启动层注入。
	SheetReader inventorycontract.SheetReader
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
		Service:  inventoryservice.NewService(d.Platform.DB, d.Projects, d.CipherSecret, d.Attachments),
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
		SheetReader:            d.SheetReader,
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

	inventoryPages := NewInventoryPageHandle(svc, project, products)

	pages.GET("/inventory", mw.PageAuthz("/api/inventory/warehouse/list"), inventoryPages.InventoryPage).Name("admin.inventory.index")
	pages.GET("/inventory/adjust", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), pageview.HTMLFragment, inventoryPages.InventoryAdjustPage).Name("admin.inventory.adjust")
	pages.GET("/inventory/stock", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), inventoryPages.InventoryStockDetailPage).Name("admin.inventory.stock")

	pages.GET("/inventory/warehouses", mw.PageAuthz("/api/inventory/warehouse/list"), inventoryPages.InventoryWarehousesPage).Name("admin.inventory.warehouses")
	pages.GET("/inventory/warehouses/new", mw.PageAuthzAs("/api/inventory/warehouse/create", "POST"), pageview.HTMLFragment, inventoryPages.InventoryWarehouseNewPage).Name("admin.inventory.warehousesNew")
	pages.GET("/inventory/warehouses/edit", mw.PageAuthzAs("/api/inventory/warehouse/update", "POST"), pageview.HTMLFragment, inventoryPages.InventoryWarehouseEditPage).Name("admin.inventory.warehousesEdit")

	pages.GET("/inventory/reasons", mw.PageAuthz("/api/inventory/reason/list"), inventoryPages.InventoryReasonsPage).Name("admin.inventory.reasons")
	pages.GET("/inventory/reasons/new", mw.PageAuthzAs("/api/inventory/reason/create", "POST"), inventoryPages.InventoryReasonNewPage).Name("admin.inventory.reasonsNew")
	pages.GET("/inventory/reasons/edit", mw.PageAuthzAs("/api/inventory/reason/update", "POST"), inventoryPages.InventoryReasonEditPage).Name("admin.inventory.reasonsEdit")

	pages.GET("/inventory/skus", mw.PageAuthz("/api/inventory/stock/list"), inventoryPages.InventoryStockSKUsPage).Name("admin.inventory.skus")
	pages.GET("/inventory/skus/new", mw.PageAuthzAs("/api/inventory/stock/ensure", "POST"), pageview.HTMLFragment, inventoryPages.InventoryStockSKUNewPage).Name("admin.inventory.skusNew")
	pages.GET("/inventory/skus/edit", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), pageview.HTMLFragment, inventoryPages.InventoryStockSKUEditPage).Name("admin.inventory.skusEdit")

	pages.GET("/inventory/movements", mw.PageAuthz("/api/inventory/movement/list"), inventoryPages.InventoryMovementsPage).Name("admin.inventory.movements")

	// Excel 批量更新库存：预览出核对表（宽抽屉），提交整批同一事务。
	// 两个端点都是 HTML 片段（HTMX 两步），因此跟本模块其它写端点一样挂在 /admin 下。
	// 第一步：选目标仓 + 从媒体库选表格（抽屉片段）。
	pages.GET("/inventory/skus/batch-import/new",
		mw.PageAuthzAs("/api/inventory/stock/change", "POST"), pageview.HTMLFragment,
		inventoryPages.InventoryStockImportForm).Name("admin.inventory.skusBatchImportNew")
	// 预览只读查询（GET + ParseQuery）；提交才写库（POST + ParseJSON）。
	pages.GET("/inventory/skus/batch-import/preview",
		mw.PageAuthzAs("/api/inventory/stock/change", "POST"), pageview.HTMLFragment,
		inventoryPages.InventoryStockImportPreview).Name("admin.inventory.skusBatchImportPreview")
	pages.POST("/inventory/skus/batch-import/commit",
		builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment,
		inventoryPages.InventoryStockImportCommit).Name("admin.inventory.skusBatchImportCommit")

	pages.POST("/inventory/warehouse/create", builtin.CasbinMiddlewareForPath("/api/inventory/warehouse/create"), pageview.HTMLFragment, inventoryPages.InventoryWarehouseCreate).Name("admin.inventory.warehouseCreate")
	pages.POST("/inventory/warehouse/update", builtin.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), pageview.HTMLFragment, inventoryPages.InventoryWarehouseUpdate).Name("admin.inventory.warehouseUpdate")
	pages.POST("/inventory/warehouse/default", builtin.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), pageview.HTMLFragment, inventoryPages.InventoryWarehouseDefault).Name("admin.inventory.warehouseDefault")
	pages.POST("/inventory/warehouse/delete", builtin.CasbinMiddlewareForPath("/api/inventory/warehouse/delete"), pageview.HTMLFragment, inventoryPages.InventoryWarehouseDelete).Name("admin.inventory.warehouseDelete")
	pages.POST("/inventory/warehouses/bulk-delete", builtin.CasbinMiddlewareForPath("/api/inventory/warehouse/delete"), pageview.HTMLFragment, inventoryPages.InventoryWarehousesBulkDelete).Name("admin.inventory.warehousesBulkDelete")

	pages.POST("/inventory/stock/change", builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment, inventoryPages.InventoryStockChange).Name("admin.inventory.stockChange")
	pages.POST("/inventory/external-sku", builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment, inventoryPages.InventoryExternalSKUUpdate).Name("admin.inventory.externalSku")
	pages.POST("/inventory/stock/tracking", builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment, inventoryPages.InventoryStockTrackingUpdate).Name("admin.inventory.stockTracking")
	pages.POST("/inventory/stock/create", builtin.CasbinMiddlewareForPath("/api/inventory/stock/ensure"), pageview.HTMLFragment, inventoryPages.InventoryStockCreate).Name("admin.inventory.stockCreate")
	pages.POST("/inventory/stock/update", builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment, inventoryPages.InventoryStockUpdate).Name("admin.inventory.stockUpdate")
	pages.POST("/inventory/stock/status", builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment, inventoryPages.InventoryStockStatus).Name("admin.inventory.stockStatus")

	pages.POST("/inventory/reason/create", builtin.CasbinMiddlewareForPath("/api/inventory/reason/create"), pageview.HTMLFragment, inventoryPages.InventoryReasonCreate).Name("admin.inventory.reasonCreate")
	pages.POST("/inventory/reason/update", builtin.CasbinMiddlewareForPath("/api/inventory/reason/update"), pageview.HTMLFragment, inventoryPages.InventoryReasonUpdate).Name("admin.inventory.reasonUpdate")
	pages.POST("/inventory/reasons/bulk-status", builtin.CasbinMiddlewareForPath("/api/inventory/reason/update"), pageview.HTMLFragment, inventoryPages.InventoryReasonsBulkStatus).Name("admin.inventory.reasonsBulkStatus")

	setupInventoryTransferPages(pages, svc, project, inventoryPages)
}

// setupInventoryTransferPages 挂调拨与批量导入页面。
// 拆出来只为让两个装配函数都留在控制器方法长度上限内；装配语义与主函数一致。
func setupInventoryTransferPages(pages *web.Router, svc inventorycontract.InventoryService,
	project projectcontract.ProjectLister, inventoryPages *inventoryPageHandle) {
	transferPages := NewInventoryTransferPageHandle(svc, project, inventoryPages.listWarehouses)
	skuPages := &skuCatalogHandle{svc: svc, projects: project}
	pages.GET("/inventory/skus-catalog", mw.PageAuthz("/api/inventory/stock/list"), skuPages.InventorySKUCatalogPage).Name("admin.inventory.skusCatalog")
	pages.GET("/inventory/skus-catalog/new", mw.PageAuthzAs("/api/inventory/stock/ensure", "POST"), skuPages.SKUCatalogNew).Name("admin.inventory.skusCatalogNew")
	pages.POST("/inventory/skus-catalog/create", builtin.CasbinMiddlewareForPath("/api/inventory/stock/ensure"), pageview.HTMLFragment, skuPages.SKUCatalogCreate).Name("admin.inventory.skusCatalogCreate")
	pages.GET("/inventory/skus-catalog/edit", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), skuPages.SKUCatalogEdit).Name("admin.inventory.skusCatalogEdit")
	pages.POST("/inventory/skus-catalog/update", builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment, skuPages.SKUCatalogUpdate).Name("admin.inventory.skusCatalogUpdate")
	pages.GET("/inventory/cost-reval/new", mw.PageAuthzAs("/api/inventory/stock/change", "POST"), skuPages.CostRevalForm).Name("admin.inventory.costRevalNew")
	pages.POST("/inventory/cost-reval", builtin.CasbinMiddlewareForPath("/api/inventory/stock/change"), pageview.HTMLFragment, skuPages.CostRevalSubmit).Name("admin.inventory.costReval")
	pages.GET("/inventory/alerts", mw.PageAuthz("/api/inventory/stock/list"), skuPages.InventoryAlertsPage).Name("admin.inventory.alerts")
	pages.GET("/inventory/settings", mw.PageAuthz("/api/inventory/warehouse/list"), skuPages.InventorySettingsPage).Name("admin.inventory.settings")
	pages.POST("/inventory/settings/save", builtin.CasbinMiddlewareForPath("/api/inventory/warehouse/update"), pageview.HTMLFragment, skuPages.InventorySettingsSave).Name("admin.inventory.settingsSave")

	outboundPages := &inventoryOutboundHandle{svc: svc, projects: project}
	pages.GET("/inventory/outbound", mw.PageAuthz("/admin/inventory/outbound"), outboundPages.PendingOutboundPage).Name("admin.inventory.outbound")
	pages.GET("/inventory/return-inbound", mw.PageAuthz("/admin/inventory/return-inbound"), outboundPages.ReturnInboundPage).Name("admin.inventory.returnInbound")
	pages.GET("/inventory/outbound/ship-form", mw.PageAuthzAs("/api/inventory/outbound/ship", "POST"), pageview.HTMLFragment, outboundPages.OutboundShipForm).Name("admin.inventory.outboundShipForm")
	pages.POST("/inventory/outbound/ship", builtin.CasbinMiddlewareForPath("/api/inventory/outbound/ship"), pageview.HTMLFragment, outboundPages.ShipOutbound).Name("admin.inventory.outboundShip")
	pages.GET("/inventory/return-inbound/receive-form", mw.PageAuthzAs("/api/inventory/return-inbound/receive", "POST"), pageview.HTMLFragment, outboundPages.ReturnInboundReceiveForm).Name("admin.inventory.returnInboundReceiveForm")
	pages.POST("/inventory/return-inbound/receive", builtin.CasbinMiddlewareForPath("/api/inventory/return-inbound/receive"), pageview.HTMLFragment, outboundPages.ReceiveReturnInbound).Name("admin.inventory.returnInboundReceive")

	pages.GET("/inventory/transfers", mw.PageAuthz("/api/inventory/transfer/list"), transferPages.InventoryTransfersPage).Name("admin.inventory.transfers")
	pages.GET("/inventory/transfers/detail", mw.PageAuthz("/api/inventory/transfer/get"), transferPages.InventoryTransferDetailPage).Name("admin.inventory.transfersDetail")
	pages.GET("/inventory/transfers/new", mw.PageAuthzAs("/api/inventory/transfer/create", "POST"), pageview.HTMLFragment, transferPages.InventoryTransferNewPage).Name("admin.inventory.transfersNew")
	pages.GET("/inventory/transfers/action/:action",
		builtin.CasbinMiddlewareForPathAs("/api/inventory/transfer/get", http.MethodGet),
		pageview.HTMLFragment,
		transferPages.InventoryTransferActionPage).Name("admin.inventory.transfersActionAction")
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
