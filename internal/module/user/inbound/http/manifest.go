package userhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "user",
		Tables: []string{
			"user_preferences", "user_saved_lists",
			"user_profiles",
			"users",
		},
		I18nShards: []string{"user"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *UserModule) ModuleManifest() modulekit.Manifest { return Manifest() }
