package orderhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "order",
		Tables: []string{
			"coupon_redemptions",
			"coupons",
			"order_carriers",
			"order_items",
			"order_return_items",
			"order_returns",
			"order_shipment_items",
			"order_shipments",
			"order_status_logs",
			"orders",
		},
		I18nShards: []string{"order"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *OrderModule) ModuleManifest() modulekit.Manifest { return Manifest() }
