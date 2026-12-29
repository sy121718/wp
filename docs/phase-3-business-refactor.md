# 第三阶段重构任务书：按后台业务操作链验收

基线：2026-12-29，`7ffb65e31`。本文是执行计划，不是验收报告。开工先重校当前提交、未提交差异、路由和消费者。第一阶段的[框架契约](framework-contracts.md)和第二阶段的[交互退役与模板迁移](ui-business-migration/README.md)是起点，不重新建设。

**验收单位是某个角色完成一次业务操作。** 从可见入口出发，经筛选、详情、编辑或抽屉，追到请求绑定、授权、Service、Model 和跨域契约，再核对响应、确认、刷新、回程、失败恢复，最后从独立来源读回结果。只读链也要用已知样本核实数据。没有直接页面的模块从调用方进入，直到任务、账本或激活产物。核实合规即可保留，不按文件数、页面改版数或删除行数计进度。

## 1. 交接与开工顺序

| 顺序 | 分发范围 | 交回后才能做什么 |
|---|---|---|
| 1 | S00 重校边界，S01 准备隔离样本、身份及共享入口；先读[全仓规则](../AGENTS.md)、目标模块 README、[模板](../internal/templates/CLAUDE.md)与[测试](../public/test/CLAUDE.md)约定 | 给首批每条链标出实际入口、权限目标、事实来源、回读点和待决项；缺样本不动实现 |
| 2 | A01 主数据先跑通一条只读链；A02 再跑一条写入链。并行只读核实 A03–A05 的站点口径，提交 D1–D4 给业务负责人 | 先交点击与直达差异、实际写入对象及回程证据；未决项只做现状刻画、非破坏性验证，不据此改写语义 |
| 3 | A03–A05 按决策补齐文章、分类、模板与投放；沿 A06–A09 追至编辑、导航依赖、任务和访问面 | 逐项排除跨站误读误写、假发布和回执未收敛；涉及同一契约的上下游在同批完成，不能先换一端 |
| 4 | B01–B04 商品与订单入口；B05–B08 采购库存、支付与履约；B09–B14 客户、权益与交易联动 | 先建可对账的商品、仓库、客户、订单样本，再验证预留、结算和冲回；被依赖的契约随使用链提前核查，不等整域完工 |
| 5 | C01–C12 平台、运营、报表、智能与沟通；S00 反向复核全域 | 依赖真实业务明细的指标在来源链后复核；无依赖的模块可提前取证。未归属入口、缺正向证据、未决项不得静默结项 |

主会话只规划、分发、接收结论；一条链交一个编辑责任人，另由验证人独立复跑。可并行互不改写同一文件或契约的链。每次下发 `编号/子动作、基线、范围与禁区、样本、期望、证据出口、依赖`。先写判据和层归属，定位最早分歧；按最小完整链一次改完生产者、消费者及过期断言，再集中定向验收。不为保旧测试留兼容、别名、双轨或转发层。若问题确属底座，交最小跨业务复现和影响面，单独裁定，不顺手扩建通用框架。

本文中**已核**仅指所列源码路径或历史快照可查；**参考**指已有做法或用例，只证明原断言覆盖的片段；**待查**指需真实装配、样本或浏览器验证；**待决**指不同语义都合理，需业务负责人选定。下表所有操作的第三阶段实测均为待查，不能从源码、历史绿灯或 HTTP 200 推断完成。

## 2. S00 范围与增量对账

| 基线来源 | 复核口径 | 本期补证 |
|---|---|---|
| [模块索引](../internal/module/CLAUDE.md)与 `internal/module/*/` | 实有 46 个目录，索引列 45 个，漏 `giftcard`。第 4 节按真实目录给每个模块一个主责链接 | 不按模板目录推归属；同一操作只有一个主编号，其他模块记为协作和回读方 |
| [当前模板.tsv](ui-business-migration/当前模板.tsv) | 490 路径 = 应用后台 440（175 整页、170 局部或布局、95 抽屉）+ 公共后台 42 + 工作台 8。按 12 月 29 日分类，不混用 28 日快照 | 从整页、布局、块、抽屉和共享部件反查所有宿主；工作台另核宿主与预览协议。模板不是操作，多个入口即使共用一块也要分别验证 |
| [逐路由撤权.tsv](ui-business-migration/逐路由撤权.tsv) | 方法和模式去重 528 条、530 场景；订单详情有全部、待处理、已完成三种替代授权。364 个 GET 场景中 270 有 200（含 11 个超管分支），91 为 85 个 400、3 个 404、3 个 422，另 302、403、409 各一 | 270 仍查结果与后续操作；91 补合法入参或实体并保留拒绝断言；另三项分别验邮件跳转、已完成权限与订单状态、改地址资格，不能统改 200 |
| 同一撤权快照的 166 个 POST 场景 | 授权后未提交，仅有撤权拒绝证据；含写入、预览等，不能推断 166 个业务缺陷或全仓没有正向测试 | 逐场景关联已有正向用例，复核身份、接线与回读是否齐全，再补缺口。预览等无写操作反证无持久副作用 |

**开工和每批收尾重复以下对账，不复制 TSV，不新建平行总账。**

1. 从仓库根执行下列只读核对。第一组比较实际目录与本书主责链接，差集和重复均应为空；第二组比较真实模板与现有清单，变化按[清单门禁](../public/test/architecture/ledger_freshness_test.go)核实。以下用 Bash，TSV 均去表头。

```bash
git rev-parse --short=9 HEAD
git status --short
mods() { grep -oE '\(\.\./internal/module/[a-z0-9_]+/README\.md\)' docs/phase-3-business-refactor.md | cut -d/ -f4 | sort; }
comm -3 <(find internal/module -mindepth 1 -maxdepth 1 -type d -printf '%f\n' | sort) <(mods)
mods | uniq -d
inv=docs/ui-business-migration
comm -3 <(find internal/templates/admin internal/templates/workbench pkg/view/ui/templates/admin -type f -name '*.html' | sort) <(tail -n +2 "$inv/当前模板.tsv" | cut -f1 | sort)
tail -n +2 "$inv/当前模板.tsv" | cut -f2 | sort | uniq -c
tail -n +2 "$inv/逐路由撤权.tsv" | cut -f1,2 | sort -u | wc -l
tail -n +2 "$inv/逐路由撤权.tsv" | cut -f1,6,7 | sort | uniq -c
```

2. 按第 7 节从[真实装配](../internal/routers/routes_audit_test.go)取 `METHOD + 路由模式`，关联 `HANDLER / NAMED / PROTOCOL / AUTHZ / RESOURCE`、附加守卫和代调目标；再按主授权分支、附加权限组合、入口来源拆场景。与撤权表双向比对：同范围 HTML 缺项、已退役项、协议或权限变化分列。详情的替代授权不可去重丢失；[撤权用例](../internal/routers/admin_revocation_test.go)筛选的是 HTML 页面和片段，不是全部协议。
3. 正向从菜单、工作台、个人区、直达、空态、行内、批量、表单 `formaction`、局部读取和 TS 请求追到路由；反向由路由找实际调用方、绑定和渲染块。另扫 Action、JSON、上传下载、独立预览、流、无菜单入口、代调及相同 Service 的开放接口。查[装配](../internal/routers/assembly.go)、[跨域接线](../internal/routers/install_wiring.go)、[后台任务](../internal/routers/background_tasks.go)、`inbound/tasks`、回调、契约实现和生成源，补出无 HTTP 的生产者与消费者。访客、开放接口和第三方只追本次业务的输入、结果及隔离边界，不重做整站、编辑器内核或外部系统。
4. 每项归入一个任务子动作，例如 `A02/空态新建`，在现有用例、验收回报中用原 TSV 路径或方法、模式、授权场景作引用；无关联时注明独立协议、仅内部调用、开关禁用、已退役或待追，附依据。矩阵给的是**起步链，不是抽样上限**。同域其余路由、字段、按钮和任务就地补子动作，不能被代表用例覆盖掉。
5. 对比批前批后新增、变更、删除和未映射集合（含未跟踪文件）；计数相同也查改名与权限漂移。新增必须有主责、消费者和验证，删除反查旧名、引用、种子、构建清单与外部契约。实际实施发生模板增删时按既有规则维护当前清单与复核关系，不改写历史结果；本任务书不改既有台账。豁免和待查项不能用改分母消失。

## 3. 每条链的六维判据

实施前把每行落到本链的实际文件、符号和测试，注明要动、保留、退役的对象。没有某一层就写依据，不为凑层加代码。

| 维度 | 该保留或交还的职责 | 需定位并退役的形态 | 验收问题 |
|---|---|---|---|
| 业务事实 | Service 给出查询条件、排序、范围内总数、分页、状态、动作资格、金额和版本；Model 按相同条件查本域表、聚合与加锁。业务译文、快照是数据 | 控制器算资格、查库、逐行拼投影；Jet 或 TS 再算数量、金额和状态；把读取失败当零值 | 空、零、未知、无权限能否区分？明细、总数、导出和保存后的结果是否按同一时点、单位、口径成立？ |
| 数据范围 | 身份与工程授权来自可信上下文；工程归属和 RLS、站点空间与销售范围、语言、本人或分配对象分别核实。Service 在写时重验归属和资格 | 用列表范围决定写目标，拿隐藏字段或按钮显隐当授权，跨域直连、循环查数 | 同工程 A/B、异工程 Q、个人与工程空间分别能读写什么？批量中混入不合格项会否部分写入？ |
| 请求协议 | 路由在守卫前明确协议。控制器按声明绑定 Query/Form/JSON 或上传，DTO 做基础校验，传上下文、编排服务、选出口。逐一核对 CSRF、主守卫、附加及代调授权 | 猜协议、手读字段、同义绑定包装、重复入口、任意返回地址、错误假成功 | 实际提交键、类型、重复值、缺省与显式清空是否到达服务？拒绝时协议、真实状态、对外消息是否正确？ |
| 模板分层 | Jet 负责结构、命名路由与界面 URL、取词、展示格式、权限显隐和成功动作；整页与片段共用区域，独立抽屉有正确片段根 | Go 拼界面链接、格式化展示、选样式；改名后把整页加工移进 Service；模板重算业务或复制公共控件 | 展开后表单归属、真实链接、目标、标题、空态和列位是否随授权正确？不添加说明性正文掩盖问题 |
| 交互行为 | 原生表单、链接和现有公共交互优先。TS 只管事件、输入、请求生命周期、焦点和必要的结构化消费 | 用本地页签冒充远程查询、重复注册、假刷新、失败清空表单、旧响应盖新结果、恢复旧交互运行时 | 点击和直达是否同义？确认取消、双击、关闭重开、重挂、前进后退、窄屏键盘和迟到时是否可继续工作？ |
| 业务闭环 | Service 决定事务、锁、批量和幂等；同一事务用同一连接，跨域走窄 contract 批量读写并核真实接线；提交后任务、回执和访问面分段收敛 | 跨域导入 Model/Service、扩增直联例外、吞错、用已入队冒充成功、结果未知即重复外发 | 新事务或独立读取能否证明目标变化一次、非目标未变？回滚、重试耗尽、迟到回执后能否核对与恢复？ |

**响应分流**：整页和局部取真实 Jet HTML，片段校验完成才交换。纯消息用 Action（`X-UI-Action: 1`），公共 HTML 成功提示显式 `SuccessFragment()`，数据消费者保留 JSON；回执和数据的 `code` 等于 HTTP 状态。预览文档、文件、流按各自协议测。不把 JSON 当 HTML，不用响应下发 DOM 或导航指令。只有匹配发起请求的有效成功响应才能触发所声明的关闭、替换、刷新或跳转；不能统一规定保存即关抽屉。错误走共享安全出口，保留输入与纠错位置，不回显内部异常。

## 4. 全域任务矩阵

每个模块名链接到主责说明；同一模块的后续动作沿用主责。下列回读均在隔离环境执行。依赖项可在主责批次前被其他链调用，调用者要交本次消费证据；主责仍要查遍本域入口。

### P0：先解决读错、写错目标与发布口径

| 编号 | 主责 | 要走的操作链 | 分歧与独立回读 |
|---|---|---|---|
| S01 | 共享壳与入口，贯穿全批 | 登录、侧栏与首页、切工程/语言/主题、我的入口、局部和错误页、退出；从[后台布局](../internal/templates/admin/layout.html)追[公共部件](../pkg/view/ui/templates/admin/partials/)和宿主 | 对照实际资源树、会话和偏好；新请求与重新登录确认生效。独立文档不套后台壳；同宿主重复挂载不多发请求 |
| A01 | [masterdata](../internal/module/masterdata/README.md) | 业务变更后查逐条记录、按实体汇总、单实体时间线、返回 | 同批记录按实体分组核对总量、最新变更与行；变更日志不是库存流水，不新增手工写日志入口。详见第 5 节 |
| A02 | [page](../internal/module/page/README.md) | 页面列表两种新建、详情、编辑、取消与回执；另核批量删除/发布、缺译、语言排除恢复、重定向、过期重建 | 回读页面归属、草稿、修订及各语言结果；详情入口与工作台对应同一 ID。批量逐页执行与事务边界单独查，不把逐页成功认作整批原子 |
| A03 | [content](../internal/module/content/README.md) | 文章列表、导出、详情、编辑投放、正文模式、导入页面与预览；分类树、批量归类、归档与自定义落地页切换 | 文章修订、分类关系、目标集合、复制页面归属分别读取；分类归档不能套用文章详情状态，查公开检索和集合消费者 |
| A04 | [contenttemplate](../internal/module/contenttemplate/README.md)、[presentation](../internal/module/presentation/README.md) | 我的/全部模板、版本启用、条件与站点绑定、影响与删除；详情实例切模板、改地址、重建、投放撤回；表单收件箱状态、导出、通知重试 | 比较模板版本、实例配置、语言账本及实际激活；另从测试提交读收件、状态和通知记录，避免把 `/admin/pages/form-inbox` 归给 page |
| A05 | 文章与实例联合，A03 发起、A04 落地 | 对比单项发布、重发、批量发布、批量转草稿及单站撤回 | 按 D1–D4 定范围；回读每站每语言的实例、路由、回执和激活产物，反查文章与非目标对象 |
| A06 | [navigation](../internal/module/navigation/README.md) | 列表/面板/工作台添加来源、移动、删除、切站预览 | 读回菜单树、顺序、目标站路径及失效任务；重建后查实际导航，撤回的目标不得串到另一站 |
| A07 | [workbench](../internal/module/workbench/README.md)、[blueprint](../internal/module/blueprint/README.md)、[block](../internal/module/block/README.md) | `/admin` 首页与 `/workbench` 分验；从页面保存私有蓝图再建页，编辑区块、预览、保存、历史恢复，检查引用与重建 | 在所属模块回读文档、版本、引用和影响集；工作台没有自有表。蓝图仅初始化，内容模板持续参与构建；预览不等于发布 |
| A08 | [build](../internal/module/build/README.md)、[artifact](../internal/module/artifact/README.md) | 页面或实例触发构建、失败重试、超时回收；从产物详情反查来源与回收候选 | 查任务持有人、次数、终态、产物哈希与引用；同输入字节一致，旧任务不盖新版本，回收不伤在用产物 |
| A09 | [publication](../internal/module/publication/README.md) | 发布、改路径、回滚、下线、未完成回执重放，站点文件刷新 | 读路由和回执，再按站点空间、Host、语言、路径比对激活内容、旧路径、站点地图与订阅源；普通访客 GET 不回查控制库或运行 Jet/AST |

### P1：商品、交易与客户权益

| 编号 | 主责 | 要走的操作链 | 分歧与独立回读 |
|---|---|---|---|
| B01 | [product](../internal/module/product/README.md) | 全部/我的商品筛选、翻页、详情/编辑、分配、保存或取消；导入、上架、预览与发布记录 | 复开商品确认字段、归属、状态；对照筛选、导出、投放与有效发布，不能凭上架判可售。回程和标签见第 5 节 |
| B02 | B01 的分类、品牌、标签、属性与规格 | 树形维护、套用落地模板、标签命中翻页；生成变体、定价、组合与绑定库存 SKU | 查树与绑定关系、命中明细和总数；按变体 ID 核价格与库存映射。无资格行不会混入批量，失败保留更正入口 |
| B03 | [order](../internal/module/order/README.md) | 全部/待处理/已完成/我的、详情、利润片段、分配、备注、取消；新建、导入预览与确认 | 查订单、操作日志、分配结果和来源列表。按状态与附加权限分开验证，对照只读、无列表权和保存后状态移出筛选 |
| B04 | B03 的履约与售后 | 预留、换货/调项、分包发货、承运商与轨迹导入、完结；退货审核、收货、原路退款 | 比对订单行、包裹、出库与回补、售后单、退款记录和额度；拒绝重复发货/超退，状态竞争不能重复扣减 |
| B05 | [purchase](../internal/module/purchase/README.md) | 货源、采购全部/我的、新建、分配、详情、生产、在途、部分收货、退货、账单 | 读采购行、在途余量、收货批次、关联库存和财务明细；重试不得双入库。与 B06 共用单据样本 |
| B06 | [inventory](../internal/module/inventory/README.md)、[correction](../internal/module/correction/README.md) | 仓库、SKU、原因、调整与批次核对；调拨申请、审批、发出、收货或退回；由库存/采购入口更正与冻结 | 分仓按期初和流水重算期末，核预留与在途；反查更正历史、冻结资格和原单，复合权限缺一不得继续 |
| B07 | [payment](../internal/module/payment/README.md)、[fx](../internal/module/fx/README.md) | 渠道设置、测试、交易与回调详情、退款；本位币、手工汇率、同步与待折算 | 本地替身模拟成功、超时、重复及乱序回执；对齐原单、币种、汇率时点、整数分与冲正。处理未知结果先核账 |
| B08 | [cart](../internal/module/cart/README.md)、[funnel](../internal/module/funnel/README.md) | 弃购筛选、备注、召回配置与记录；加购活动保存后核对报价、接受/拒绝与订单交接 | 查召回尝试、优惠绑定、购物车与成交金额；同一次确认只生效一次。访客侧只验相关消费 |
| B09 | [customer](../internal/module/customer/README.md)、[user](../internal/module/user/README.md) | `admin/user` 对应客户列表、创建、详情、禁用/解锁、导出；核账户及会话消费者 | 客户页由 customer 挂载，user 提供访客身份；核账号状态、归属、后续会话行为和导出范围，不混后台账号 |
| B10 | [membership](../internal/module/membership/README.md) | 等级与权益、会员内容开关、客户页手工指定、恢复自动、批量评估 | 客户模块读编辑数据，会员模块写；跨有效期回读分配、权益与受限内容，区分未开通、无数据和拒绝 |
| B11 | [loyalty](../internal/module/loyalty/README.md)、[giftcard](../internal/module/giftcard/README.md) | 积分策略、订单入账、同步、兑换与到期；礼品卡发放、变更、扣款与退款 | 逐账户比余额与批次/流水，重复事件不重复记账；禁用、过期、并发不足和异站选择分开验证 |
| B12 | B03 的优惠、税费与设置 | 全部/我的优惠券、批次创建与导出、折扣规则、税区、订单及通知设置 | 下单报价与核销、撤销、额度及计数一致；页面可读、各设置保存和导出权限分别验，不能共用一个放行结论 |
| B13 | [affiliate](../internal/module/affiliate/README.md) | 推广计划、成员状态、归因订单与结算 | 读成员、归因、佣金和结算记录；无效成员、重复结算及退款后口径按规则核对 |
| B14 | [subscription](../internal/module/subscription/README.md) | 方案编辑与启用、订阅控制、到期续期 | 对照投放、有效发布和 SKU 资格；查订阅周期、下一次时间、续期订单，停用或重复调度不重复生成 |

### P2：平台与运营全覆盖

| 编号 | 主责 | 要走的操作链 | 分歧与独立回读 |
|---|---|---|---|
| C01 | [admin](../internal/module/admin/README.md) | 管理员、角色、资源、数据规则授权与撤回；我的资料、密码、首页偏好、审计 | 检查生效策略、菜单、直接访问和审计；旧会话下一请求与新登录分别验证。业务 `/admin/my/*` 由对应域验本人范围 |
| C02 | [project](../internal/module/project/README.md) | 工程创建、站点切换、默认站、域名绑定、启停、功能、主题与外观 | 创建入口也查 page 路由；核工程、站点、Host 快照及功能实际消费者。未知或停用域名不回落，域名验证用本地替身 |
| C03 | [sysconfig](../internal/module/sysconfig/README.md)、[i18n](../internal/module/i18n/README.md) | 系统参数、外观、字典、诊断；界面词条编辑与切换语言 | 回读存储与新请求运行值，拒绝后原值不变；核中英文与额外语言、运营译文不被覆盖。站点设置另归 C02 |
| C04 | [security](../internal/module/security/README.md) | 后台安全设置、站点规则、事件筛选、复核与报表 | 用隔离事件核配置生效、队列处理和统计；区分已接收与已保存，普通和受限观察入口分别验，不依赖外部实发 |
| C05 | [overview](../internal/module/overview/README.md) 与订单、客户报表 | 库存与采购概览、未结/逾期账单局部；订单、商品概览与客户 RFM、分群和流失明细 | overview 组合只读契约，无独立表和 Service；在来源模块按相同窗口重算明细与合计，局部失败不能伪装为零 |
| C06 | [analytics](../internal/module/analytics/README.md)、[seo](../internal/module/seo/README.md) | 分析汇总、路径、流量和搜索报表；系统连接与站点绑定、同步、巡检与报告 | 固定站点、语言和时段验采集缓冲落地、同步游标与指标；采集处理器 204 不证明入库。外部数据源全用本地样本 |
| C07 | [l10n](../internal/module/l10n/README.md) | 译文目录、槽位编辑、保存、导入导出、自动翻译进度及缺译回跳 | 读实体版本、语言、路径与任务终态，核重新构建后的目标语言；不混 C03 界面词条 |
| C08 | [media](../internal/module/media/README.md)、[comment](../internal/module/comment/README.md) | 上传、选择、替换、引用与删除、优化暂停恢复；评论筛选、审核与导出 | 查文件、资源行、衍生物、引用和任务；按目标实体核评论状态、可见结果与导出，引用冲突或失败不留假成功 |
| C09 | [mail](../internal/module/mail/README.md) | 联系人导入与分组预览、模板试发及回滚、全部/我的活动、自动化启停与运行详情 | 本地 SMTP 核收件集合、退订排除、任务、尝试和日志；超时重试不重发，预览不计送达 |
| C10 | [webhook](../internal/module/webhook/README.md)、[imbot](../internal/module/imbot/README.md) | 从实际配置/接口查端点与事件、投递失败重试；机器人账号绑定、启停、测试与报告运行 | 对照事件 ID、目标、绑定、重试次数与本地接收记录；无直达页从业务事件或消费接口验，不新增菜单 |
| C11 | [ai](../internal/module/ai/README.md)、[knowledge](../internal/module/knowledge/README.md)、[skill](../internal/module/skill/README.md) | 个人/工程工作台、会话与任务流、提供方配置、令牌范围、待确认操作与审计；文档入库、检索、技能启停和版本恢复 | 对照[个人装配](../internal/routers/aiworkspace/manifest.go)、身份、来源、运行快照和任务终态；取消不执行、确认一次，断流可回查。用本地模型替身与离线样本 |
| C12 | [livechat](../internal/module/livechat/README.md) | 接待设置、会话列表与详情、接管、回复、交回与结束 | 核坐席归属、消息记录和测试访客收到的顺序；并发接管、断线恢复与跨站隔离分别验 |

## 5. 首批交付卡与待决事项

### A01：主数据视图不是两张已加载的表

- **已核**：[处理器](../internal/module/masterdata/inbound/http/masterdata_handle.go)按 `view` 只取一组。默认 `records`；`entities` 取第 1 页、50 条；单一 `entityType` 加 `entityId` 强制走时间线。[模板](../internal/templates/admin/masterdata/masterdata_changes.html)用 `x-tabs` 本地切面板，筛选表单没有 `view`。处理器还构造视图和实体链接、格式化时间与值；模板头关于两张表已渲染的注释不能当事实。
- **执行**：在 P 下经商品、仓库等实际写入口造同实体多次变更、不同实体及超过 50 个实体，Q 放同名对照。先记可独立核对的行和分组，再从 `/admin/masterdata/changes` 双向点击，与直接访问 `?project=P&view=entities`、刷新结果比较。重复传 `entityType`、`action`，加日期、关键词，进时间线、翻页、返回、重置、换工程。分别测真空、读取失败、被拒绝。
- **交付**：优先让服务器查询对应真实 GET 导航，不能只显示未加载面板。筛选留视图与多值，进入时间线覆盖实体维度，退出恢复原汇总条件；区分显式重置与回程。Service 给总量和分页事实，URL 与纯显示交 Jet，删除失效分支和注释。第 51 条用于证明上限，是否把摘要改成完整分页需单列产品选择；不得把前 50 当总数。

### A02：同一新建意图不能落到另一站

- **已核**：[列表](../internal/templates/admin/page/pages.html)顶部 `/admin/pages/new-drawer` 可带 `siteId`，工程空态 `/admin/pages/new` 只带 `project`。[新建整页](../internal/templates/admin/page/page_new.html)返回/取消和[创建回执](../internal/templates/admin/page/components/page_created.html)的列表链接只带工程。[范围解析](../internal/module/page/service/page_admin_scope.go)在未选站时列表不限定站，新建选默认或首站；显式站不能被静默换掉。[处理器](../internal/module/page/inbound/http/pages_handle.go)内另有路径处理、语言状态和 `formatReceiptAge` 等职责，按本链分开归位。
- **执行**：P 默认站 A、非默认站 B（`S2` 为 B 的真实 ID），访问 `/admin/pages?project=P&siteId=S2&keyword=不存在`，不加语言，取工程空态。分别从顶部、空态及带站直达进入，用不同草稿路径各创建一次；另测未选站、仅一站、无可选站、无权站、不可见蓝图、冲突和双击。再从有数据的语言/状态多选及第二页走详情与回程。
- **交付**：比选中站、实际 Form、提交记录及独立查得的页面/草稿 ID；B 成功时 A 和 Q 零变化。`POST /admin/pages/create` 成功用 HTML 回执就地替换表单，保留编辑新页与有权返回列表的选择，不强制关闭或刷新。检查顶底返回、取消、关闭、成功链接的来源与合法筛选；新页不匹配原筛选时以 ID 回读，不强塞列表。失败保留输入且无额外页面。

### A03–A05：先确定“已发布”和“转草稿”指什么

夹具共用 P/A、P/B、Q/C，另备单站工程。工程默认语言 L1 和第二语言 L2，站点模板、标题、路径设可区分标记。至少有未投放、显式停用、仅投放无实例、有实例无激活、仅 B/L1 激活、仅 B/L2 激活、A/B 同路径不同产物、待切换或激活不匹配的样本。每次只改变一个条件，不以“列表看到了文章”证明某站已上线。

| 待决编号 | 已核的当前行为 | 业务负责人须明确的选择与验收反例 |
|---|---|---|
| D1 列表与详情 | [文章列表](../internal/module/content/service/article_read.go)经[默认语言索引](../internal/module/presentation/service/presentation_public_index.go)到[跨站查询](../internal/module/presentation/model/presentation_public_index.go)，排除 `path_pending`，每实体取排序后首条符合条件的路径，不验实际激活；[详情发布块](../internal/module/content/service/article_publication.go)按选定站读实例及激活路径，[缺省取默认站](../internal/module/content/service/article_site.go) | 列表、筛选、计数、导出究竟表示工程下任一站的记录、默认站还是选定站/语言的有效发布？仅 B 有发布时，列表链接应进哪站、哪种详情？明确工程聚合与单站差异，不强求显示相同 |
| D2 预览 | [ArticlePreviewFrame](../internal/module/content/inbound/http/article_preview_handle.go)传工程、类型和实体 ID，没有传站点、语言或实例；不能仅据此断言最后预览哪站 | 预览的是已保存实体、指定站实例还是线上版本？缺实例、未保存、不同模板、缺译时允许何种回退或提示？检查实际文档标记、资源和预览前后无发布副作用 |
| D3 投放资格 | [内容保存](../internal/module/content/service/content_service.go)区分未提交目标与显式替换/清空；[投放检查](../internal/module/presentation/model/publish_target_model.go)显式停用阻断，无记录本身不阻断；[撤回](../internal/module/presentation/service/publish_target_service.go)保留实例与编辑配置，清发布指向并登记回执 | 无记录是否仍允许发布？显式清空对已有配置应产生哪些结果？分验省略、空集合、仅 B、A/B、读取不全及混入 Q；不能把读取失败解释为清空，也不能将“未阻断”解释为已投放 |
| D4 单项、批量与下线 | [单项与批量入口](../internal/module/content/inbound/http/article_publish_handle.go)中单项写经 `ArticleWriteSiteID` 仅单站可省略目标；批量发布取默认站。[批量转草稿](../internal/module/presentation/service/detail_batch.go)按工程和文章集合删除匹配的各站详情实例与路由，保留文章；不等同于 D3 撤回 | 发布与转草稿各按默认站、指定站、投放集合还是全站？是否保留定制实例、哪些语言受影响、确认前必须展示什么范围？用仅 B 上线和双站定制样本核非目标不变；未定前不得调整破坏性写、默认扩大目标或把几种动作合成一个 |

决策按 `编号、负责人、日期、选择、保留差异、受影响入口与存量、正反例` 回填在本链验收回报。未决链标阻塞；允许继续核实独立链。决定后按同一工程、实体、站点、语言、实例角色逐层对照：

1. **实体与投放**：读内容修订、分类、目标集合与代次；**实例**：查站点、角色、模板版本、路径、输入版本与过期标记。缺绑定、无实例、失效、读取失败分别断言。
2. **提交**：用冲突或中途失败证明应同事务的实体/投放、批次实例/路由/语言账本/待办分别全成或全败。单项、批量和撤回分别画清实际先后，不能照搬一种发布顺序。
3. **提交后**：分开检查任务、待激活或清理回执、实际站点空间的产物及 Host 访问结果。参照[本地发布核验](../internal/module/presentation/service/presentation_publication_check.go)比实例、语言、路径、哈希与激活指向；站点启用、投放、访问守卫另验。模拟部分激活失败、重放、旧回执晚到，确认不会误清新版本、误报全量完成或重复生效。

### B01–B05：回程与失败恢复的第一个对照组

- **已核，待复现**：[商品编辑](../internal/templates/admin/product/product_edit.html)顶部返回、底部取消仅传工程。分别从 `/admin/products` 和 `/admin/my/products` 带多条件、重复值和第二页进入，逐一核对详情、编辑、取消、保存、刷新及分配后“我的”范围。只传来源白名单；不接受任意回跳 URL，不向无权列表跳转。
- **已核，待复现**：[标签命中](../internal/templates/src/js/ui/product-tag-hits.ts)保留 `GET /api/product/tag/products` JSON、结构校验、中止旧请求和迟到保护。当前加载时隐藏结果且新状态无分页，失败只显错误。造超过一页的命中，第一页成功后让第二页失败，要求同标签保留第一页及有效分页，明确失败并按原 `id/projectId/page/size` 重试第二页；成功才更新行、总数和窗口。首载失败、空结果、切标签、切工程、卸载后晚到另验，不能把旧数据冒充新目标，不退回 HTML 接口。
- **参考，不是通过结论**：[订单](../internal/templates/admin/order/orders.html)用 `dateFrom` 避开来源 `from`；核实已完成分支是否带齐条件，不只测全部订单。[采购](../internal/module/purchase/dto/purchase_req.go)有 `listquery` 白名单和多值往返用例；复核“我的”来源、无读取权不输出返回、成功留页或刷新。分开检验行操作资格、额外读权与设置保存权，不能复制另一域的过滤键、来源或成功动作。

## 6. 通用场景矩阵与回归增量

每个子动作先跑有权成功主线，再选择会改变结果的交叉组合。所有真实入口都要落到场景；同一服务若调用来源、权限或成功导航不同，不可合并证据。

| 轴 | 必选对照 | 观测与必要新增回归 |
|---|---|---|
| 入口与回程 | 菜单、直达、我的、顶部和空态、行内和批量、详情与抽屉、顶底返回、取消和保存 | 比对目标 ID、当前站、实际请求与白名单回程；多值不折叠、未知键丢弃。改条件重置页码，删除末行核有效页，真空与加载失败分开 |
| 权限与资格 | 匿名、只读、仅有写动作、读写齐全、缺一项附加权、替代权限、打开后撤权、功能关闭、提交时状态已变 | 按实际守卫比较可见入口与直接请求；不同角色核读范围、状态/协议、拒绝原因及零副作用。登录、偏好等按其独立身份规则，不能统一套业务授权 |
| 范围与输入 | P/A、P/B、Q/C，单站与未选站、语言、个人/分配、有效与过期；漏字段、空、零、否、多值、重复/缺失/异域 ID | 表单、结构化请求及 DTO 按稳定 ID 对齐，比较目标与非目标前后值。工程 RLS 与站点筛选分证；若连接角色绕过 RLS，不得声称验证了数据库隔离 |
| 交互异常 | 首载与二次读取失败、确认取消、连点、错误类型或状态不符、延迟乱序、关抽屉再开、超时重试 | 断言请求次数、错误区、输入、焦点、旧结果归属和恢复后的实际页；未确认不写，失败不执行成功动作。超时不能直接视为未提交，先读结果再决定重试 |
| 一致性 | 非法前态、并发争用、整批一项失败、提交前故障、提交后外部失败、租约接管和重放 | 新连接核行数、版本、流水、任务次数与非目标不变。检查超时、取消、重试上限和耗尽后的对账入口；故障未真正触发不算通过 |

**优先新增的可执行回归**（以下是验收选题，不是已有测试名）：A01 浏览器双向切换、重复筛选与时间线返回，加分组查询对照；A02 双入口 B 站实际提交、回执原位替换、回程和独立读库；A03–A05 按 D1–D4 做站点/语言表驱动用例，另做预览文档标记、批次提交失败及提交后恢复；B01/B02 我的来源和同标签第二页失败重试；B03/B05 已完成/我的、失去列表读取权与设置写权分离。B04 以后每条实改链至少增加能在旧行为上失败的关键反例，按上表补正向、拒绝和恢复；已有断言足够则复用并给出覆盖关系，不重复造驱动。

## 7. 验证入口与隔离要求

以下是**供执行批次选择的现有命令**，不是本次运行记录。先看[测试夹具](../public/test/CLAUDE.md)和[脚本说明](../scripts/README.md)，确认目标测试确实命中。开发按链选 `-run`，完整修改后集中跑相关用例，模块收尾每个受影响的 feature 整包一次；并发路径补对应包 `-race`。不运行全仓测试、全仓构建或全门禁，不手动重启业务服务。

- PG 只用 `support.NewMigratedPGTestDB` 的隔离模板克隆；装配参照 `support.NewComponentTestConfig`，核实实际库名、角色、专用 Redis、临时 `GO_WP_ARTIFACT_ROOT` 和清理边界。不得读业务配置兜底、手建生产表、重放种子、访问业务库或覆盖真实产物。外部支付、SMTP、Webhook、域名、搜索、模型等限定本地替身，不发真实业务请求。
- 浏览器新增驱动只用 Go + chromedp，复用 `pkg/test/browser`。参考[隔离写测](../public/test/ui/admin_writes_test.go)的自建应用、真实请求计数和独立回读；其开发登录不能代替普通账号实登录与撤权。[共享交互巡检](../scripts/ui-gate.sh)面向运行中服务，不默认连接本机地址、不代替业务链。无隔离环境即阻塞。
- 以下环境变量须由验证人先指向已核实的隔离资源；`GOWP_AUDIT_CONFIG` 取绝对路径，未确认不要执行装配、契约生成或数据库脚本。`WP_AUDIT_NO_SEED=1` 防止装配补种子，不代替隔离。真实库、浏览器、专用缓存或样本不足时记录缺口。

**S00、权限及协议**，按影响选用。路由导出本身不证明业务通过。

```bash
go test -count=1 -v ./public/test/architecture -run '^Test(TemplateMigrationInventory|NoDanglingDocsPointers)$'
go test -count=1 -v ./public/test/viewtest/templates -run '^TestAdminAccessMatrix$'
GOWP_AUDIT_CONFIG="${GOWP_AUDIT_CONFIG:?需隔离配置绝对路径}" WP_AUDIT_NO_SEED=1 WP_DUMP_ROUTES=1 go test -count=1 -v ./internal/routers -run '^TestDumpRoutesForAudit$'
GOWP_REQUIRE_PG=1 go test -count=1 -v ./internal/routers -run '^TestAdminSessionRouteRevocation$'
go test -count=1 -v ./public/test/architecture -run '^Test(ControllerHandlersStayOrchestrationOnly|ControllerNoInterfaceURL|ControllerNoPaginationMath|ControllerPreservesBindingFailure|ServiceDBBoundaryGateNoBareHandleQuery|ServiceDBBoundaryGateNoCrossModuleModelServiceImport|ServiceWritePathsHaveTransactionBoundary)$'
go test -count=1 -v ./public/test/architecture/templates -run '^Test(AdminQueryURLs|AdminResolvedFactsAndSharedActions|AdminSharedShells|PublicationFormScope|PublishingReusesPanelsAndPreview)$'
go test -count=1 -v ./pkg/view -run '^Test(ActionProtocol|FailureTemplates|FailureTemplatesSeparateFieldsFromItems)$'
```

**首批现有参照**，只覆盖各自断言；回执链接、默认站等旧断言与已决业务冲突时随实现更新。

```bash
go test -count=1 -v ./internal/module/masterdata/inbound/http -run '^TestMasterDataChangesPaginationIsFactsDriven$'
GOWP_REQUIRE_PG=1 go test -count=1 -v ./public/test/masterdata/feature -run '^TestMasterDataChangePage(ByEntity|AfterUpdate)$'
go test -count=1 -v ./internal/module/page/service -run '^TestPageScopeNeverChangesWriteTarget$'
go test -count=1 -v ./public/test/viewtest/templates -run '^Test(PageNewDrawerFormReplacesWithReceipt|PageCreatedReceiptLinksEditAndProjectList|ProductTagHitsPaginationHasLocalControls)$'
go test -count=1 -v ./internal/module/content/inbound/http -run '^TestArticle(DetailReadsOnlySelectedSite|BulkPublishRequiresOneDefaultSite|SavePublishTargetsDistinguishesPresentVsOmitted|EditTargetsCannotClearOnIncompleteRead|PreviewFrameDocuments)$'
GOWP_REQUIRE_PG=1 go test -count=1 -v ./public/test/contenttemplate/feature -run '^TestArticleTemplatePreviewScope$'
GOWP_REQUIRE_PG=1 go test -count=1 -v ./public/test/presentation/feature -run '^TestArticleDetailBatch(ForeignTarget|CommitFailure|PartialActivation|AccessReplay)$'
GOWP_REQUIRE_PG=1 go test -count=1 -v ./public/test/product/feature -run '^Test(TagProductsPagesWithinProjectScope|TagPageHitsUsesJSONFacts|ProductCatalogWaitsForActivation)$'
go test -count=1 -v ./internal/module/order/inbound/http -run '^TestOrderListDetailQueryPreservesFilters$'
GOWP_REQUIRE_PG=1 go test -count=1 -v ./public/test/purchase/feature -run '^TestPurchaseMultiFilterRoundTrip$'
TEST_REDIS_ADDR="${TEST_REDIS_ADDR:?需专用测试 Redis}" go test -tags uitest -count=1 -v -timeout 15m ./public/test/ui -run '^TestAdminWrites$'
```

**按改动加门禁**：新链先用 `rg -n '^func Test'` 在目标包确认真实名称、构建标签和跳过条件，再按上例替换，不把示例正则当新增测试。模板可先 `go run ./cmd/jetcheck -file internal/templates/admin/page/pages.html`，按影响选 `bash scripts/check-jetcheck.sh`、`bash scripts/check-template-presentation.sh` 或 `bash scripts/check-workbench.sh`。写字段用 `bash scripts/check-write-fields.sh internal/templates/admin/page/`，换为实际模板路径并确认扫描数量非零。路由或权限变化在已核实并导出 `GOWP_AUDIT_CONFIG` 后选 `bash scripts/check-write-endpoints.sh`、`bash scripts/check-permission-gaps.sh`。结构化契约变化在同一隔离条件下 `go run ./cmd/write-contracts`；前端改 TS 源，不手改生成 JS，运行 `go run ./cmd/assetbuild`、`bash scripts/check-ts-typecheck.sh` 和 `bash scripts/check-assets-fresh.sh`。静态检查不替代真实输出及交互回读。

## 8. 交回格式与关闭条件

在本批交接或原有验收记录中逐子动作使用下列格式。证据只留可重放的脱敏标识、命令和定位，不保存凭证、完整会话或客户原文。

```text
编号/子动作及结论：待查 / 待决 / 阻塞 / 实测失败 / 实测通过（保留或已修） / 不适用并附理由
基线与负责人：提交、差异、执行人、独立验证人、时间、隔离环境；引用原清单路径/方法+模式+授权分支
场景：角色与有效权限、工程/站/语言、样本及前态、入口/来源、可复现步骤、预期与决策号
六维：事实来源和等式；范围；请求绑定和守卫；模板与层归属；行为；事务/任务/回读点
观测：真实请求字段与次数、HTTP/协议/业务码、可见结果、确认/关闭/返回、失败后重试
回读：目标前后值、非目标、关联表或任务/回执/激活内容、独立读取方式及证据定位
处置：保留/退役、变更文件与上下游、回归包和用例、实际命令、命中/通过/失败/跳过/未运行
剩余：未决或受阻原因、影响、所需条件、接手人、下一步及复跑入口
```

- **单链关闭**：六维都有证据或明确不适用依据；所有有效入口和差异分支有结果，正向、拒绝、恢复、回程和独立回读成立。反例能识别原偏差，相关门禁与实测真执行；未改链也须有实测依据。只通过渲染、只验撤权、只见提示、只见入队、未命中或跳过均不能关闭。
- **批次关闭**：验证人从初态重走关键操作和反例，对照真实变化与清理结果。检查默认分支、循环终止、并发与锁、事务和任务中断、超时与重试、过期断言和旧引用。新增与退役双向对账，未决和失败保留原编号、负责人及复验条件，不用后续任务掩盖本批缺口。
- **阶段关闭**：重跑 S00，按最新基线说明与 46 个模块、490 份模板及 530 个历史场景的差异。共享宿主、个人与系统、清单外协议、无页面任务和跨域消费均能归责追证，无未解释差集、未决业务范围或必验阻塞。分别报告保留、修复、失败、未验及有据不适用，不以“全绿”代替覆盖说明。
