# page 模块 · 页面文档与发布

编辑链路从[页面文档](service/page_document.go)到[节点操作](service/page_node_ops.go)。发布链路从[编译](service/page_compile.go)到[发布](service/page_publish.go)与[回执](service/page_publish_receipts.go)，地址变化另查[重定向](service/page_publish_redirect.go)。

[HTTP 路由](http/page_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/page/) · [相关测试](../../../public/test/page/feature/)

## 线上与暂存产物

[发布表](../../../public/schema/tables/page_publications.sql)用 `(page_id, lang, slot)` 唯一定位产物。同一页面和语言可同时保留线上记录 `live` 与暂存记录 `staged`。只有线上记录携带激活路径和发布时间，暂存记录按草稿版本匹配。更新或清除暂存不影响线上内容。

[发布读写](model/page_publication_model.go)按用途指定状态。依赖追踪和产物清理保护两类引用，语言撤回只清理已核验的目标。见[两类产物的独立性与约束测试](model/page_publication_slots_test.go)。

## 编译与静态访问

[站点编译选项](../../builder/publish/compile_site.go)在工程和站点归属核验通过后注入进程内节点缓存。仅正式发布且使用内嵌模板的纯静态根可复用，最多 256 条，每条估算上限 64 KiB。缓存键包含站点、路径、语言、样式上下文和有序子树。任一后代有绑定、动作、媒体背景或其他动态依赖时重新渲染整棵根子树。预览、外部模板和内容译文快照走实时渲染。详见[缓存判据](../../../pkg/builder/nodecache.go)。

正文起点符合高度条件、各设备均可见且共用同一素材的大背景或视频封面可以获首图优先级，已有图片或轮播提名时不再抢占。是否命中实际 LCP 需通过体检和访客报告核对。

[生成产物](../../../pkg/publish/precompress.go)时，为达到 1,024 字节的 HTML 生成 gzip 和 Brotli 文件。清单声明 HTML 的 Brotli 能力，读取时核对解压内容。访问端优先按客户端权重选择编码，各编码 ETag 独立。发布前检测沿用相同压缩策略。历史产物可继续读取，需重新发布才能使用新编码及最新访客脚本。

## 页面体检与发布条件

每轮移动设备模拟加载得到 [Lighthouse](../../../pkg/lighthouse/) 四个官方分类的分数。按百分制四舍五入后逐项比较，任何一项未达标都会阻止发布。各项门槛是本站发布规则。

| 分类 | 发布要求 | 常见检查内容 |
| --- | --- | --- |
| 性能 | ≥ 85 | 首屏显示、布局变化、主线程阻塞 |
| 无障碍 | ≥ 90 | 按钮名称、对比度、表单标签、图片替代文字 |
| 最佳实践 | ≥ 90 | 浏览器错误、图片比例、浏览器 API |
| SEO | ≥ 95 | 标题、摘要、规范网址、抓取指令 |
| GEO | 仅提示 | 正文、主体、站内链接、文章与商品信息 |

首轮全部达标且性能为 85 至 87 分时，使用同一份页面再测一次。两轮必须分别通过所有门槛。若第二轮未通过，展示该轮完整诊断。两轮均通过时，展示性能得分较低的一轮。`performanceSamples` 按先后顺序列出两次性能分。首次低分、缺资源或检测出错时直接停止，修复后可重新验证。

检查对象是当前语种编译出的页面。隔离环境与公网域名、服务器和 CDN 不同，分数可能与 [PageSpeed Insights](https://developers.google.com/speed/docs/insights/v5/about) 有差异。上线后通过[工程抓取](../seo/README.md)复核公网响应，通过[访客性能](../analytics/README.md)跟踪真实用户体验。自动检查无法覆盖所有无障碍要求，键盘和读屏体验仍需人工复核。

### GEO 站内自评

[自评规则](../../../pkg/seo/compliance/geo.go)按适用检查通过比例计算百分制分数。基础检查包括索引和摘要指令、单个有效 H1、可提取的正文与重复段落、段落或列表等内容结构、站内链接。对文章再检查作者和日期，对商品再检查标识、报价和库存状态。存在 JSON-LD 时检查格式，并在主体唯一时对照文章或商品名称与 H1。规则只读取静态 HTML，不能核实事实真伪或预测引用概率。自评结果不影响发布。参见 [Google 生成式 AI 搜索指南](https://developers.google.com/search/docs/fundamentals/ai-optimization-guide?hl=zh-cn)。

### 手动检查和发布时复检

画布和[展示实例](../presentation/README.md)共用[移动端体检](../../builder/publish/mobile_gate.go)。检测器只提供实测结果。发布管线负责核验四类分数、必要资源和临界复检，并补充 GEO 建议。

- 手动检查向 `POST /api/page/build` 发送 `performance=true`、当前页、语种、草稿版本和 `auditDocument`。服务端校验版本与文档，沿正式编译链路渲染，跳过草稿保存、媒体引用同步、产物归档及暂存。手动报告不能授权发布。
- 正式构建不带 `auditDocument`。传入 `performance=true` 时，`performance.scores` 返回分类分，`thresholds` 返回四项门槛，`metrics` 返回性能读数，`issues` 按分类给出检查标识与可定位节点。即使构建成功，仍要检查 `performance.passed`。拒绝发布时可以保留草稿和暂存产物，当前上线版本不变。
- [发布服务](service/page_performance.go)在激活前核验实际产物。一次正式构建的结论仅可在同一进程中复用一次，有效期 60 秒。工程、站点、页面、语种、路径、产物哈希、草稿版本和输入版本必须全部一致。没有匹配结论时现场检测，直接调用发布接口、批量和多语种发布也逐页逐语种检查。恢复历史版本、移动已发布地址、模板及区块保存不走这条检查。
- 四项中的任何一项低分或必要资源加载失败时，直接发布返回 409。检测器忙、超时或环境不可用时返回 503。检测异常可查 `publication` 日志。检测在发布事务和路径锁之前执行。

部署时同步升级应用和工作台前端，并按[词库升级流程](../../../docs/i18n-l10n-upgrade.md)更新默认翻译。旧的单项报告无法满足四项发布条件。对于有意禁止索引的页面，先确认发布策略，避免为了提高 SEO 分数意外开放索引。

### 首图和站内链接

编译器按文档顺序推荐一张首图，跳过导航抽屉、弹窗和隐藏子树。作者显式设置的加载策略仍生效。首图推荐只反映构建时的页面结构，实际 LCP 元素以浏览器检测为准。[文章列表](../../../pkg/builder/components/articlelist/cover.go)按批次读取已生成的封面尺寸，浏览器按列宽和屏幕密度选图。没有适用版本时使用原图。

正式构建的[站点文章集合](../content/service/article_collection.go)按工程、站点和语种分批筛选有效详情页。文章列表默认使用实发路径，保留静态卡片和作者指定的链接前缀。需要扫描超过 5000 个候选时会提示缩小筛选范围。自动面包屑和结构化数据跳过尚未发布的中间目录。发布完成后，已生成的静态列表仍需重建才能反映新地址。

### 部署和自检

每个执行页面构建检测或发布的服务进程都需要用非 root 用户运行在可创建用户、网络、PID 和挂载命名空间的 Linux 环境中。服务用户的 PATH 需要有 `google-chrome`、`node`、`lighthouse`、`unshare`、`ip`、`setpriv`、`socat`。本次验证版本为 Node 24.19.0、Lighthouse CLI 13.4.1 和 Google Chrome 158。可用 `npm install -g lighthouse@13.4.1` 安装对应 CLI。TMPDIR 应为可写的短路径，供临时浏览器目录和 Unix 套接字使用。部署前用服务用户和实际容器权限验证，不能通过禁用 Chrome 沙箱解决环境问题。

[检测进程](../../../pkg/lighthouse/measure.go)每轮最多运行 45 秒，每个 Go 进程同时运行一项，另允许两项等待。每轮最多等待 30 秒，名额已满或等待超时返回繁忙，取消请求释放名额。单页临界复测最多需预留两轮排队和检测时间（合计 150 秒）。`publication` 日志记录等待毫秒数、繁忙事件及临界两次读数。反向代理超时应覆盖编译与检测，多页和多语言按实际检测次数预留时间。HTML 上限 8 MiB，原始报告上限 24 MiB，最多 512 次本地请求，单个资源上限 32 MiB，累计上限 128 MiB。

检测浏览器只能访问本次页面、内嵌静态文件、共享运行时和本地媒体。配置的上传基址会映射回本地媒体目录，需保证本地文件可读。不会将草稿上传给 Google，也不会连接任意外部站点。外链图片、样式、脚本和字体请求失败会导致报告不完整，应先将所需资源转存到站内。检测不会写入访客统计，原始截图和页面片段不返回给编辑器。

在已配置隔离测试模板库的开发环境中执行以下验证，第二条会实际启动浏览器并检测发布产物。

```sh
go test -count=1 ./pkg/lighthouse
GOWP_REQUIRE_PG=1 GOWP_LIGHTHOUSE=1 go test -count=1 -v ./public/test/page/feature -run '^TestMobileAudit'
```
