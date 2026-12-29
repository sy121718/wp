package purchasehttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "purchase",
		Tables: []string{
			"inventory_purchase_bills",
			"inventory_purchase_order_lines",
			"inventory_purchase_orders",
			"inventory_purchase_payments",
			"inventory_purchase_receipt_items",
			"inventory_purchase_receipts",
			"inventory_purchase_return_items",
			"inventory_purchase_returns",
			"inventory_sources",
			"purchase_settings",
		},
		I18nShards: []string{"purchase"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *PurchaseModule) ModuleManifest() modulekit.Manifest { return Manifest() }
