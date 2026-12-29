package adminhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "admin",
		Tables: []string{
			"admin_side_effect_tasks",
			"sys_admin",
			"sys_audit_logs",
			"sys_resource",
			"sys_role",
			"sys_rule",
			"sys_rule_assignment",
		},
		I18nShards: []string{"admin"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *AdminModule) ModuleManifest() modulekit.Manifest { return Manifest() }
