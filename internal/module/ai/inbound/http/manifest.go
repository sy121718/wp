package aihttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "ai",
		Tables: []string{
			"ai_access_token",
			"ai_call_log",
			"ai_event",
			"ai_expert",
			"ai_provider",
			"ai_session",
			"ai_tool_call_log",
			"api_idempotency",
			"ai_pending_action",
			"ai_task",
			"ai_task_step",
			"ai_task_candidate",
			"ai_task_event",
			"ai_task_decision",
		},
		I18nShards: []string{"ai"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *AIModule) ModuleManifest() modulekit.Manifest { return Manifest() }
