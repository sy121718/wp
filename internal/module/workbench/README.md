# workbench 模块 · 可视化编辑器接线

[编辑器本体](../../../pkg/builder/editor/)提供通用机制，应用侧由[工作台](service/workbench.go)组合数据。[区块预览](service/block_preview.go)、[译文编辑](service/l10n_edit.go)和[片段输出](render/)可分别排查。本模块没有自有表。

[HTTP 路由](http/workbench_router.go) · [浏览器夹具](fixtures/) · [相关测试](../../../public/test/workbench/feature/)

## 页面发布前的性能检查

在页面画布顶部点击「测性能」，[悬浮报告](../../templates/src/js/editor-app/audit.ts)会显示当前语种草稿的手机性能分数、FCP、LCP、TBT、CLS、速度指数及修改建议。首次点击启动检测，关闭后再点可查看报告。点击「定位到」会选中对应组件并打开属性面板。无法唯一定位的资源或整页问题提供检查面板入口。修改后点「测性能」打开报告，再点「重新验证」。手动检查本身不会保存或发布草稿，编辑内容变化后旧报告失效。

确认发布后先保存草稿，自动检测正式构建产物。**手机性能低于 85 分、必要资源未能加载或检测失败时，停止发布。** 修复后可以先验证，再次发布时会重新检测。模板和区块保存流程不变。[服务端规则与部署要求](../page/README.md)说明了运行环境、资源限制和分数适用范围。

### 预览中的静态提醒

[画布检查](../../../pkg/builder/editor/src/js/editor/canvas-performance.ts)只读现有 DOM 和资源记录，不发额外资源请求。以文档起点计算首屏，对可见区域至少 120 × 80 像素的图片检查最大图懒加载、布局预留、单图超过 512 KiB 或分辨率过高的风险。另检查同步外链脚本、生效的外链样式，以及去重后可读资源合计超过 2 MiB 的情况。这些预算是编辑提示，可读字节取自资源的编码后正文大小。

[存储中间件](../../middleware/builtin/storage_cache.go)对 `/storage` 成功返回的公开内联图片设置 `Timing-Allow-Origin: null`。这会让源序列化为 `null` 的隔离画布和其他不透明源读取这些图片的资源计时与大小，不授予跨源读取响应正文的权限。外部图床、缓存和代理可能不提供可读体积。

[检查面板](../../templates/src/js/editor-app/performance.ts)的静态检查最多等待画布响应 800 毫秒，提醒不参与 Lighthouse 评分。未就绪、超时或资源信息不可读会明确提示。结果仅覆盖当前预览中可见的检查对象，未统计 CSS 背景图和仅在发布时注入的脚本。实际 LCP、INP、CLS 请到[访客性能报告](../analytics/README.md)查看。
