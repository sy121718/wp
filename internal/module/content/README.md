# content 模块 · 文章与内容来源

[文章表单](service/article_form.go)、[站点关联](service/article_site.go)、[预览](service/article_preview.go)和[发布](service/article_publication.go)分别处理文章生命周期。其他内容类型的接入查[来源注册](service/content_registry.go)，访客搜索查[公开搜索](service/content_public_search.go)。

[组合根](../../routers/providers_content.go)在工程服务就绪后创建[内容翻译服务](../l10n/README.md)。登记实体翻译槽位后，通过 `w.content.Link(contenthttp.ContentDeps{Translator: w.l10n})` 补齐内容模块的必需依赖。

[HTTP 路由](http/content_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/content/) · [相关测试](../../../public/test/content/feature/)
