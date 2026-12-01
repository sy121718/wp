-- table: sys_i18n（模块：artifact；由 cmd/schema-split 生成）

-- @phase data
INSERT INTO public.sys_i18n VALUES
	(21, 'ErrArtifactMismatch', 'zh-CN', '产物内容与数据库记录不一致', 400, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/artifact/enums/artifact_enums.go'),
	(22, 'ErrArtifactNotFound', 'zh-CN', '构建产物不存在', 404, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/artifact/enums/artifact_enums.go'),
	(86, 'ErrInvalidArtifact', 'zh-CN', '构建产物不完整', 400, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/artifact/enums/artifact_enums.go'),
	(99, 'ErrInvalidParam', 'zh-CN', '请求参数无效', 400, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/artifact/enums/artifact_enums.go'),
	(211, 'MsgArtifactFound', 'zh-CN', '构建产物查询成功', 200, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'ui', 'internal/module/artifact/enums/artifact_enums.go'),
	(212, 'MsgArtifactSaved', 'zh-CN', '构建产物已归档', 200, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'ui', 'internal/module/artifact/enums/artifact_enums.go'),
	(7585, 'ErrContentObjectDeleteNotApplied', 'zh-CN', '内容对象删除未生效（删除后复查仍存在），请稍后重试或联系管理员', 500, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'artifact', 'internal/module/artifact/enums/artifact_enums.go: ErrContentObjectDeleteNotApplied 此前无 zh-CN / en-US 词条'),
	(7586, 'ErrContentObjectDeleteNotApplied', 'en-US', 'Deleting the content object did not take effect: it still exists after the delete. Try again later or contact an administrator.', 500, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'artifact', 'internal/module/artifact/enums/artifact_enums.go: ErrContentObjectDeleteNotApplied had no i18n entry in any language'),
	(7587, 'ErrContentRefQueryFailed', 'zh-CN', '内容对象引用关系查询失败，为避免误删共享对象已中止本次回收', 500, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'artifact', 'internal/module/artifact/enums/artifact_enums.go: ErrContentRefQueryFailed 此前无 zh-CN / en-US 词条'),
	(7588, 'ErrContentRefQueryFailed', 'en-US', 'Failed to look up where this content object is referenced; the cleanup stopped to avoid deleting a shared object.', 500, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'artifact', 'internal/module/artifact/enums/artifact_enums.go: ErrContentRefQueryFailed had no i18n entry in any language'),
	(7727, 'ErrArtifactMismatch', 'en-US', 'The artifact content does not match the database record.', 400, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/artifact/enums/artifact_enums.go: ErrArtifactMismatch had a zh-CN entry but no en-US one'),
	(7728, 'ErrArtifactNotFound', 'en-US', 'Build artifact not found.', 404, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/artifact/enums/artifact_enums.go: ErrArtifactNotFound had a zh-CN entry but no en-US one'),
	(7747, 'ErrInvalidArtifact', 'en-US', 'The build artifact is incomplete.', 400, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'error', 'internal/module/artifact/enums/artifact_enums.go: ErrInvalidArtifact had a zh-CN entry but no en-US one'),
	(7793, 'MsgArtifactFound', 'en-US', 'Build artifact loaded.', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'ui', 'internal/module/artifact/enums/artifact_enums.go: MsgArtifactFound had a zh-CN entry but no en-US one'),
	(7794, 'MsgArtifactSaved', 'en-US', 'Build artifact archived.', 200, 1, '2026-11-15 20:36:55.731917+08', '2026-11-15 20:36:55.731917+08', 'ui', 'internal/module/artifact/enums/artifact_enums.go: MsgArtifactSaved had a zh-CN entry but no en-US one'),
	(13702, 'pBadParam', 'zh-CN', '请求参数无效', 400, 1, '2026-11-15 20:36:55.175445+08', '2026-11-15 20:36:55.175445+08', 'error', 'internal/module/artifact/enums/artifact_enums.go')
ON CONFLICT DO NOTHING;
