# product 模块 · 商品与规格

[商品导入](service/product_import.go)、[规格生成](service/product_variant_generate.go)和[定价](service/product_pricing.go)维护商品资料。上架与公开访问分别查[上架](service/product_launch.go)、[发布](service/product_publish.go)和[公开查询](service/product_public.go)。

在[交易域适配](../../routers/providers_commerce.go)中，`provideProduct` 只提供公开接口所需的 Host 中间件，其他构造依赖由[生成代码](../../routers/wiring_gen.go)填充。商品模块就绪后，`readyProduct` 将商品卡片读口接入邮件服务。

[HTTP 路由](http/product_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/product/) · [相关测试](../../../public/test/product/feature/)
