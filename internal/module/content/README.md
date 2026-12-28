# content 模块 · 文章与内容来源

[文章表单](service/article_form.go)、[站点关联](service/article_site.go)、[预览](service/article_preview.go)和[发布](service/article_publication.go)分别处理文章生命周期。其他内容类型的接入查[来源注册](service/content_registry.go)，访客搜索查[公开搜索](service/content_public_search.go)。

[HTTP 路由](inbound/http/content_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/content/) · [相关测试](../../../public/test/content/feature/)
