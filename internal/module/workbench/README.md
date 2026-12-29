# workbench 模块 · 可视化编辑器接线

[编辑器本体](../../../pkg/builder/editor/)提供通用机制，应用侧由[工作台](service/workbench.go)组合数据。[区块预览](service/block_preview.go)、[译文编辑](service/l10n_edit.go)和[片段输出](render/)可分别排查。本模块没有自有表。

[HTTP 路由](http/workbench_router.go) · [浏览器夹具](fixtures/) · [相关测试](../../../public/test/workbench/feature/)
