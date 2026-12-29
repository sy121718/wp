# 流量能力持续实施

判据引用 [AGENTS.md](../../../AGENTS.md)，不在本文另建架构规则。改前快照：`/tmp/gowp-plugin-evolution-baselines/traffic/`。

## 本轮范围与层归属

| 位置 | 层归属 | 本轮行为 |
|---|---|---|
| `publication/model/publication_model.go` | Model | 一次读取本站启用的 active 与 redirect 路由事实，RLS 不变；不查询他域 |
| `publication/service/publication_feed.go`、新增审计子域文件 | Service | 现有 `SEOAuditService.RunSEOAudit` 读取当前站点的激活 HTML，计算可索引页面入链及产物依赖/字节事实 |
| `publication/service/seo_audit_result.go` | Service 结果 | 交付覆盖完整度、实际入链源、孤立资格、页面与站点去重资产统计及未知原因 |
| `publication/dto/publication_req.go` | DTO | 为已有审计表单增加可验证的扫描上限，默认值与范围归服务统一处理 |
| `admin/analytics/seo.html`、`components/seo_audit_result.html` | View | 现有后台入口及权限内展示新报告，取词和纯显示格式归 Jet |
| `public/lang` 的 publication 分组 | 默认词库 | 新界面完整语义词条；不在服务中取词 |
| publication 定向单测、HTTP/PG 测试 | 验证 | 真实 HTML、权限、工程/站点隔离、redirect、无索引及产物读取故障 |

沿用 `POST /api/publication/seo-audit` 的 HTML 片段协议、会话/CSRF，以及 publication 体检和 SEO 控制台双守卫，不新增路由、权限、组合根接线或数据库结构。不改商品、购物车、订单、展示实例或邮件模块。

## 保留与改变

保留原有标题、描述、canonical、图片替代文本、断链及 hreflang 体检。新增入链/孤立页和性能区块，由同次请求和同批激活产物交付。原有基础体检问题计数与新增报告分别标注，避免把“基础问题为零”写成整个站点没有改进项。

入链只计算本站可索引 active 内容页之间的实际超链接；同一来源页到同一目标只计一次，排除自链接、不可索引来源及 nofollow 链接。redirect 不是内容页，但沿本站启用 redirect 的目标解析，限制跳数并识别环。首页不算孤立页。扫描达到上限时明确交付覆盖不完整，此时零入链只表示已读范围内的观测，不判定孤立。

性能以实际激活 HTML、其中引用的本地发布资源及 JS/CSS 传递依赖为依据；按页面统计，同时给站点去重后的资产量。外部、缺失、非发布资源、无法解析或达到预算均有未知事实，不能算零。展示脚本 async/defer/module、CSS media、图片 loading/fetchpriority 和字面量动态 import 等策略事实；静态读取不伪造真实视口首屏可见性、网络耗时或任意运行时请求。

数据库路由快照在取文件锁前读取；之后按既有路径→根锁顺序读取文件，不在根锁内取业务锁或查业务表。文件读取失败保留已有真实错误出口，不产生假成功零报告。访客整页协议和 Sitemap 读取链不改变。

## 完成判据

- 已有后台表单可运行并展示两项报告；有权可见、直接无权请求被拒绝，片段错误安全且不泄漏磁盘路径。
- 单测覆盖可索引集合、重复/相对/同站绝对链接、nofollow、站内 redirect、跨站/跨工程、首页和不完整覆盖。
- 真实 PG 路由与激活文件共同验证，reserved/redirect/draft 不冒充 active 内容，产物缺失/不可读不能报告零。
- JS/CSS 传递依赖、本地内容寻址资产、外部未知、缺失与循环去重有独立断言；页面之和与站点去重不混用。
- 只跑相关定向验证，并把真实命令、通过/阻塞和后续项更新到本目录持续台账。

状态：实施中。

## MED-01：媒体可恢复批量优化

来源：Smush 的 bulk/batch 任务、暂停/恢复与逐图片统计；只吸收流程，使用本机已存在的 `media/service/media_variant.go` 编码与不可变变体路径。现有 WebP 编码依赖已通过源码及已有用例核实，不新增 AVIF 服务或外部压缩 API。

| 位置 | 层归属 | 本轮行为 |
|---|---|---|
| `media/model`、`media_optimization_jobs.sql` / `media_optimization_items.sql` | Model / 结构 | job 与逐文件结果、控制版本、领取 token/租约、源版本、固定列写原语与原子统计 |
| `media/service` | Service | 启动同事务冻结输入，暂停/恢复/取消状态迁移，领取/处理/提交前重验及实际字节口径 |
| 现有 media variant 引擎 | Service | 复用尺寸/编码器和内容指纹对象；原图只读，旧附件 generation 的结果不能发布到新版本 |
| `media/inbound/tasks` 与既有 lifecycle | 生命周期接线 | 有界媒体业务批次执行，重启接续持久记录；不改当前 queue provider/worker 配置，不新造通用队列 |
| 主 Handle、现有媒体库入口、优化页/进度片段 | Controller / View | 普通表单和原生链接；权限、状态、逐文件失败、暂停/恢复/取消与进度；终态停止轮询 |
| media contract / dto | 契约 / 基础校验 | 稳定 job/attachment 身份、选择、操作版本与业务事实；不返回已取词界面句 |
| 定向真实 PG / 文件夹具 / Jet | 验证 | 重放、并发领取、暂停/取消/换图期间迟到提交、恢复与字节等式 |

实际入口：`GET /admin/media/optimization`（选择预览/任务列表），`GET /admin/media/optimization/status`（进度片段），以及 `POST /admin/media/optimization/{start,pause,resume,cancel}`。读取复用媒体列表授权；四个写权限交由电商责任域集中 seed。需要的组合根接线留在模块现有 lifecycle 任务清单，不引入新平台服务。

每次启动包含明确选择的附件，重复身份先归一并拒绝缺失/禁用或不可处理输入；创建 job 与全部 item 原子提交。原始文件、源 generation 和摘要冻结；旧任务、旧租约或旧控制版本不能覆盖当前结果。暂停/取消使在途提交失效，取消不回滚之前已确认发布的变体。恢复使用新的控制版本继续未完成项；失败项的显式重试仍核对同一源版本。

统计以实际读取的原图字节与实际生成产物字节一一对应，展示原/目标尺寸和尺寸变化。字节增加允许为负的节省，不伪造正收益；缩小尺寸与编码变化分别说明，不声称画质相同的压缩率。相同源/变体的既有有效结果可以复用并如实标注，不能把反复执行算作多次节省。

媒体实现状态：MED-01 已落地。主入口 `/admin/media/optimization` 已从媒体库连接；任务/逐图片事实、当前版本与领取租约、暂停/恢复/取消、终态停止轮询均已接真实消费者。既有 media lifecycle 每轮最多处理两项，不依赖切换队列或开启邮件worker。失败可显式恢复；全成功与仅stale批次不可恢复为无任务queued。

本轮回读指定原件 `wp-smush-pro.zip-619c8cd165b6/wp-smush-pro/core/background/class-background-process-status.php` 的暂停/取消与处理数量、`core/bulk/class-bulk-smush-session-savings.php` 的会话累计消费者；仅吸收流程，未复制PHP实现。go_wp 的统计由每项冻结原图字节与实际产物字节计算，重复领取不重复累计；相同结果复用单独标记，负节省保留，原尺寸与目标尺寸同列。提交核验控制版本、领取token、租约、附件generation/key/digest、产物内容寻址/实际格式/字节/尺寸。旧GenerateVariants的登记事务也核对源版本，避免旧请求删除新版本记录。

`go test ./public/test/media/feature -run '^TestMediaOptimization' -count=1 -v` 四组通过（8.905s），覆盖原图保持、同字节复用、暂停取消迟到结果、租约/进程重启、换图失效、失败恢复、创建与提交原子回滚；额外WebP与负节省组通过（0.591s）。根代理另以真实PG和浏览器验证启动/暂停/恢复/出图及终态渲染，并完成媒体PG整包。截图位于 `/home/sky/.codex/visualizations/2026/12/27/01a2b726-3ffb-70d3-a7ec-29df5db7396a/media.png`。没有改原图、现有业务库或当前队列配置。


## TRF-03 实施范围：重定向与 canonical 链诊断

归属保持 publication：model 在原本站路由投影中补真实redirect_status；service 在同次已有公开产物快照中读取全部head canonical、HTML实际lang和受限目标事实，计算多跳、循环、无效/失效/未扫描/外站目标及canonical多值、链、语言/无索引冲突；Jet在既有SEO体检报告展示来源、声明、链和建议，词库补双语。保留现有守卫失败/缺HTML/预算错误及路径→根锁序，不额外查询他域或访问外网，不改变发布与访客行为。来源回读Yoast core canonical-presenter的noindex判断及Premium redirect-validator/self-redirect/accessibility的直接目标规则，仅吸收语义。


TRF-03 状态：已实现。原model投影补redirect_status；既有体检内增加Routing报告。来源、HTML实际语言、head全部canonical声明、每跳301/302和最终目标由服务交付，建议与双语在Jet。多跳/循环/失效/非法状态、不同canonical、canonical链/重定向/跨语言/协议冲突均有诊断；guard、noindex、站外与未读目标分别处理，缺主域名不假报正常。三个核心定向用例通过（0.086s），真实PG+授权/CSRF+Jet入口通过（2.525s），覆盖同工程跨站、跨工程路径不可借用、预算未知及实际链。外站fixture实际HTTP调用数为0。未修改发布记录、访客协议或线上数据。
