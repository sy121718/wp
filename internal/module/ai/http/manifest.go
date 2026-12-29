package aihttp

import (
	"slices"

	"go_wp/pkg/modulekit"
)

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
			"ai_memory",
			"ai_memory_setting",
			"ai_operation",
			"ai_pending_action",
			"ai_provider",
			"ai_schedule",
			"ai_session",
			"ai_task",
			"ai_task_candidate",
			"ai_task_decision",
			"ai_task_event",
			"ai_task_step",
			"ai_tool_call_log",
			"ai_tool_reuse",
			"api_idempotency",
		},
		I18nShards: []string{"ai"},
	}
}

// PersonalManifest 剔除依赖工程或站点的表，公共定义由完整清单维护。
func PersonalManifest() modulekit.Manifest {
	m := Manifest()
	m.Tables = slices.DeleteFunc(m.Tables, func(table string) bool {
		switch table {
		case "ai_operation", "ai_tool_reuse":
			return true
		}
		return false
	})
	return m
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *AIModule) ModuleManifest() modulekit.Manifest { return Manifest() }
