package pagehttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "page",
		Tables: []string{
			"page_dependencies",
			"page_design_resets",
			"page_publication_plans",
			"page_publications",
			"page_revisions",
			"pages",
		},
		I18nShards: []string{"page", "design_reset"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *PageModule) ModuleManifest() modulekit.Manifest { return Manifest() }
