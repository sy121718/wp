# ai 模块 · 智能助手与工作流

从[会话](service/ai_session_chat.go)查对话，从[专家](service/ai_expert.go)和[工作流技能](service/ai_workflow_skills.go)查能力选择。需确认的操作查[待处理动作](service/ai_pending_action.go)和[工具调用审计](service/ai_toolcall_audit.go)，主动巡检查[调度](service/ai_schedule_proactive.go)和[运营扫描](service/ai_operations_scan.go)。

[HTTP 路由](inbound/http/ai_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/ai/) · [相关测试](../../../public/test/ai/feature/)
