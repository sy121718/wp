package presentationhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "presentation",
		Tables: []string{
			"document_snapshots",
			"presentation_artifacts",
			"presentation_dependencies",
			"presentation_instances",
			"presentation_publications",
			"presentation_publish_attempts",
			"site_form_notification_attempts",
			"site_form_notifications",
			"site_form_submissions",
			"site_publish_targets",
		},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *PresentationModule) ModuleManifest() modulekit.Manifest { return Manifest() }
