# content 模块 · 文章与内容来源

[文章表单](service/article_form.go)、[站点关联](service/article_site.go)、[预览](service/article_preview.go)和[发布](service/article_publication.go)分别处理文章生命周期。其他内容类型的接入查[来源注册](service/content_registry.go)，访客搜索查[公开搜索](service/content_public_search.go)。

[文章变更](service/article_history.go)在编辑页和详情页右栏按时间倒序展示，每页五条。操作人取自请求身份，记录当时的账号编号和名称，与文章公开署名分开。初次创建保留初始值，文章和个人的修改次数都只统计启用记录后的有效变更。同一次保存改动多个字段只计一次，未变化和事务回滚不计。删除文章会一并删除历史。

文章表单、内容接口、随文保存的投放站点和批量分类在写入事务内记录字段前后值。[正文画布](service/article_canvas_history.go)按工程内的区块关联记到对应文章，单独保存画布不会增加文章自身的版本号。独立调整投放、修改译文、站点整页布局和发布操作不计入文章修改。

存量库升级先备份并在副本验证，新增 [article_changes 表及其策略、索引和外键](../../../public/schema/tables/article_changes.sql)，为已有 [contents 表](../../../public/schema/tables/contents.sql) 补建 `idx_contents_body_block` 索引。按[结构水位说明](../../../public/schema/README.md#水位)核验并同步中英文词条。历史记录从启用后开始，无法从旧版本号还原操作者和改动。

[组合根](../../routers/providers_content.go)在工程服务就绪后创建[内容翻译服务](../l10n/README.md)。登记实体翻译槽位后，通过 `w.content.Link(contenthttp.ContentDeps{Translator: w.l10n})` 补齐内容模块的必需依赖。

[HTTP 路由](http/content_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/content/) · [相关测试](../../../public/test/content/feature/)
