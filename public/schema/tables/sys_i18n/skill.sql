-- table: sys_i18n（模块：skill；由 cmd/schema-split 生成）

-- @phase data
INSERT INTO public.sys_i18n VALUES
	(15181, 'skillInvalid', 'zh-CN', '技能请求无效', 400, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15182, 'skillInvalid', 'en-US', 'Invalid skill request', 400, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15183, 'skillMissing', 'zh-CN', '技能不存在', 404, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15184, 'skillMissing', 'en-US', 'Skill not found', 404, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15185, 'skillDisabled', 'zh-CN', '技能未启用', 409, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15186, 'skillDisabled', 'en-US', 'Skill is not enabled', 409, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15187, 'skillParams', 'zh-CN', '技能参数无效', 400, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15188, 'skillParams', 'en-US', 'Invalid skill parameters', 400, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15189, 'skillDependency', 'zh-CN', '技能依赖未装配', 503, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go'),
	(15190, 'skillDependency', 'en-US', 'Skill dependency is not wired', 503, 1, '2026-11-23 00:00:00+00', '2026-11-23 00:00:00+00', 'error', 'internal/module/skill/enums/skill_enums.go')
ON CONFLICT DO NOTHING;
