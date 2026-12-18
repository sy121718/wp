package imbothttp

import "go_wp/pkg/modulekit"

// Manifest 是 imbot 模块的自包含声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "imbot",
		Tables: []string{
			"im_admin_bindings",
			"im_bots",
			"im_delivery_logs",
			"im_report_jobs",
		},
		I18nShards: []string{"imbot"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider。
func (m *ImbotModule) ModuleManifest() modulekit.Manifest { return Manifest() }
