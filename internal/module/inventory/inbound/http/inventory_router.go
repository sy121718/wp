package inventoryhttp

import (
	"errors"

	"go_wp/config"
	aicontract "go_wp/internal/module/ai/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorymcp "go_wp/internal/module/inventory/inbound/mcp"
	inventorymodel "go_wp/internal/module/inventory/model"
	mediaatt "go_wp/internal/module/inventory/outbound/mediaatt"
	orderstock "go_wp/internal/module/inventory/outbound/orderstock"
	inventoryservice "go_wp/internal/module/inventory/service"
	mediacontract "go_wp/internal/module/media/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/mcp"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

type productCatalogConsumer interface {
	setProductCatalog(products productcontract.VariantOptionsReader)
}

var pageCatalogConsumers []productCatalogConsumer

func SetProductCatalog(products productcontract.ProductService) {

	catalog, ok := products.(productcontract.VariantOptionsReader)
	if !ok {
		panic("inventory.SetProductCatalog: 商品契约未实现 VariantOptionsReader（两处接口不同步）")
	}
	for _, consumer := range pageCatalogConsumers {
		consumer.setProductCatalog(catalog)
	}
}

func init() {
	wiring.Register[inventorycontract.InventoryService](inventorycontract.CapInventoryService, SetupInventoryRoutes)
	// 调拨面是同一 service 的另一个接口。
	wiring.Alias[inventorycontract.TransferService](inventorycontract.CapTransferService, inventorycontract.CapInventoryService)
	wiring.Register[*orderstock.Operator](inventorycontract.CapStockOperator, buildStockOperator)
	wiring.Register[inventorycontract.ProductStockReader](inventorycontract.CapProductStockReader, buildProductStockReader)
}

// SetupInventoryRoutes 构造库存服务、挂 API 与后台页面组、注册库存工具并交出能力。
func SetupInventoryRoutes(caps *wiring.Caps) inventorycontract.InventoryService {
	rg := wiring.AuthorizedAPI(caps)
	pages := wiring.AdminPages(caps)
	db := wiring.DB(caps)
	project := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc := inventoryservice.NewService(inventorymodel.NewModel(db), project)

	if v, err := config.GetViper(); err == nil && v != nil {
		svc.SetCipherSecret(v.GetString("app.secret"))
	}
	handle := NewHandle(svc)

	g := rg.Group("/inventory")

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
	tg := rg.Group("/inventory/transfer")
	tg.GET("/list", transferPages.InventoryTransferListJSON)
	tg.GET("/get", transferPages.InventoryTransferDetail)

	tg.GET("/stock-options", transferPages.InventoryTransferStockOptions)
	tg.POST("/create", pageview.HTMLFragment, transferPages.CreateTransfer)
	tg.POST("/approve", pageview.HTMLFragment, transferPages.ApproveTransfer)
	tg.POST("/reject", pageview.HTMLFragment, transferPages.RejectTransfer)
	tg.POST("/ship", pageview.HTMLFragment, transferPages.ShipTransfer)
	tg.POST("/receive", pageview.HTMLFragment, transferPages.ReceiveTransfer)
	tg.POST("/cancel", pageview.HTMLFragment, transferPages.CancelTransfer)

	SetupInventoryPages(rg.Registry(), pages, svc, project)

	registerInventoryTools(caps, svc)
	wireInventoryPorts(caps, svc)

	caps.Provide(inventorycontract.CapInventoryService, svc)
	return svc
}

// 订单侧库存操作面需要具体 service，跨模块拿不到具体类型，只能由本模块构造。
func buildStockOperator(caps *wiring.Caps) *orderstock.Operator {
	svc := wiring.Must[inventorycontract.InventoryService](caps, inventorycontract.CapInventoryService)
	concrete, ok := svc.(*inventoryservice.Service)
	if !ok {
		panic("库存模块装配返回的不是具体 service（订单侧库存操作面无法构造）")
	}
	return orderstock.New(concrete)
}

// 商品侧的库存只读读模型：变体删除事实、库存行事实都来自库存模块的表。
func buildProductStockReader(caps *wiring.Caps) inventorycontract.ProductStockReader {
	return inventorymodel.NewModel(wiring.DB(caps))
}

// registerInventoryTools 注册库存工具：查询 / 变动原因 / 写工具。写工具的幂等存储由 ai 模块交出。
func registerInventoryTools(caps *wiring.Caps, svc inventorycontract.InventoryService) {
	tools := wiring.Tools(caps)
	if stockTools, err := inventorymcp.Tools(svc); err != nil {
		panic("库存工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(stockTools...); err != nil {
		panic("库存工具注册失败：" + err.Error())
	}

	stockWriter, ok := svc.(inventorycontract.StockWriter)
	if !ok {
		panic("库存模块未实现写工具所需的 ChangeStock，装配缺陷")
	}
	if stockWriteTools, err := inventorymcp.WriteTools(stockWriter, svc,
		wiring.Must[mcp.IdempotencyStore](caps, aicontract.CapIdempotencyStore)); err != nil {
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

// wireInventoryPorts 延迟接线：附件解析（媒体，必需）、商品→变体下拉（可选）、
// 变体货行引用（商品，必需）。
func wireInventoryPorts(caps *wiring.Caps, svc inventorycontract.InventoryService) {
	// 附件解析：库存变动单的凭证走媒体服务的适配器。
	wiring.Require[mediacontract.MediaService](caps, mediacontract.CapMediaService,
		"库存变动凭证需要媒体附件解析", func(media mediacontract.MediaService) error {
			setter, ok := svc.(interface {
				SetAttachmentResolver(inventorycontract.AttachmentResolver)
			})
			if !ok {
				return errors.New("库存模块未提供附件解析注入点（SetAttachmentResolver）")
			}
			setter.SetAttachmentResolver(mediaatt.New(media))
			return nil
		})

	// 商品→变体下拉：库存后台页面按它填变体选项。
	wiring.Opt[productcontract.ProductService](caps, productcontract.CapProductService,
		"库存后台页面的商品→变体下拉", func(products productcontract.ProductService) error {
			if _, ok := products.(productcontract.VariantOptionsReader); !ok {
				return errors.New("商品契约未实现 VariantOptionsReader（两处接口不同步）")
			}
			SetProductCatalog(products)
			return nil
		})

	// 变体货行引用：仓库维度的库存行由商品按变体 + 仓库定位。
	wiring.Require[productcontract.VariantWarehouseStockPort](caps, productcontract.CapProductService,
		"仓库维度库存行需要商品的变体货行引用", func(refs productcontract.VariantWarehouseStockPort) error {
			setter, ok := svc.(interface {
				SetVariantWarehouseStocks(productcontract.VariantWarehouseStockPort)
			})
			if !ok {
				return errors.New("库存模块未提供变体货行引用注入点（SetVariantWarehouseStocks）")
			}
			setter.SetVariantWarehouseStocks(refs)
			return nil
		})
}
