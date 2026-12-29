# workbench 模块 · 可视化编辑器接线

[编辑器本体](../../../pkg/builder/editor/)提供通用机制，应用侧由[工作台](service/workbench.go)组合数据。[区块预览](service/block_preview.go)、[译文编辑](service/l10n_edit.go)和[片段输出](render/)可分别排查。本模块没有自有表。

[HTTP 路由](http/workbench_router.go) · [浏览器夹具](fixtures/) · [相关测试](../../../public/test/workbench/feature/)

## 页面发布前的性能检查

打开画布检查面板可手动重查，发布页面时也会自动检查当前设备视口。发现问题可以返回检查面板定位组件，或在原确认框继续保存并发布。修改草稿后旧结果失效。检查不改写页面或自动调整图片，模板和区块保存流程不变。

[画布检查](../../../pkg/builder/editor/src/js/editor/canvas-performance.ts)只读现有 DOM 和资源记录，不发额外资源请求。以文档起点计算首屏，对可见区域至少 120 × 80 像素的图片检查最大图懒加载、布局预留、单图超过 512 KiB 或分辨率过高的风险。另检查同步外链脚本、生效的外链样式，以及去重后可读资源合计超过 2 MiB 的情况。这些预算是编辑提示，可读字节取自资源的编码后正文大小。

[存储中间件](../../middleware/builtin/storage_cache.go)对 `/storage` 成功返回的公开内联图片设置 `Timing-Allow-Origin: null`。这会让源序列化为 `null` 的隔离画布和其他不透明源读取这些图片的资源计时与大小，不授予跨源读取响应正文的权限。外部图床、缓存和代理可能不提供可读体积。

[发布确认](../../templates/src/js/editor-app/performance.ts)最多等待画布响应 800 毫秒。未就绪、超时或资源信息不可读会明确提示。结果仅覆盖当前预览中可见的检查对象，未统计 CSS 背景图和仅在发布时注入的脚本。实际 LCP、INP、CLS 请到[访客性能报告](../analytics/README.md)查看。
