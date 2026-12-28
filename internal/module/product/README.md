# product 模块 · 商品与规格

[商品导入](service/product_import.go)、[规格生成](service/product_variant_generate.go)和[定价](service/product_pricing.go)维护商品资料。上架与公开访问分别查[上架](service/product_launch.go)、[发布](service/product_publish.go)和[公开查询](service/product_public.go)。

[HTTP 路由](inbound/http/product_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/product/) · [相关测试](../../../public/test/product/feature/)
