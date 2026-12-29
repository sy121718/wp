# product 模块 · 商品与规格

[商品导入](service/product_import.go)、[规格生成](service/product_variant_generate.go)和[定价](service/product_pricing.go)维护商品资料。上架与公开访问分别查[上架](service/product_launch.go)、[发布](service/product_publish.go)和[公开查询](service/product_public.go)。

[商品变更](service/product_changes.go)在编辑页和详情页右栏展示，每页五条。[商品主表](../../../public/schema/tables/products.sql)的 `meta` 保存修改次数、账号统计和最近操作，`item.history` 保存[字段摘要](../../../pkg/editlog/summary.go)。私有记录与可编辑的 `metadata` 分离，普通详情和列表不读取记录。创建、保存、导入、批量状态和分类、按 SKU 调整商品价、草稿文案、描述模式和描述画布在业务事务内记录。创建、无实质改动和回滚不计入修改次数。独立投放调整、自动标签重算及删除标签造成的间接变化不计入。

描述和图片只记字数或数量，画布记录涉及的组件类型。单次摘要有长度限制，记录随修改追加。删除商品后其私有摘要也会删除。[主数据审计](../masterdata/README.md)继续负责跨对象查询、规格、库存及删除追溯。存量库按结构文件补齐两列及描述区块索引。历史回填仅使用有依据的商品主记录，按工程、商品、来源、操作、操作者与时间归组。没有可靠账号编号时只展示已有标识，不推算个人次数。

在[交易域适配](../../routers/providers_commerce.go)中，`provideProduct` 只提供公开接口所需的 Host 中间件，其他构造依赖由[生成代码](../../routers/wiring_gen.go)填充。商品模块就绪后，`readyProduct` 将商品卡片读口接入邮件服务。

[HTTP 路由](http/product_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/product/) · [相关测试](../../../public/test/product/feature/)
