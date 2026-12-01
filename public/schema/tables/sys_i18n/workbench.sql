-- table: sys_i18n（模块：workbench；由 cmd/schema-split 生成）

-- @phase data
INSERT INTO public.sys_i18n VALUES
	(7224, 'MsgCompileFailed', 'en-US', 'Preview compile failed', 200, 1, '2026-11-15 20:36:55.658172+08', '2026-11-15 20:36:55.658172+08', 'ui', 'internal/module/workbench/enums/workbench_enums.go'),
	(7800, 'MsgDashboardTitle', 'en-US', 'Dashboard', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'ui', 'internal/module/workbench/enums/workbench_enums.go: MsgDashboardTitle had a zh-CN entry but no en-US one')
ON CONFLICT DO NOTHING;
