# 流量、SEO、性能与建站资料迁入

本专题使用本地归档作静态研究，架构判据引用 [AGENTS.md](../../../AGENTS.md)。第三方 PHP 不执行，不导入业务 SQL，不复制插件实现。

本轮已接入 go_wp：从已激活页面生成图片 Sitemap；将 noindex 页面及其 hreflang 引用排除；爬虫按实际机器人策略与页面/链接 nofollow 控制跟链。它们都沿现有发布或抓取入口生效。

## 本轮层归属与行为

| 修改位置 | 归属 | 职责 |
| --- | --- | --- |
| `internal/module/seo/service/seo_crawl_parse.go` | Service | 从抓取证据判定当前爬虫适用的索引与跟链指令、单链接跟链资格 |
| `internal/module/seo/service/seo_crawl_engine.go` | Service | 保留链接审计事实，按跟链资格决定抓取队列 |
| SEO service 定向测试 | 单元测试 | 真实爬取调度夹具证明禁止跟链没有新增请求 |
| `internal/module/publication/service/publication_sitemap_images.go`、`publication_feed.go` | Service | 在站点发布根写锁内，从激活 HTML 读取真实图片与索引策略，过滤 noindex 后生成 Sitemap |
| `pkg/seo/sitemap.go` | 基础设施 | 图片 Sitemap XML 编码、规范化、去重与确定性排序 |
| publication/seo 包内纯计算测试、`public/test/publication/feature/sitemap_images_test.go` | 单元与真实 PG 链路测试 | 手工页/展示实例、跨站、下线、缺失产物失败与旧 Sitemap 保留；新增 PG 用例归入 feature |
| 本文 | 研究文档 | 源码证据、当前覆盖、待实施与验证记录 |

保留：原有抓取预算、深度、robots.txt、URL 与目标访问限制；链接仍作为审计证据交付。

改变：`none` 同时表示 `noindex,nofollow`；页面 `nofollow` 与链接 `rel=nofollow` 不再进入扩散队列；按实际 crawler User-Agent 匹配机器人专属 meta 与 `X-Robots-Tag`，其他机器人策略不改变当前抓取行为。多个适用来源按更严格指令合并。

本地依据：`插件/wordpress-seo-28.3.zip!/wordpress-seo/src/presenters/robots-presenter.php` 将索引策略输出为页面 meta；`src/helpers/robots-helper.php` 将是否可索引作为独立事实；以此沿 go_wp 实际抓取链核对，发现记录的 `NoFollow` 未参与调度。

验证计划：表驱动覆盖 `none`、大小写、复数响应头、机器人作用域及带值指令；`runCrawlEngine` 覆盖页面禁止、单链接禁止、保留证据、`noindex` 仍可扩散。只运行相关包定向用例，不执行整仓测试。

图片 Sitemap 保留现有分组、分片、lastmod 与 hreflang 规则；新增 `image:image/image:loc`，来源仅为当前站点已激活 HTML 的 `img[src]`，不读取未发布商品或媒体资料。相对地址按页面及 HTML 首个有效 `base` 解析，支持 CDN 绝对地址；去掉片段，拒绝非 HTTP(S) 及含凭据地址。页面通用 robots 或 Googlebot 明确 noindex/none 时从 Sitemap 及其它条目的 hreflang 删除。激活 HTML 缺失或读取失败时返回错误，写出前完成全部读取，保留旧 Sitemap。

## 全量分类对照

归档的逐文件覆盖、重复、嵌套包及错误统一见 `inventory.json` / `source-analysis/`。本节记录对产品功能的人工语义对照；“已见实现”只表示已追到源码消费者，不代表与插件完全等价。

除指定归档外，补充读取了本机 WordPress 展开副本，缩写如下；这些副本可能含本地修改，不能替代原件完整性或版本差异结论。精确版本、选读文件摘要及标识符行号见 [local-traffic-evidence.json](local-traffic-evidence.json)；其中未命中的路径探针不表示相应功能不存在，已另外记录实际命中的文件。

已对进入完整缓存的原件与选读副本逐成员交叉比较：Gravity Forms、Elementor 4.2.3、Elementor Pro 4.2.2、Woodmart 的本轮选读成员摘要相同；Smush 存在版本/内容差异，Woodmart Child 选读内容也不同，故分别记录。各家族的 `archive_crosscheck` 明确列出匹配、不同、未命中或尚未缓存，不用版本号相同代替内容核对。

- `W`：`/home/sky/project/php/wp_ipi_shop/test/wp-content/`
- `I`：`/home/sky/project/php/ipi/test/wp-content/`
- `A`：`/home/sky/project/php/amigovape/test/wp-content/`
- `Y`：指定 `wordpress-seo-28.3.zip`，直接读取其中 robots、图片 Sitemap 解析/渲染/provider 文件；Premium 两套归档已展开读取，实际入口版本为 28.5 与 28.8（不以包名猜版本）。

### SEO 与前端性能

| 家族与资料 | 实际源码证据 | 对应 go_wp 与结论 |
| --- | --- | --- |
| Yoast SEO 28.3；v28.8 包内核心 | `Y:src/presenters/robots-presenter.php`、`src/helpers/robots-helper.php`、`inc/sitemaps/class-sitemap-image-parser.php`、`class-sitemaps-renderer.php`、`class-post-type-sitemap-provider.php`；v28.8 内层 `wordpress-seo/wp-seo.php` | 已见 SEO head、JSON-LD、canonical、hreflang、分组/分片 Sitemap 与发布合规检查。本轮接入激活 HTML 图片 Sitemap 和 noindex 排除；补齐抓取的 robots/跟链语义。未照搬 WordPress 动态页面渲染。 |
| Yoast Premium：`wordpress-seo-premium.zip.tar`、v28.8 package 内层 | 实际 28.5/28.8 的 `src/actions/link-suggestions-action.php`、`classes/premium-orphaned-post-query.php`、`classes/redirect/redirect-sitemap-filter.php` | 内链候选按词特征评分、排除已链接目标；孤立内容按入链数判定；重定向不进 Sitemap。go_wp 已见 `pkg/seo/scoring/linksuggest.go`、publication 断链/重复标题检查及 Page 重定向。待实施：基于**已发布页面图**的入链统计与孤立内容报告；不能拿磁盘孤立 Artifact 审计替代内容孤立度。 |
| WP Rocket | 指定归档 `wp-rocket/inc/Engine/Abilities/Options/AllowedOptions.php`、`GetOptions.php`、`CriticalPath/`、`Optimization/`；实际选项含 unused CSS、delay JS、lazyload、字体与链接预载 | go_wp 已见组件按需资产、构建期 CSS、不可变产物与 gzip/brotli。适合迁入的是构建产物性能诊断、明确的首屏/延后策略；PHP 整页缓存和 WordPress heartbeat 配置不另建一套。本轮未实现自动 critical CSS、全站脚本延迟或外部优化服务。 |
| Autoptimize 3.1.15.1 | `W:plugins/autoptimize/classes/autoptimizeScripts.php`、`autoptimizeStyles.php`、`autoptimizeCriticalCSSCore.php` | 脚本聚合/移动包含必须保留顺序与不能移动的例外；go_wp 应在构建阶段控制实际依赖，不能对最终 HTML 全量正则改写来破坏编辑器或访客交互。现有 `pkg/builder/builder.go`、`ui_script.go` 与资产构建是入口；CSS 删除与 JS 延后没有宣称等价。 |
| WP Super Cache 3.1.3 | `W:plugins/wp-super-cache/wp-cache-phase1.php`、`wp-cache-phase2.php`、`wp-cache.php` | 其产品问题是动态 WordPress 的页面缓存、失效与清理。go_wp 普通整页已直接提供激活静态产物，沿用 `pkg/publish`，不增加第二份页面缓存真源。可研究运维状态与清理可观测性，现有发布激活/撤回路径已单独测试。 |
| Smush Pro：原件 **4.3.5**，本机副本 4.1.2 | 指定 `wp-smush-pro.zip.tar` 内层 `wp-smush-pro.zip!/wp-smush-pro/wp-smush.php`；已读原件 `core/bulk/class-background-bulk-smush-controller.php`、`class-bulk-smush-session-savings.php`、`core/avif/class-avif-converter.php`；补充 `W:plugins/wp-smush-pro/core/modules/` | 原件明确有后台启动/暂停/恢复/取消、会话节省字节、AVIF 转换及外部 Hub 接入要求，不能用旧本机副本代替。go_wp 的 `media_variant.go` 已有异步缩略图/JPEG/WebP 与指纹文件名；image 组件已有响应式 source、尺寸、懒加载。待实施/未验收：节省统计、可恢复批量优化任务、超大原图治理、AVIF 等覆盖；专业服务账号未实测。 |
| Wordfence 9.0.2 | `I:plugins/wordfence/lib/wfScanEngine.php`、`models/block/wfBlock.php`、`modules/login-security/classes/controller/settings.php` | 可借鉴防护事件、拦截原因、登录加固与扫描任务的运营管理。go_wp 已见鉴权、CSRF、限流与上传策略；未实现整套 Wordfence 文件扫描/WAF 服务，PHP 插件目录扫描器不适用于 Go 单二进制发布。这里只研究应用防护入口，不涉及破解密码或保护机制。 |

### 表单、内容与沟通

| 家族与本机实际版本 | 实际源码证据 | 对应 go_wp 与结论 |
| --- | --- | --- |
| Contact Form 7 6.2-rc | `W:plugins/contact-form-7/includes/submission.php`、`contact-form.php`、`includes/config-validator/form.php` | 提交处理、配置校验与消息出口值得吸收。go_wp 已有发布表单契约、字段白名单、条件字段服务器复核、限流与通知，见 `presentation/service/site_form.go`。待完善的是通知失败后的可重放任务与运营诊断；不能用“邮件发送成功”替代已落库收件事实。 |
| Flamingo 2.6.4 | `I:plugins/flamingo/includes/class-inbound-message.php`、`csv.php` | 产品价值是收件持久化、状态、检索与导出。go_wp 已见 `site_form_inbox.go` 的工程/站点收件、状态和 CSV 导出，优先复用而不是新建第二张线索表。垃圾邮件分类与人工复核闭环尚未宣称等价。 |
| Gravity Forms 3.1.2 | `A:plugins/gravityforms/form_display.php` 的 `process_form`、`validate`、条件字段与分页处理；`forms_model.php` | go_wp 已见普通字段、条件链、honeypot 与收件。后续有价值的是多步骤表单、草稿续填、附件与字段级验证事实；本轮未做，不把客户端显隐当作授权或有效输入。 |
| ACF / ACF Pro 6.8.10 | `I:plugins/advanced-custom-fields/includes/acf-field-group-functions.php`；`W:plugins/advanced-custom-fields-pro/pro/fields/class-acf-field-repeater.php`、`class-acf-field-flexible-content.php` | 可借鉴字段组、重复字段及编辑体验。go_wp 已有组件属性/重复项与集合字段目录（`pkg/builder/core/controls.go`、`collection_registry.go`、`content_source.go`）。项目当前将自定义内容 Schema 列为非目标，故不迁一套通用 ACF 数据层；真实业务字段按所属领域建模。 |
| Classic Editor 1.7.0 | `W:plugins/classic-editor/classic-editor.php` | 这是 WordPress 编辑器切换与编辑偏好插件。go_wp 已有自己的文档与画布编辑器，不引入 WordPress 经典编辑器兼容层。保存反馈、未保存状态等体验由现有编辑器管理。 |
| RapidChat 1.0.0 | `W:plugins/rapidchat/main/engine/routing.php`、`conversation.php`、`main/privacy.php` | 有会话认领、协作、最少负载分配与隐私入口。go_wp 已见 `livechat/service/agent_service.go`、`visitor_service.go` 与独立访客接口，优先补该域的缺口。转接/多人协作/隐私保留期的完整等价性尚未逐项验收。 |

### 构建器、主题与交互

| 家族与版本资料 | 实际源码证据 | 对应 go_wp 与结论 |
| --- | --- | --- |
| Elementor 4.1.4 / 4.2.3；Pro 4.1.2 / 4.2.2 | 补充副本实际 4.2.3/4.2.2：`W:plugins/elementor/includes/base/widget-base.php`、`core/files/css/base.php`；Pro 的 `modules/theme-builder/module.php`、`popup/module.php`、`forms/module.php`、`dynamic-tags/module.php`。旧版本差异由归档清单单列 | 可迁产品模型是响应式控件、可复用模板、主题区域、动态字段、弹窗与条件。go_wp 已有对应组件文档、主题模板、字段绑定与工作流。继续在现有编译器/编辑器上补具体体验，不迁 Elementor 文档协议、PHP 输出或其运行时依赖。 |
| GenerateBlocks | `A:plugins/generateblocks/plugin.php` 实际 2.4.1；`includes/class-dynamic-content.php`、`blocks/class-query.php`、`class-query-utils.php` | 关注轻量布局与查询循环。go_wp 已有 `collection_registry.go`、`core.collectionloop` 和业务列表组件；只复用受控集合源，不引入任意 Query DSL。动态分页服务结果与画布配置的可用性仍需单独验收。 |
| Kadence Blocks 3.7.9.1 / Pro 2.8.20.1 | `I:plugins/kadence-blocks/includes/blocks/class-kadence-blocks-row-layout-block.php`；Pro 的 `class-kadence-blocks-dynamic-content-controller.php`、`blocks/class-kadence-blocks-pro-query-block.php` | 值得借鉴的是布局控件组织、动态集合、重复模板和按使用生成 CSS。go_wp 复用现有容器、重复项、集合模板与属性面板；不能把每个相似按钮/卡片注册成一套平行组件。 |
| Kadence Pro 1.1.7 | `I:plugins/kadence-pro/dist/elements/elements-init.php`、`dist/advanced-pages/advanced-pages-init.php`、`dist/header-addons.php` | 对应条件主题区域、页眉与页面级外观配置。go_wp 已见 `project/service/theme*.go`、展示模板与 layoutslot。动态用户条件要保留现有明确的访问守卫或实时局部协议，不能改成访客整页动态渲染。 |
| Kadence Starter Templates 2.3.4；Premium Starter Templates 4.7.4 | `I:plugins/kadence-starter-templates/inc/class-starter-import-processes.php`、`class-importer.php`；Astra 外包内 `astra-pro-sites-4.7.4_nulled.zip!/astra-pro-sites/astra-pro-sites.php` 的实际入口为 Premium Starter Templates 4.7.4，完整原件定位见 [全量索引](inventory.md) | 可吸收导入前依赖说明、预览、配置包校验与失败可定位信息。go_wp 已有 Blueprint、presets 与主题导入；不保留外部站点 ID 或把导入当作持续自动传播。该外包还包含下面单列的 UAE Pro 及其 NPS 依赖，不合并计作模板功能。 |
| Ultimate Addons for Elementor Pro 1.45.3（UAE Pro） | 同一 Astra 外包内 `ultimate-elementor-1.45.3_nulled.zip!/ultimate-elementor/classes/class-uael-core-plugin.php` 注册组件脚本/编辑器辅助资产，`classes/uael-config.php` 列出组件及 CF7、Gravity Forms styler | 可借鉴部件配置组织、按需资产与现有表单的视觉增强；对应 go_wp 的组件注册、Jet/CSS 与已发布 FormContract，样式器不另作收件业务。本轮未迁入整套 UAE widget、其条件与外部表单插件适配。 |
| NPS Survey 1.0.24（UAE 嵌套依赖） | `ultimate-elementor/classes/class-uael-admin.php:73,1603` 在 `admin_footer` 挂载并限定 `toplevel_page_uaepro`；独立展开包 `nps-survey.zip!/classes/nps-survey-script.php` 默认仅管理员，注册 `nps-survey/v1/rating/`，提交评分/评论及当前后台用户姓名、邮箱，默认转发至 `https://metrics.brainstormforce.com/wp-json/bsf-metrics-server/v1/nps-survey/` | 实际消费者是插件作者的**后台产品体验反馈**，不能计作访客营销问卷。可借鉴可关闭/延后提示和反馈状态；若 go_wp 建自己的后台反馈，应明确自有接收方、可选身份字段与隐私选择，和访客 analytics、站点表单收件分开。本轮未迁该反馈 SDK，也未接入上述第三方采集目标。 |
| Otter Blocks | `A:plugins/otter-blocks/otter-blocks.php` 实际 3.2.3；`inc/class-main.php` 注册 Block_Conditions、Dynamic_Content、Form_Submissions、Form_Email 等入口 | 与 go_wp 的集合、条件工作流、表单和通用块高度重叠。可从属性组织与分步交互挑实际缺口，避免再造可见性/表单运行时。外部 Stripe/AI 服务入口没有做账号实测。 |
| Spectra | `A:plugins/ultimate-addons-for-gutenberg/ultimate-addons-for-gutenberg.php` 实际 Spectra Legacy 2.20.3；`classes/class-uagb-init-blocks.php`、`class-uagb-front-assets.php`、`class-uagb-post-assets.php` | 主要价值是部件库与按页面启用资产。go_wp 已见组件就近资产与 `uiAssetsForScan`；按实际最终产物验证依赖，不把 WordPress 全站 enqueue 机制照搬。 |
| Stackable / Premium 3.20.0 | 补充基础版实际 3.20.1（原件包另核对）；`W:plugins/stackable-ultimate-gutenberg-blocks/src/block/*/block.json`；Premium `pro__premium_only/src/dynamic-content/sources/acf.php`、`woocommerce.php` | 布局/卡片/目录/表格/轮播等优先映射现有组件；高级版动态内容以当前受控 source 与 contract 实现。不能因基础版/高级版名字不同而计作两套全新业务。 |
| Slider Revolution 7.2.7 | `I:plugins/revslider/revslider.php`；本机副本 `core/src/Render/Service.php`、`Result.php` 与 `core/public/js/`（可能含本地改写） | 值得研究的是分层幻灯片、时间轴、资产清单与编辑体验。go_wp 已有 slider、imagecarousel、动效与工作流；复杂时间轴、图层触发及导入等价性未实现。不能将本机副本的结构当作归档上游原貌。 |
| Private Motion 2.1.0 / 2.2.0 / `_trash` 历史包 | 补充 2.1.0：`A:plugins/private-motion/private-motion.php`、`widgets/scroll-reveal-widget.php`、`acf-block-widget.php`、`assets/private-motion.js`；已读 `_trash/private-motion-20261105.tgz` 入口实际 **2.0.0** | 是滚动叙事、tilt/bob 轻交互及 ACF 结构块，不是电商交易引擎。go_wp 可复用现有组件、section motion、FAQ/规格表与内容集合；历史 2.0 的 JS 另有 glow/reel、reduced-motion 入口。2.1/2.2 原件差异等待逐文件对照，不能拿本机副本冒充。 |
| Astra / Astra Pro | [全量索引](inventory.md) 中 `主题/astra/astra-4.14.2.zip` 与 `主题/astra/astra-addon.zip` 的实际源码定位：header/footer、customizer、advanced-hooks、WooCommerce 展示等类与配置 | 对应 go_wp 主题变量、页眉页脚模板、响应式布局与商品展示组件。其 WordPress hook 与主题设置实现不迁入后端；可选设计预设仍需按现有组件协议重做并逐页验收。 |
| Woodmart / Child / Core | `W:themes/woodmart/style.css` 实际 8.5.2；`inc/modules/header-builder/class-frontend.php`、`lazy-loading.php`、`performance/class-lcp.php`；Core `inc/shortcodes.php`、`widgets.php`；已读指定插件目录 `woodmart-child.zip` 的 `functions.php` 只注册 child 样式 | 页眉构建、商品展示、性能设置、心愿单/对比等按真实业务与展示分开。go_wp 已有主题和商品展示；心愿单/商品对比的业务保存与同步尚未宣称实现。Child 其它资产仍需按实际用途核对，不能仅复制样式/函数文件。两个位置的 Child 包由全量清单比较摘要。 |
| IPI Driver 备份 | `W:plugins/ipi-driver/ipi-driver.php` 实际 0.1.0，描述明确为“IPI 磁轴键盘 WebHID 配置台”；挂载 `includes/class-elementor-devices-widget.php`、`class-devices.php`、`class-console.php` | 这是设备配置台与浏览器外设交互，不是物流驱动。可作为独立站点组件挂载受控静态前端，但设备协议、固件与硬件实测不属于本轮电商/流量迁入成果；不研究任何破解保护的路径。`ipi-yunexpress` 另见电商报告。 |

旧版本、重复归档、SQL/说明、打包 JS/CSS 和 `_trash` 的读取完成状态以全量清单为准；上表中的副本语义对照不改变未读原件的状态。

## 本轮验证

- `go test ./pkg/seo -run 'Test.*Sitemap' -count=1` 通过：图片命名空间、实际 XML 解码、去重、转义、1000 张上限、确定性以及既有分组/分片/lastmod/hreflang。
- publication service 图片/分组/alternate 定向单元测试通过：手工 Page 与 Presentation 路由消费同一激活 HTML 读取链，跨站目录、下线路由、相对图片、`base`、CDN、无效协议、凭据 URL、模板内图片、noindex 与退化单语种 alternate。
- SEO service robots 定向测试通过：包含日期逗号与冒号的 `unavailable_after` 不误变机器人作用域；当前/其它机器人 meta 和头、大小写、空白、复数响应头、页面/单链接 nofollow、none 和保留链接证据。
- 2026-12-27 19:07，5 项真实 PG 定向用例原样通过：新 `TestRefreshSiteFilesUsesActiveImagesAndPreservesSitemapOnMissingArtifact`，旧分组、非 active 排除、双站同步与异步隔离。未使用 overlay。
- 收尾对 `./internal/module/seo/service ./internal/module/publication/service ./pkg/seo` 各跑整包一次：SEO service 与 pkg/seo 通过；publication service 被工作区已有 `public/lang/en-US/ai.json` 的 `ErrAIBadEvtKind` 排序错误阻塞，发生在首个既有 PG receipt 用例初始化、测试主体之前。未修改词库、未跳过校验。
- 2026-12-27 19:17:47，主代理在原工作区、无 overlay 定向复测 `TestRefreshSiteFilesUsesActiveImagesAndPreservesSitemapOnMissingArtifact` 通过（1.021s），包含随后新增的“HTML 路径变为目录导致读取错误时保留旧 Sitemap”断言。
- 新增真实 PG 用例随后按仓库分层移至 `public/test/publication/feature/sitemap_images_test.go`；原模块目录仅保留旧测试所用的纯 HTML 夹具函数。2026-12-27 19:26:46，`go test ./public/test/publication/feature -run '^TestRefreshSiteFilesUsesActiveImagesAndPreservesSitemapOnMissingArtifact$' -count=1 -v` 原样通过（0.639s），未使用 overlay。
- 未配置站点域名时仍执行 noindex 过滤；仅登记已能解析成绝对 HTTP(S) 地址的图片，不虚构域名。`TestSitemapImagesWithoutConfiguredDomain` 随图片单元定向用例通过。

并发范围：`activeRoutesForDir` 沿用原有在根锁外读取数据库的顺序；激活 HTML 的读取、索引策略和图片提取、Sitemap 写出受同一发布根写锁保护。这里不提供数据库与文件系统的原子快照，也不扩成整站原子发布。已核对发布/下线的事务、路径锁与发布根锁顺序；缺失产物会中止本次写出，现有去抖调度对刷新期间的新变更按站点补跑。

## 待实施

- 图片 Sitemap 当前登记已激活 HTML 的 `img[src]`；CSS 背景、`srcset` 的额外候选、视频海报与仅在运行时加载的图片未纳入本轮。
- 外部 Google/Search Console 的真实收录效果需要站点发布后观察，不由本地 XML 测试证明。

按当前源码证据，后续优先级如下；这些仍是待实施项，不记作本轮迁入成果。

| 顺序 | 可交付功能 | 所属现有链路与验收重点 |
| --- | --- | --- |
| 1 | 已发布内容的孤立页面与入链报告 | publication 的激活产物审计 → seo 报告；按工程和站点分开、只计可索引的 active 页面，不计 draft/reserved/redirect；区分“尚未完整抓取”与真实零入链，首页不误报。 |
| 2 | 发布产物性能报告 | 构建完成后记录 JS/CSS/图片字节与传递依赖、首屏图片策略；后台消费诊断事实。先证明未启用区域不加载资产，再决定是否引入更复杂的 CSS/脚本延后处理。 |
| 3 | 表单通知失败恢复 | 现有收件事实保留，通知成为有状态、可追踪且幂等的任务；后台重试不能重复收件或重复确认。现有 `notifySiteFormContact` 的一次尝试不能视作完整投递能力。 |
| 4 | 多步骤表单与草稿续填 | 延续已发布 FormContract、服务端条件字段复核与收件归属；补步骤间校验、过期/回滚后的草稿行为，客户端步骤不能绕过服务端约束。 |
| 5 | 构建器差异化交互 | 从 Private Motion、Kadence、Stackable 的实际缺口中选择现有组件尚未表达的能力，逐一覆盖 reduced-motion、键盘、移除销毁与重复挂载；保留文档协议与资产管线。 |

心愿单、商品对比、会员/积分与漏斗涉及独立交易业务事实，需与 [commerce.md](commerce.md) 的边界一并决定，不能仅加一个前端按钮就记为完成。
