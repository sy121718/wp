# 网页优化方案 · 让 Go 决定交付内容，让 TS 校验交互

先解决访客实际下载了什么，再减少开发者为了调用一次 Go 接口要写的重复代码。两件事分开验收。本文只讨论网页，画布选框、按钮态、编辑器桥接拆分和主题层级由已有专项负责。

## 谁负责什么

| 层 | 负责 | 必须保留 |
|---|---|---|
| Go 控制器、Service | 绑定输入，按可信身份与工程、站点核验，计算金额、状态和动作资格 | 每次请求重新授权，写入重验资格，真实 HTTP 状态 |
| Jet、组件模板 | 首屏结构、链接、表单、取词、成功动作、无脚本提示 | 业务 HTML 只维护一份，片段和整页共用结构 |
| 发布编译器 | 由最终文档的特征选资产，生成可重复的页面字节和共享文件 | 相同输入产物一致，离线预览自包含，访客普通 GET 只读静态产物 |
| 浏览器 TS | 输入、焦点、请求取消、校验外来数据、应用最新结果 | 不算价、不判权限、不拼业务 HTML。失败保留输入，不触发成功动作 |
| 开发工具 | 从已登记的 Go HTTP 契约生成类型，检查真实消费者 | 不将后台路由清单、反射调用器或编辑器代码送给访客 |

## 一、访客端已改了什么

Atelier 审计涉及三个页面，应分别评估。主题目录首页由独立展厅生成，历史报告记录的是 38,143 B 的客户端渲染版本，本地后续快照已有 20 张静态图片。咖啡店离线预览的 113,967 B 内联脚本是单文件交付的成本。历史正式页已外链运行时，但还有 204,646 B 内联样式。正式页需把 HTML 和所有脚本、样式一起计量。

### 样式按真正用到的控件选择

普通输入框曾因也是取色器、媒体字段、组合输入的子元素，误带整组样式。另一个原因藏在 [forms 样式源](../pkg/view/ui/src/css/13-forms.css)里，普通输入、拖拽调数、仪表盘和运营微图表共用了一个约 50 KB 的分片。命中输入框就会带上其余代码。

[控件选择](../pkg/builder/ui_css_split.go)现在检查容器与行为，保留增强下拉动态创建的浮层。将原生表单和增强控件分开选取，继续由 assetbuild 生成分片索引，保留原始级联顺序、主题变量和作者相对地址。订阅表单的控件样式从 78,796 B 降至 21,249 B，保留键盘焦点、错误、勾选和折叠规则。

**试过但撤回了统一外链 CSS。** 第一轮把达到 8 KiB 的控件样式按内容摘要外链，Chrome 二跳命中缓存时共享样式传输为零。但咖啡店六页的两份 CSS 各只用了一次，分别压缩反而比内联多传 528 B。另在 390 像素、模拟 100 ms 延迟、1.6 Mbps 下行和 CPU 四倍降速下，四种方案轮换各跑 10 次。购物车表单页首访 LCP 中位数在原始基线为 314 ms，裁剪后外链为 426 ms，提前 preload 为 390 ms，同样裁剪后内联为 262 ms。测试机有并行负载，数值只用于选择方向。保留按需内联，删除此次新增的 CSS 落盘、审计和缓存分支。

### 脚本按入口和依赖裁剪

以前已经按组件选初始化函数，但选一个倒计时仍会把轮播、灯箱等公共函数一起带上。[增强脚本组装](../pkg/builder/enhance_select.go)在发布时用已有的 Go 版 esbuild 对选中入口和公共源码做可达性分析、移除未用声明、压缩空白，再封回独立闭包。预览仍内联。倒计时增强部分从 18,520 B 降至 5,024 B，gzip 从 5,783 B 降至 1,905 B。

这是把工作移到发布阶段。缓存最多 32 个组合，以源码、选择器和初始化顺序为键，超过 128 KiB 的输入不缓存。购物车图标增强从 21,174 B 降至 7,536 B。单机短测每次清缓存再编译约 2.20 ms，复用约 11 μs。发布审计已引入 esbuild，同参数构建服务二进制约增加 28 KiB。访客请求不运行编译器。

### 同输入对照

以 `0fca6f6ce` 的样式分片索引、对应的 ui.css、选择逻辑和增强脚本组装为基线，其余组件和公共脚本使用同一份输入。使用咖啡店六份本地草稿和最小组件样本，经 `ClientAssetOptions → Compile → RenderCompiledDocument` 生成正式产物。固定语言和测试工程，不接生产库、线上媒体和站点额外注入。每份 HTML 与每个本地 CSS、JS 文件单独按 gzip 6 级估算。连续浏览时相同 URL 只计一次。单位为字节，不含图片、请求头、网络延迟和接口数据。

| 场景 | 优化前 | 优化后 | 减少 |
|---|---:|---:|---:|
| 纯标题，含默认采集 | 7,547 | 7,547 | 0% |
| 倒计时 | 12,878 | 9,221 | 28.4% |
| 订阅表单 | 35,539 | 26,113 | 26.5% |
| 购物车图标和表单 | 51,331 | 38,267 | 25.5% |
| 咖啡店首页 | 65,800 | 56,783 | 13.7% |
| 咖啡店联系页 | 44,107 | 32,029 | 27.4% |
| 连续浏览两个同类购物车表单页 | 71,632 | 49,045 | 31.5% |
| 连续浏览咖啡店六页 | 147,319 | 123,762 | 16.0% |

咖啡店首页 HTML 从 248,996 B 降至 206,999 B，其中仍有 138,521 B 内联 CSS，外链 JS 从 90,249 B 降至 79,828 B。六页去重后的本地外链脚本保持 4 个。Chrome 在 390 和 1440 像素下访问两个同类测试页，第二页共享 JS 的 `transferSize` 均为 0。使用本地静态服务和模拟业务响应，验证了表单 422 保留输入后重试、购物车读片段、搜索弹窗焦点。没有下真实订单。

最终版单独和基线交替复测各 10 次。沿用上面的移动端限速，购物车表单首访 LCP 中位数从 312 ms 到 268 ms，p75 从 580 ms 到 356 ms。该样本最大元素是提交按钮，机器有并行构建负载。结果只说明这组样本的变化，不推断线上图片首屏或 CDN 耗时。

## 二、借鉴 MyGo 的哪些做法

查阅的是 [egoist/mygo 固定版本](https://github.com/egoist/mygo/tree/cd2f9ab5cf28466b84dd6aae073f150a0705adc2)。它的[类型生成器](https://github.com/egoist/mygo/blob/cd2f9ab5cf28466b84dd6aae073f150a0705adc2/internal/tsgen/generate.go)从绑定方法和事件推导 TS 接口。[浏览器开发模式](https://github.com/egoist/mygo/blob/cd2f9ab5cf28466b84dd6aae073f150a0705adc2/devbrowser.go)由构建标签启用，页面通过 [fetch 发消息和 SSE 收消息](https://github.com/egoist/mygo/blob/cd2f9ab5cf28466b84dd6aae073f150a0705adc2/packages/bridge/src/browser.ts)。POST 的 204 确认收件，[运行时](https://github.com/egoist/mygo/blob/cd2f9ab5cf28466b84dd6aae073f150a0705adc2/packages/bridge/src/runtime.ts)按调用 ID 匹配异步结果并处理取消。普通 [js 构建的 Bind](https://github.com/egoist/mygo/blob/cd2f9ab5cf28466b84dd6aae073f150a0705adc2/ipc_js.go)为空实现。

go_wp 借鉴类型推导、请求归属和取消清理。保留已鉴权的明确 HTTP 路由，让普通请求直接从自己的响应得到结果。禁止把任意 Service 导出方法开放给网页，访客静态页不建立常驻连接。

| 场景 | 传输方式 | 浏览器职责 |
|---|---|---|
| 列表、翻页、筛选、购物车内容 | Jet 整页或 HTML 片段 | 只更新当前目标，失败保留原区域 |
| 保存、删除、确认 | Action 回执，确需公共提示用显式片段 | 验证状态和协议，再执行模板声明的成功动作 |
| 商品搜索、文章搜索 | 短 HTTP 请求返回 JSON | 输入受类型约束，输出从 unknown 解码，旧结果失效 |
| 发布进度、长任务 | 已授权的任务流 | 复用 [SSE 区域生命周期](../pkg/view/ui/src/js/ui/sse_zone.ts)，离开时解除监听，断线后读任务最终状态 |

### 首个试点只改商品和文章搜索

现有 [Go 清单](../internal/tools/writecontracts/browser.go)和[生成器](../cmd/workbench-contracts/endpoints.go)已生成 [WPBrowserEndpoints](../internal/templates/src/js/ui/browser-contracts.generated.d.ts)，本次核对有 19 项。缺口在消费端。[宿主](../internal/templates/src/js/editor-app/host.ts)和[实体切换器](../internal/templates/src/js/editor-app/entity-switcher.ts)分别组装同样的 POST，后者会把请求失败显示成空列表。它在防抖结束才递增序号，输入改变后的 240 ms 内旧响应还有机会覆盖新意图。

下面是通过 tsgo 验证的签名草案，尚未替换线上调用。它把方法、路径、编码、输入和解码结果绑在同一个键上。调用方无需手写返回泛型。

```ts
type Routes = WPBrowserEndpoints
type JsonPost = {
    [K in keyof Routes]: Routes[K] extends {method:'POST', encoding:'json'} ? K : never
}[keyof Routes]
declare function post<K extends JsonPost>(
    key: K,
    input: NoInfer<Routes[K]['input']>,
    decode: (value: unknown) => NoInfer<Routes[K]['data']>,
    signal?: AbortSignal
): Promise<Routes[K]['data']>
```

落地时在 `editor-app` 内只保留一处发送和两个解码器，对两处消费者暴露 `searchProducts(query, signal)` 与 `searchArticles(query, signal)`。端点和解码器在搜索函数中绑定一次，业务调用点无需传 URL。公共组件包只接收宿主能力。

1. **发送**。从已约束的键取路径，复用同源凭据、CSRF 头和禁止重定向策略。保留宿主与切换器各自的默认条数。客户端工程 ID 仅表达选择，服务端仍验证数据范围。
2. **接收**。复用 [readJSON](../pkg/view/ui/src/js/ui/request.ts) 核对重定向、Content-Type、Action 头、HTTP 状态与 code。仅成功后解码。商品核对 id、name、sku、slug、defaultImage，文章核对 id、title、slug、可空 updatedAt。合法 null 归一为空列表。缺字段、登录 HTML、权限拒绝、断网须提示失败并允许重试。
3. **丢弃过期结果**。每个搜索框独立持有序号与 AbortController。输入一变立即作废旧请求，再防抖。初始 ID 回填、清空、选定、关闭、卸载也参与同一序号检查。晚到的成功和失败都不能改写界面。写操作另按幂等和版本处理，取消等待不代表服务端回滚。
4. **删除重复实现**。同一提交替换两个消费者，删掉重复的 fetch、序列化分支和吞错返回空数组的逻辑。保留通用信封校验供其他请求使用。无需新增运行时路由表、全站 SDK 或消息总线。

类型原型已验证两种正确调用，并分别拦截拼错端点、GET 混入、上传混入、表单混入、错误 limit 类型、解码器错配和读取错误字段。实施时将这些用例纳入现有类型检查，再加浏览器乱序响应、初始回填晚到、403、异常结构、合法空结果和重试。两个入口必须行为一致且访客包零增量，再考虑其他数据端点。

Go 侧的 `checkBrowserEndpoints` 已核对真实 JSON 路由、DTO 和绑定方式，服务调用检查只比对方法名。给生成器补一个“换成另一个包的同名方法”的反例，优先从已解析的接收者和签名识别。再让测试用真实 HTTP 响应喂给相应解码器，避免声明通过、实际字段漂移。

## 三、下一轮按收益排序

| 顺序 | 改动 | 完成判据 |
|---|---|---|
| 1 | 完成上述两种搜索的试点，保留 Jet、Action、上传各自协议 | 两处共享同一传输与解码，错误不会显示成空结果，快速输入无旧结果覆盖 |
| 2 | [访客脚本选择](../pkg/builder/ui_script.go)按只读摘要、加购或改量、结算分别选择[商城逻辑](../internal/templates/src/js/ui/site-commerce.ts) | 只读页不含支付初始化，普通购物车不加载银行卡逻辑，结算保留重新报价、支付令牌失效和重复提交保护 |
| 3 | 拆出请求层共用的协议校验，让只读和原生写入分别按需引用。按[购物车模板](../pkg/builder/components/carticon/site_cart.html)保留后加载片段的写入能力 | 只读、动态写入、表单 422、会话过期、切换站点、迟到响应均实测。不能为追求 3～5 KB 再维护一套 CSRF 和错误协议 |
| 4 | 逐组件核对咖啡店首页剩余内联样式，先消除重复规则，再按多页内容摘要命中率判断是否外链 | 同时记录首访总量、请求数、跨页传输和首屏时长。复用率低或首屏变慢就保留内联 |
| 5 | 分列交互、采集、站点自定义脚本三项预算。若产品需要真正零脚本，提供显式关闭采集的发布选项 | 无交互、无采集、无外部注入时可执行脚本为零。启用采集时验证归因和访问统计，不能为了减重静默关闭 |

当前产物里 `request.js` 为 24,597 B，`native-form.js` 为 4,554 B，两者合计 29,151 B，旧报告的 50 KB 估算已过时。商城脚本仍有 14,603 B。纯标题使用[正式发布选项](../internal/builder/publish/compile_assets.go)时仍有 14,937 B 采集和配置。宣传和验收都应区分“零交互脚本”和“零可执行脚本”。

## 四、上线前如何判断值不值得

- **发布正确性**。重复构建比对字节，检查引用文件与 gzip、Brotli 解压后相同。切回旧发布版本时旧资源仍可用。发布失败不切换活动版本。
- **网络和首屏**。同一地区、同一浏览器和限速条件下，交替跑基线和候选各至少 10 次，分开看冷访、二跳的中位数和 p75。记录 TTFB、LCP 元素与发现时刻、CLS、请求数。若首访 LCP 稳定回退，撤回引入阻塞请求的改动，再评估跨页节省。
- **图片**。先查[首图提名](../pkg/builder/core/image_loading.go)。已有规则保护隐藏容器与非首屏轮播。按真实 LCP 元素检查宽高、响应式尺寸和加载优先级，避免给整排卡片同时加高优先级。
- **边缘缓存**。历史 745～1,170 ms 首字节耗时不能归因给 JS。对相同 Host 和路径分别回读源站和边缘，记录响应编码、缓存头、Age、命中状态、发布时间和内容摘要。[站点缓存](../internal/middleware/builtin/site_cache.go)已有可选共享缓存时间，[预压缩](../pkg/publish/precompress.go)已有 gzip 和 Brotli。先验证域名隔离、发布失效、撤站和回滚，再调整公开静态页缓存。受保护页继续 private、no-store，业务接口和预览不套用全站缓存。

### 定向复查

```bash
go run ./cmd/workbench-contracts -check
go run ./cmd/assetbuild -check
go test -count=1 ./pkg/builder ./pkg/view/ui ./internal/builder/publish ./cmd/assetbuild
GOWP_JET_BROWSER=1 go test -tags uitest -count=1 ./pkg/builder -run '^Test(SiteThemeIsolationAndOfflineArtifactBrowser|SiteNativeControlsBrowser|WorkflowDialogBrowser|PublishedVisitorWidgetAssets|PublishedCommerceWriteFields|ImageDimsAndFirstHeroPriority|HeroVisibilityAcrossPageChrome|PublishEnhanceClosure|ControlStyleDependencies|FormStyleSections|PublishedWidgetIdentityBrowser|PublishedMotionRuntimeSelection|PublishedEnhancementsExcludeCanvas)$'
go test ./pkg/builder -run '^$' -bench '^BenchmarkPublishEnhance$' -benchmem
```

这些测试覆盖发布行为和选定的浏览器场景。真实网络、线上 CDN 命中和支付结果需要独立验收。
