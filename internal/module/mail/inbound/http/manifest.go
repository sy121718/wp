package mailhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "mail",
		Tables: []string{
			"mail_accounts",
			"mail_automation_node_logs",
			"mail_automation_runs",
			"mail_automations",
			"mail_campaign_events",
			"mail_campaign_recipients",
			"mail_campaign_variants",
			"mail_campaigns",
			"mail_contacts",
			"mail_list_members",
			"mail_lists",
			"mail_logs",
			"mail_provider_events",
			"mail_segment_watermarks",
			"mail_segments",
			"mail_suppressions",
			"mail_template_versions",
			"mail_templates",
		},
		I18nShards: []string{"mail"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *MailModule) ModuleManifest() modulekit.Manifest { return Manifest() }
