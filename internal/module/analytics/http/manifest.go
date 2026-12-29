package analyticshttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "analytics",
		Tables: []string{
			"page_views",
			"page_views_daily",
			"page_views_default",
			"page_vitals",
			"site_page_views_daily",
		},
		I18nShards: []string{"analytics"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *AnalyticsModule) ModuleManifest() modulekit.Manifest { return Manifest() }
