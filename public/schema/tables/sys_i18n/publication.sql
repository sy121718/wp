-- table: sys_i18n（模块：publication；由 cmd/schema-split 生成）

-- @phase data
INSERT INTO public.sys_i18n VALUES
	(141, 'ErrReceiptPending', 'zh-CN', '存在未完成的发布回执，请先恢复或标记失败', 400, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/publication/enums/publication_enums.go'),
	(151, 'ErrRouteActiveRename', 'zh-CN', '已激活的线上路径不能直接改名，请通过页面改 URL 流程操作', 400, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/publication/enums/publication_enums.go'),
	(152, 'ErrRouteNotFound', 'zh-CN', '路径占用不存在', 404, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/publication/enums/publication_enums.go'),
	(153, 'ErrRouteOccupied', 'zh-CN', '目标路径已被其他页面占用', 400, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/publication/enums/publication_enums.go'),
	(221, 'MsgDeactivated', 'zh-CN', '取消激活成功', 200, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'ui', 'internal/module/publication/enums/publication_enums.go'),
	(243, 'MsgRolledBack', 'zh-CN', '回滚成功', 200, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'ui', 'internal/module/publication/enums/publication_enums.go'),
	(6832, 'ErrAuditFailed', 'zh-CN', 'SEO 体检失败，请查看服务端日志', 400, 1, '2026-11-15 20:36:55.613657+08', '2026-11-15 20:36:55.613657+08', 'error', 'internal/module/publication/enums/publication_enums.go'),
	(6833, 'ErrAuditFailed', 'en-US', 'The SEO audit failed; check the server logs', 400, 1, '2026-11-15 20:36:55.613657+08', '2026-11-15 20:36:55.613657+08', 'error', 'internal/module/publication/enums/publication_enums.go'),
	(7772, 'ErrReceiptPending', 'en-US', 'There is an unfinished publication receipt. Recover it or mark it failed first.', 400, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/publication/enums/publication_enums.go: ErrReceiptPending had a zh-CN entry but no en-US one'),
	(7774, 'ErrRouteActiveRename', 'en-US', 'A live path cannot be renamed directly; use the change-URL flow instead.', 400, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/publication/enums/publication_enums.go: ErrRouteActiveRename had a zh-CN entry but no en-US one'),
	(7775, 'ErrRouteNotFound', 'en-US', 'Route occupation not found.', 404, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/publication/enums/publication_enums.go: ErrRouteNotFound had a zh-CN entry but no en-US one'),
	(7776, 'ErrRouteOccupied', 'en-US', 'The target path is already taken by another page.', 400, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/publication/enums/publication_enums.go: ErrRouteOccupied had a zh-CN entry but no en-US one'),
	(7801, 'MsgDeactivated', 'en-US', 'Deactivated.', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'ui', 'internal/module/publication/enums/publication_enums.go: MsgDeactivated had a zh-CN entry but no en-US one'),
	(7820, 'MsgRolledBack', 'en-US', 'Rolled back.', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'ui', 'internal/module/publication/enums/publication_enums.go: MsgRolledBack had a zh-CN entry but no en-US one')
ON CONFLICT DO NOTHING;
