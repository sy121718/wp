package mediahttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "media",
		Tables: []string{
			"sys_attachment",
			"sys_file_category",
			"sys_media_variant",
			"media_optimization_jobs", "media_optimization_items",
		},
		I18nShards: []string{"media"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *MediaModule) ModuleManifest() modulekit.Manifest { return Manifest() }
