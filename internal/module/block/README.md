# block 模块 · 区块与组件接口

[区块管理](service/block.go)与[组件接口](service/component_interface.go)维护复用内容。修改或删除前的影响范围查[引用关系](service/block_reference_usage.go)和[动作引用](service/block_action_references.go)。

[模块依赖](http/block_router.go)中的 `CountBlockReferences` 使用 `wire:",optional"`。[区块列表](http/blocks_handle.go)在缺少统计回调时保留 `RefCount = -1` 表示未知，只有成功读取统计后才能将无引用计为零。

[HTTP 路由](http/block_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/block/) · [相关测试](../../../public/test/block/feature/)
