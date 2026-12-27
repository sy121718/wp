package inventorycontract

import "context"

// WarehouseSKUNormalChecker 是面向订单自动推仓的窄只读契约：
// 检查给定 SKU 集合在当前工程下是否均存在启用中（status='active'）的仓库 SKU，
// 且其所属仓库启用（status='active'）、可售且未删除。
type WarehouseSKUNormalChecker interface {
	AllSKUsNormal(ctx context.Context, projectID string, skuCodes []string) (bool, error)
}
