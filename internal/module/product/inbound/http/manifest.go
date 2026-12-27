package producthttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "product",
		Tables: []string{
			"product_attributes",
			"product_brands",
			"product_bundle_items",
			"product_categories",
			"product_outbox_events",
			"product_price_adjustment_items",
			"product_price_adjustments",
			"product_ratings",
			"product_purchase_rules",
			"product_settings",
			"product_tags",
			"product_variants",
			"products",
		},
		I18nShards: []string{"product"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *ProductModule) ModuleManifest() modulekit.Manifest { return Manifest() }
