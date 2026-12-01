-- table: sys_i18n（模块：workbench；由 cmd/schema-split 生成）

-- @phase data
INSERT INTO public.sys_i18n VALUES
	(7224, 'MsgCompileFailed', 'en-US', 'Preview compile failed', 200, 1, '2026-11-15 20:36:55.658172+08', '2026-11-15 20:36:55.658172+08', 'ui', 'internal/module/workbench/enums/workbench_enums.go'),
	(7800, 'MsgDashboardTitle', 'en-US', 'Dashboard', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'ui', 'internal/module/workbench/enums/workbench_enums.go: MsgDashboardTitle had a zh-CN entry but no en-US one'),
	(16035, 'wbSwitchEnt', 'zh-CN', '预览实体', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'workbench', 'internal/templates/workbench/layout.html'),
	(16036, 'wbSwitchEnt', 'en-US', 'Preview entity', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'workbench', 'internal/templates/workbench/layout.html'),
	(16037, 'wbSwitchPh', 'zh-CN', '搜索并切换预览实体…', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'workbench', 'internal/templates/workbench/layout.html'),
	(16038, 'wbSwitchPh', 'en-US', 'Search entity to preview...', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'workbench', 'internal/templates/workbench/layout.html'),
	(16039, 'wbSwitchEmpty', 'zh-CN', '暂无匹配结果', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'workbench', 'internal/templates/workbench/layout.html'),
	(16040, 'wbSwitchEmpty', 'en-US', 'No matching entity', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'workbench', 'internal/templates/workbench/layout.html')
ON CONFLICT DO NOTHING;
