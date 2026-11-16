package purchasehttp

import (
	"errors"

	inventorycontract "go_wp/internal/module/inventory/contract"
	purchasestock "go_wp/internal/module/inventory/outbound/purchasestock"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是采购模块的装配入口：用库存的库存读模型与批次写入构造采购侧库存端口，
// 挂 API 与后台页面组，交出采购能力。
//
// 采购侧库存端口进货时要用具体的库存 service，因此由库存模块交出只读 / 批次能力，
// 本模块用它们构造 purchasestock 适配器（适配器跟着使用方走）。
func Assemble(caps *wiring.Caps) {
	db := wiring.DB(caps)
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	inventory := wiring.Must[inventorycontract.InventoryService](caps, inventorycontract.CapInventoryService)

	lookup, ok := inventory.(inventorycontract.ProductStockLookup)
	if !ok {
		panic("库存模块未实现库存只读端口（ProductStockLookup）")
	}
	batch, ok := inventory.(inventorycontract.BatchStockWriter)
	if !ok {
		panic("库存模块未实现带批次的库存变动端口（BatchStockWriter）")
	}
	stock := purchasestock.New(inventory, lookup, batch)

	svc := SetupPurchaseRoutes(wiring.AuthorizedAPI(caps), wiring.AdminPages(caps), db, projects, stock)
	caps.Provide(purchasecontract.CapPurchaseService, svc)

	// 成本价写回：采购入库把成本价写回商品变体（必需）。
	wiring.Require[productcontract.VariantCostPort](caps, productcontract.CapProductService,
		"采购入库成本价写回商品变体", func(port productcontract.VariantCostPort) error {
			setter, ok := svc.(interface {
				SetVariantCost(productcontract.VariantCostPort)
			})
			if !ok {
				return errors.New("采购模块未提供成本价端口注入点（SetVariantCost）")
			}
			setter.SetVariantCost(port)
			return nil
		})

	// 主数据变更记录：采购单据的供应商 / 仓库等主数据引用变更要留痕（必需）。
	wiring.Require[masterdatacontract.MasterDataService](caps, masterdatacontract.CapMasterDataService,
		"采购单据的主数据变更记录", func(changes masterdatacontract.MasterDataService) error {
			setter, ok := svc.(interface {
				SetMasterDataChanges(masterdatacontract.MasterDataService)
			})
			if !ok {
				return errors.New("采购模块未提供主数据变更记录注入点（SetMasterDataChanges）")
			}
			setter.SetMasterDataChanges(changes)
			return nil
		})

	// 商品→变体下拉：采购后台页面按它填变体选项（可选，缺了只退化）。
	wiring.Opt[productcontract.ProductService](caps, productcontract.CapProductService,
		"采购后台页面的商品→变体下拉", func(products productcontract.ProductService) error {
			variants, ok := products.(productcontract.VariantOptionsReader)
			if !ok {
				return errors.New("商品契约未实现 VariantOptionsReader（两处接口不同步）")
			}
			bareSKUs, ok := wiring.Try[inventorycontract.StockSKUReader](caps, inventorycontract.CapInventoryService)
			if !ok {
				return errors.New("库存契约未实现 StockSKUReader（两处接口不同步）")
			}
			SetVariantCatalog(purchasestock.NewCatalog(variants, bareSKUs))
			return nil
		})
}
