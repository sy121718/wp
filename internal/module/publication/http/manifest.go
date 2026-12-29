package pubhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "publication",
		Tables: []string{
			"publication_receipts",
		},
		I18nShards: []string{"publication"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *PublicationModule) ModuleManifest() modulekit.Manifest { return Manifest() }
