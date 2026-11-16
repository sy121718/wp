package inventoryhttp

import (
	"errors"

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
	"go_wp/pkg/wiring"
)

// Assemble 是库存模块的装配入口：构造服务、挂 API 与后台页面组、注册库存工具，
// 并交出三份能力：
//
//   - CapInventoryService / CapTransferService：库存自身的能力面；
//   - CapStockOperator：订单侧库存操作面，需要具体 service，只能由本模块构造；
//   - CapProductStockReader：商品侧的库存只读读模型。
//
// 商品侧的变体货行引用与商品→变体下拉是注入型依赖（商品在本模块之后装配），
// 延迟到 Resolve 阶段接线；附件解析取媒体服务的适配器。
func Assemble(caps *wiring.Caps) {
	db := wiring.DB(caps)
	project := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc := SetupInventoryRoutes(wiring.AuthorizedAPI(caps), wiring.AdminPages(caps), db, project)
	caps.Provide(inventorycontract.CapInventoryService, svc)
	caps.Provide(inventorycontract.CapTransferService, svc)

	concrete, ok := svc.(*inventoryservice.Service)
	if !ok {
		panic("库存模块装配返回的不是具体 service（订单侧库存操作面无法构造）")
	}
	caps.Provide(inventorycontract.CapStockOperator, orderstock.New(concrete))
	caps.Provide(inventorycontract.CapProductStockReader, inventorymodel.NewModel(db))

	registerInventoryTools(caps, svc)
	wireInventoryPorts(caps, svc)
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
