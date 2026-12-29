# media 模块 · 媒体与衍生资源

[媒体管理](service/media.go)处理资源，[衍生版本](service/media_variant.go)与[优化](service/media_optimization.go)处理不同输出。资源与存储状态不一致时查[核对流程](service/media_reconcile.go)。

[HTTP 路由](http/media_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/media/) · [相关测试](../../../public/test/media/feature/)

## 发布时选择图片

[文章封面](../../../pkg/builder/components/articlelist/cover.go)和[商品画廊](../../builder/extensions/productgallery/jet.go)批量查询本地附件及其已就绪的衍生文件。同次编译会记住已查过的地址，包含没有匹配文件的结果。发布过程中不下载外站图片，也不生成新尺寸。

JPEG 根据展示宽度提供尺寸候选。PNG 使用同一附件中与完整尺寸记录一致、体积更小的 WebP，保留原图作为浏览器回退，避免 JPEG 铺白透明背景。没有合格候选时保留原图。商品画廊的缩略图与主图按各自宽度选图，灯箱和悬停放大读取原图。更新图片衍生文件后，需要重建相关页面才能更新已发布的候选集。
