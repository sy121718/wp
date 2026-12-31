# page 模块 · 页面文档与发布

编辑链路从[页面文档](service/page_document.go)到[节点操作](service/page_node_ops.go)。发布链路从[编译](service/page_compile.go)到[发布](service/page_publish.go)与[回执](service/page_publish_receipts.go)，地址变化另查[重定向](service/page_publish_redirect.go)。

[HTTP 路由](http/page_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/page/) · [相关测试](../../../public/test/page/feature/)

## 线上与暂存产物

[发布表](../../../public/schema/tables/page_publications.sql)用 `(page_id, lang, slot)` 唯一定位产物。同一页面和语言可同时保留线上记录 `live` 与暂存记录 `staged`。只有线上记录携带激活路径和发布时间，暂存记录按草稿版本匹配。更新或清除暂存不影响线上内容。

[发布读写](model/page_publication_model.go)按用途指定状态。依赖追踪和产物清理保护两类引用，语言撤回只清理已核验的目标。见[两类产物的独立性与约束测试](model/page_publication_slots_test.go)。

## 编译与静态访问

[站点编译选项](../../builder/publish/compile_site.go)在工程和站点归属核验通过后注入进程内节点缓存。仅正式发布且使用内嵌模板的纯静态根可复用，最多 256 条，每条估算上限 64 KiB。缓存键包含站点、路径、语言、样式上下文和有序子树。任一后代有绑定、动作、媒体背景或其他动态依赖时重新渲染整棵根子树。预览、外部模板和内容译文快照走实时渲染。详见[缓存判据](../../../pkg/builder/nodecache.go)。

正文起点符合高度条件、各设备均可见且共用同一素材的大背景或视频封面可以获首图优先级，已有图片或轮播提名时不再抢占。是否命中实际 LCP 需通过浏览器和访客报告核对。

[生成产物](../../../pkg/publish/precompress.go)时，为达到 1,024 字节的 HTML 生成 gzip 和 Brotli 文件。清单声明 HTML 的 Brotli 能力，读取时核对解压内容。访问端优先按客户端权重选择编码，各编码 ETag 独立。体检统计未压缩的文件大小。历史产物可继续读取，需重新发布才能使用新编码及最新访客脚本。

## 页面体检与发布条件

普通页面和[展示实例](../presentation/README.md)共用[发布检查](../../builder/publish/performance.go)。[Go 检查器](../../../pkg/pageaudit/)在当前进程解析本次编译的 HTML，查找页面标签、候选图片和内联样式中的资源引用。它检查本地文件是否存在、可读且大小有效，不执行页面脚本，也不联网。配置的上传基址映射回本地媒体目录。其他外部资源只提示未核验，发布前应另行确认。检查不会递归加载独立样式表、解码图片或验证脚本运行结果。

- 缺少必要本地资源、无效路径、空文件或资源超限会阻止发布，返回 409。HTML 限 8 MiB，最多 512 个去重资源地址，每个本地资源限 32 MiB，HTML 与本地资源合计限 128 MiB。检查输入无效、检查中断或报告异常时停止发布，返回 503。
- 超过 512 KiB 的图片、总量超过 2 MiB、同步脚本、图片替代文字、页面标题、语言、摘要、主标题和视口等问题用于改进建议。GEO 只作自评。发布不再执行 Lighthouse 四项评分及临界复测。
- [工作台](../workbench/README.md)可在隔离画布中检查当前视口、横向溢出、首屏图片和可用资源记录。浏览器结果不参与发布授权。线上实际性能可通过[访客性能](../analytics/README.md)跟踪，公开响应可通过[工程抓取](../seo/README.md)复核。

### GEO 站内自评

[自评规则](../../../pkg/seo/compliance/geo.go)按适用检查通过比例计算百分制分数。基础检查包括索引和摘要指令、单个有效 H1、可提取的正文与重复段落、段落或列表等内容结构、站内链接。对文章再检查作者和日期，对商品再检查标识、报价和库存状态。存在 JSON-LD 时检查格式，并在主体唯一时对照文章或商品名称与 H1。规则只读取静态 HTML，不能核实事实真伪或预测引用概率。自评结果不影响发布。参见 [Google 生成式 AI 搜索指南](https://developers.google.com/search/docs/fundamentals/ai-optimization-guide?hl=zh-cn)。

### 手动检查和发布时复检

- 手动检查向 `POST /api/page/build` 发送 `performance=true`、当前页、语种、草稿版本和 `auditDocument`。服务端校验版本与文档，沿正式编译链路渲染，跳过草稿保存、媒体引用同步、产物归档及暂存。手动报告不能授权发布。
- 正式构建不带 `auditDocument`。传入 `performance=true` 时，`performance` 返回 `passed`、`checks`、`htmlBytes`、`resources`、`resourceBytes`、`geo` 和 `issues`。问题包含类别、原因、是否阻断和可用的定位信息，最多列出 100 条，保留首个阻断原因。构建完成后仍要检查 `performance.passed`。
- [发布服务](service/page_performance.go)在开启发布事务和路径锁之前重新检查待激活的实际产物。相同 HTML 引用的本地文件也可能发生变化，因此不缓存上次结果。直接调用、批量和多语种发布也逐页逐语种检查。拒绝后保留当前线上版本。恢复历史版本、移动已发布地址、模板及区块保存不走这条检查。

### 首图和站内链接

编译器按文档顺序推荐一张首图，跳过导航抽屉、弹窗和隐藏子树。作者显式设置的加载策略仍生效。首图推荐只反映构建时的页面结构，实际 LCP 元素以浏览器检测为准。[文章列表](../../../pkg/builder/components/articlelist/cover.go)按批次读取已生成的封面尺寸，浏览器按列宽和屏幕密度选图。没有适用版本时使用原图。

正式构建的[站点文章集合](../content/service/article_collection.go)按工程、站点和语种分批筛选有效详情页。文章列表默认使用实发路径，保留静态卡片和作者指定的链接前缀。需要扫描超过 5000 个候选时会提示缩小筛选范围。自动面包屑和结构化数据跳过尚未发布的中间目录。发布完成后，已生成的静态列表仍需重建才能反映新地址。

### 部署和自检

服务器构建和发布页面不需要 Node.js、Chrome、单独的检测进程或网络命名空间。服务账户需要读取内嵌静态资源、共享运行时和本地媒体。部署时同步应用、工作台前端，并按[词库升级流程](../../../docs/i18n-l10n-upgrade.md)更新默认翻译。部分开发期前端测试仍使用 Node.js 和浏览器。

在已配置隔离测试模板库的开发环境运行以下检查。真实发布用例把可执行程序搜索路径切换到空目录，验证普通页面、双语详情及商品详情。

```sh
go test -count=1 ./pkg/pageaudit ./internal/builder/publish
GOWP_REQUIRE_PG=1 go test -count=1 ./public/test/page/feature ./public/test/presentation/feature ./public/test/product/feature -run '^Test(ArtifactAudit|PresentationArtifactAudit|ProductDetailPublishEndToEnd)'
```
