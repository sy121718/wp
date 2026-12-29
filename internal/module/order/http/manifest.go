package orderhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "order",
		Tables: []string{
			"coupon_redemptions",
			"coupon_batches", "coupon_batch_items", "order_tax_rules", "order_tax_refunds", "order_benefit_facts",
			"coupons",
			"discount_rules",
			"order_carriers",
			"order_items",
			"order_return_items",
			"order_returns",
			"order_shipment_items",
			"order_shipments",
			"order_tracking_events",
			"order_status_logs",
			"orders",
			// 履约、费用、完结后售后记账、更正与工程设置。
			"order_package_plans",
			"order_package_plan_items",
			"order_fees",
			"order_post_adjustments",
			"order_item_replacements",
			"order_settings",
		},
		I18nShards: []string{"order"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *OrderModule) ModuleManifest() modulekit.Manifest { return Manifest() }
