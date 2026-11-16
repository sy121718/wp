package inventorycontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapInventoryService wiring.Key = "inventory.InventoryService"
const CapTransferService wiring.Key = "inventory.TransferService"

// CapStockOperator 是订单侧的库存操作面（值类型 *orderstock.Operator）。
// 它由具体的库存 service 构造，跨模块拿不到具体类型，因此由本模块装配时造好交出。
const CapStockOperator wiring.Key = "inventory.StockOperator"

// CapProductStockReader 是商品侧的库存只读读模型（值类型 *inventory/model.Model）：
// 变体删除事实、库存行事实与是否发生过库存变动都来自库存模块的表。
const CapProductStockReader wiring.Key = "inventory.ProductStockReader"
