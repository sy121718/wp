# inventory 模块 · 仓库与库存

[仓库](service/inventory_warehouse.go)、[批次](service/inventory_batch.go)与[库存](service/inventory_stock.go)管理存量。订单占用查[预留](service/inventory_stock_reserve.go)，采购入库查[采购收货](../purchase/service/purchase_receipt.go)，发货与退回查[出库单](service/inventory_outbound.go)，仓间流转查[调拨](service/inventory_transfer.go)，差异查[批次核对](service/inventory_batch_reconcile.go)。

[调拨凭证](service/inventory_transfer_vouchers.go)随单保存在 `inventory_transfers.item.vouchers`，每项记录媒体编号、使用阶段、排序和创建时间。申请、出货、签收各自去重，同一附件可跨阶段使用。出货和签收按工程设置校验必填，锁定调拨单后在库存变动事务中更新状态与凭证。参见[调拨测试](../../../public/test/inventory/feature/inventory_transfer_test.go)。

[HTTP 路由](http/inventory_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/inventory/) · [相关测试](../../../public/test/inventory/feature/)
