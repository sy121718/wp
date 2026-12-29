# content 模块 · 文章与内容来源

[文章表单](service/article_form.go)、[站点关联](service/article_site.go)、[预览](service/article_preview.go)和[发布](service/article_publication.go)分别处理文章生命周期。其他内容类型的接入查[来源注册](service/content_registry.go)，访客搜索查[公开搜索](service/content_public_search.go)。

[文章变更](service/article_history.go)在编辑页和详情页右栏按最新记录优先展示，每页五条。操作人取自请求身份，与文章署名分开。创建只留摘要。一次保存即使改动多个字段也只计一次，内容未变或事务回滚不计数。只有能识别账号编号的记录才计入个人次数。

[文章主表](../../../public/schema/tables/contents.sql)的私有列 `meta` 保存总次数、按账号统计和最近一次操作，`item.history` 追加字段摘要。两列与文章业务数据分开，普通读取不加载，删除文章一并删除。表单、内容接口、随文保存的投放站点和批量分类在业务事务内记账。[正文画布](service/article_canvas_history.go)按本工程区块关联记录，单独保存画布不增加文章版本号。独立调整投放、修改译文、站点整页布局与发布操作不计入文章修改。

[摘要规则](../../../pkg/editlog/summary.go)只为允许的短字段展示前后值。正文记录字数，图片记录数量，画布记录涉及的组件类型，敏感项只标明发生变化。等长替换也会计数。历史明细逐次追加，不支持从摘要恢复全文。

旧库须先备份并在副本验证。按结构文件补齐主表私有列与正文区块索引，将旧 `article_changes` 按工程和文章转换为摘要，核对记录、字段与修改次数后移除旧表。同步核对[商品主表](../product/README.md)的改动，按[结构水位说明](../../../public/schema/README.md#水位)校验并同步中英文词条。未曾记录的变更无法从版本号还原。

[组合根](../../routers/providers_content.go)在工程服务就绪后创建[内容翻译服务](../l10n/README.md)。登记实体翻译槽位后，通过 `w.content.Link(contenthttp.ContentDeps{Translator: w.l10n})` 补齐内容模块的必需依赖。

[HTTP 路由](http/content_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/content/) · [相关测试](../../../public/test/content/feature/)
