-- table: sys_i18n（模块：build；由 cmd/schema-split 生成）

-- @phase data
INSERT INTO public.sys_i18n VALUES
	(7589, 'ErrExecutorMiss', 'zh-CN', '该来源类型没有注册构建执行器，任务无法执行', 500, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: ErrExecutorMissing 此前无 zh-CN / en-US 词条'),
	(7590, 'ErrExecutorMiss', 'en-US', 'No build executor is registered for this source type, so the job cannot run.', 500, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: ErrExecutorMissing had no i18n entry in any language'),
	(7591, 'ErrJobNotFound', 'zh-CN', '构建任务不存在', 404, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: ErrJobNotFound 此前无 zh-CN / en-US 词条'),
	(7592, 'ErrJobNotFound', 'en-US', 'Build job not found.', 404, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: ErrJobNotFound had no i18n entry in any language'),
	(7593, 'MsgJobRetried', 'zh-CN', '失败任务已重新入队', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: MsgJobRetried 此前无 zh-CN / en-US 词条'),
	(7594, 'MsgJobRetried', 'en-US', 'The failed job has been queued again.', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: MsgJobRetried had no i18n entry in any language'),
	(7595, 'MsgQueueFound', 'zh-CN', '队列状态查询成功', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: MsgQueueFound 此前无 zh-CN / en-US 词条'),
	(7596, 'MsgQueueFound', 'en-US', 'Queue status loaded.', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'build', 'internal/module/build/enums/build_enums.go: MsgQueueFound had no i18n entry in any language'),
	(7755, 'ErrInvalidSrc', 'en-US', 'Invalid menu item source. Only custom, page, article, product, category and block are supported, and any source other than custom must specify a source entity.', 400, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/build/enums/build_enums.go: ErrInvalidSource had a zh-CN entry but no en-US one')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_i18n VALUES
	(18365, 'ErrBadMenuKind', 'zh-CN', '菜单类型无效', 400, 1, '2026-12-04 00:00:00+00', '2026-12-04 00:00:00+00', 'build', 'internal/module/build/enums'),
	(18366, 'ErrBadMenuKind', 'en-US', 'Invalid menu kind', 400, 1, '2026-12-04 00:00:00+00', '2026-12-04 00:00:00+00', 'build', 'internal/module/build/enums')
ON CONFLICT DO NOTHING;
