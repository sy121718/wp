# go_wp 二次开发就绪审阅与整合方案

## 结论与审阅口径

**建议先交付一个可安装、可新增业务模块、可带数据升级和恢复的单实例框架。** 保留现有的显式组合根、数据库授权真源、Jet 后台和静态访客路径；不以新增插件系统、反射装配、迁移框架或多实例作为首发前提。当前不是缺内核，而是缺从骨架到生产的可重复交付，以及少数已有业务链之间的失败处理与一致性。

- 基线：第一、二轮参考提交 `03073716d`；第三、四轮参考提交 `e42cc398a`。第四轮从本地 `main` 快进合并后的工作树审阅，两次提交之间的变更未触及所列问题的证据文件。既有未提交改动未被本轮改写；未推送或删除分支。
- 范围：逐个核对 `internal/module` 的实际目录、模块注册与代表性生产链路；横向复核配置、CLI、权限和词条、数据库、队列、CI、部署及恢复。源码锚点和模块清单以同版本的 [JSON 台账](framework-readiness-issues.json) 为准。
- 深度：逐模块关键链路，不是逐行全仓审计。静态确认的是源码分支或缺失接线，不表示环境复现完成；未运行生产应用、浏览器、真实数据库或第三方服务，也未实施修复。FW-018 已做临时归档实测；第四轮的三个配置问题、作业／事件生成、交互脚本和静态文件源问题均在本地隔离复现。组件级验证不等于生产验收。无专属问题的模块仍有验收场景，但不标为通过。
- 证据：`source_confirmed` 是在当前源码找到问题或有意的能力边界；`verification_required` 是已找到相关路径但结果依赖运行角色、组合方式、数据、调用方或外部状态。后者应先在隔离环境验证，再决定是否改实现。
- 排序：P0 是直接的交付、隔离、数据正确性或恢复闸门；P1 是常见二开或平台稳定性问题；P2 是后续增强或较低频边界。P0 待验证项先安排验证，不按已确认故障下修复结论。

## 实施次序和职责边界

| 批次 | 交付结果 | 实施边界 | 退出标准 |
| --- | --- | --- | --- |
| B1 新模块闭环 | 新开发者在隔离工作区生成一个最小业务模块并接通后台 | CLI 负责生成与检查；组合根负责显式构造；权限码与实际策略仍在数据库，不在路由重复声明 | 生成包真实编译；列表、写操作、错误翻译通过；权限、菜单、路由、词条漏一项可定位；非超用户工程隔离通过 |
| B2 数据与业务一致性 | 可在已有数据上安全升级，并修通关键交易和发布边界 | schema 为终态结构真源；升级交付表示本次差量，不能靠重放全量快照；Service 管事务，模块通过契约协作 | 升级计划可审查；旧库升级与空库新建结果对账；确认的采购、库存、模板删除问题有回归；访客和产物的 P0 待验证项结论明确 |
| B3 单实例发行和灾备 | 干净环境可安装、初始化、更新及恢复 | 构建负责冻结产物和版本清单；配置与持久目录归环境；恢复不依赖原服务器的私有路径 | 正式模式可创建首管理员、建站、发布；探针与真实 URL 均通过；备份到新路径后恢复和回滚可工作 |
| B4 任务与集成 | 外部 API、队列、重试、运营扩展有一个经过实际使用的范例 | 复用队列与发布回执；按需用持久任务和对账，不为生成器凭空推广总线；对外文档以真实 DTO、路由、身份规则对账 | 模拟外部故障能够定位并收敛；业务写不重复；至少一个集成场景经真实装配并可追踪 |
| B5 有明确需求才扩拓扑 | 多实例是独立里程碑，不占首发依赖 | 先明确共享产物、激活状态、并发锁和故障接管 | 若立项，双实例故障转移与一致性通过；未立项就维持单实例承诺 |

B1、B2 的台账可并行分派，B3 可先建设干净包验证与灾备夹具，不必等 B4。涉及已有数据的发布依赖 B2；B4 中直接依赖首发安全和对账的场景不能用“后续做”替代验收。编号是稳定问题 ID，不是执行序号；具体硬依赖见 JSON。

## 用四条验收链定义“框架能用”

| 验收 | 输入与流程 | 必须可见的结果 |
| --- | --- | --- |
| A 新模块 | 空工程新增一个带列表、写表单、双语和后台入口的实体模块；用两个工程和两种权限角色测试 | 实际编译、路由、模板、权限、菜单与词条一致；未授权无写入；项目隔离由真实应用角色验证 |
| B 静态发布 | 新建两个站点，编辑页面和可复用模板；发布一篇两语言内容；更新、撤回再回滚 | 访客普通页面保持静态；并发改址或本地化发布中断后，URL、账本和发布回执一致，活跃和可回滚资源不被清理 |
| C 交易对账 | 外币采购、部分收货、商品入库、购物车下单、预占、分包发货、退款与退货 | 取消与发包竞争不污染库存和订单；数量、预占、采购原币与库存主币可对账；分次退款累计不丢分币 |
| D 发行演练 | 从干净检出构建发行包，在仓库外装新库；用正式角色初始化、升级旧库副本、备份并恢复到新路径 | 能登录、建站、读取页面、做受控后台写；升级后实际授权可用；恢复后激活链接正确且可以再次发布和回滚 |

每条验收记录应带版本、环境、角色、真实输出、失败分支和跳过原因；不要用“包测试退出为 0”代替业务断言，也不要在生产库演练。涉及删除、历史财务快照或 schema 改动时，先备份并在副本确认不变量，不自动回改历史数据。

## 修正对上一轮结论的两点理解

- **生产后台模板及静态资源并不是一概从磁盘读取。** 当前代码显式区分开发磁盘与非开发嵌入 loader；常见静态资产也已经嵌入。应按真实发行运行时依赖验包，而不是照旧文档把所有源码复制到生产环境（FW-013）。
- **不把新迁移框架、权限 Go Manifest 或自动发现定成先决条件。** 数据库缺的是旧库受控升级和版本验证；权限缺的是一次能查清漏登记的对账。保留现行源和显式装配，先跑通一个真实模块再决定额外抽象。

## 第二轮补查：失败、取消与恢复

第二轮新增 11 项，在对应批次中逐项落账；原有 [FW-018](#fw-018) 保留编号，更新为已确认缺陷。优先把分包订单取消 [BUS-005](#bus-005)、改址冲突 [PUB-004](#pub-004)、本地化回执 [PUB-005](#pub-005) 和灾备归档作为独立上线闸门。其他新增项按各自所属批次验收，包括运行中取消、媒体切换、定时邮件竞争、统计刷盘、CLI 参数和后台任务收尾。

## 第三轮补查：权限生效、已有库预检与批量写入

- **授权结果不能只看写接口返回值。** 数据规则分配应与规则存在性、删除共用事务边界；角色启停及权限目录修改应能在提交后的刷新失败中恢复（[ADM-001](#adm-001)、[ADM-002](#adm-002)）。
- **接管成功不能只看结构相同或权限对象已声明。** 参考库和目标库应使用同一解析规则；新增水位前要核对最低可用的授权与菜单数据；显式鉴权对象仍需实际策略（[FW-022](#fw-022)、[FW-023](#fw-023)、[FW-024](#fw-024)）。该阶段只运行了使用替身命令的两条既有接管回归，两条均通过；没有连接真实数据库，也没有验证新发现的生产触发条件。
- **批量写先校验整批的类型和金额。** 文章批删应拒绝非文章对象，变体批量设价应区分未填写、无效金额和明确输入零价（[CMS-007](#cms-007)、[BUS-007](#bus-007)）。回归测试同时确认拒绝后业务数据和审计台账均不变。

## 第四轮补查：配置与扩展边界

- **配置写入不等于已按预期生效。** 发布预检应复用正式启动的解析结果，多文档不能静默忽略，队列配置应区分未设置和库号 0（[FW-025](#fw-025)、[FW-026](#fw-026)、[FW-027](#fw-027)）。三项均通过隔离探针复现；未连接真实 PostgreSQL、Redis 或启动站点。
- **扩展命令成功不等于接入成功。** 作业和事件脚手架应遵守实际服务包名，并用已有模块作编译验收（[FW-029](#fw-029)）。新交互组件也要走一次正式资产构建：实际转译输出含模块导出，放进访客页面使用的函数包装后无法通过经典脚本解析（[FW-030](#fw-030)）。
- **生产资产清单要覆盖每一层。** 应用层排除了测试文件，公共 UI 和编辑器层却仍将其提供给生产静态文件源。已直接打开两层各一个测试文件；未启动 HTTP 服务（[FW-031](#fw-031)）。
- **预留配置不等于已支持拓扑。** 数据库解析器已有开关及配置结构，但没有运行接线（[FW-028](#fw-028)）；首发仍以单实例、单主库为可验证边界。
- **站点语言和字典要有明确生效边界。** 语言清单验证失败不能先改 URL 方案；已有路径的语言下线应有明确确认；更新共享字典后新编译不能永久读旧快照（[CMS-008](#cms-008)、[CMS-009](#cms-009)）。

## 如何使用 JSON 台账

- `modules` 是覆盖矩阵：每个模块有路由入口、代表性实现、二开验收和关联 ID。`key_path_reviewed` 仅代表这两处与关联链路核过。
- `issues` 是实施数据：`area` 是整体区域，`scope` 区分平台基础 / 跨模块 / 模块内部，`type` 区分缺陷、整合缺口、验证缺口、文档漂移及明确能力边界。`evidence` 使用仓库相对路径与一基闭区间行号。
- `fix` 和 `acceptance` 分别是改动建议与验收，不是已执行结果；`depends_on` 是硬依赖，`batch` 是交付归属，`status` 初始为 `open`。
- 静态核验、动态验证、修复和验收不能混成一个状态；后续实施可更新状态并附测试记录，不改问题 ID。统计和问题索引均来自同一份数据。

## 覆盖矩阵：39 个模块

台账共 60 项：源码确认 50 项，待运行验证 10 项。优先级 P0 / P1 / P2 为 18 / 37 / 5。源码确认项含能力边界与文档漂移，不能全部视作已复现缺陷。

### 后台治理与工程

| 模块 | 源码入口与已核对链路 | 二开验收 | 关联项 |
| --- | --- | --- | --- |
| `admin` | [注册](../internal/module/admin/inbound/http/admin_router.go#L330) / [账号、角色、权限目录与后台路由](../internal/module/admin/inbound/http/admin_router.go#L60) | 新管理操作经后台真实登录：授权可用，未授权拒绝，菜单与按钮同事实；首次初始化与恢复有独立验收。 | [FW-003](#fw-003)、[FW-010](#fw-010)、[FW-013](#fw-013)、[FW-016](#fw-016)、[OPS-004](#ops-004)、[FW-023](#fw-023)、[FW-024](#fw-024)、[ADM-001](#adm-001)、[ADM-002](#adm-002)、[FW-025](#fw-025) |
| `masterdata` | [注册](../internal/module/masterdata/inbound/http/masterdata_router.go#L38) / [主数据字段级变化与历史查询](../internal/module/masterdata/service/masterdata_query.go#L38) | 一次修改只产生预期审计记录；回滚无记录；搜索、分页和工程范围与实际写入一致。 | [CMS-004](#cms-004) |
| `overview` | [注册](../internal/module/overview/inbound/http/overview_router.go#L50) / [通过业务读口组装经营总览](../internal/module/overview/inbound/http/overview_router.go#L50) | 同时间、工程和币种范围将总览对账到各业务页，不能复制造成两个统计真源。 | [CMS-003](#cms-003) |
| `project` | [注册](../internal/module/project/inbound/http/project_router.go#L126) / [工程、站点激活、域名与外观配置](../internal/module/project/service/site_service.go#L413) | 新工程双站点分别建站、设置默认、切主题；请求按域名绑定，不出现跨工程影响。 | [FW-008](#fw-008)、[FW-010](#fw-010)、[PUB-001](#pub-001)、[PUB-003](#pub-003)、[CMS-001](#cms-001)、[CMS-004](#cms-004)、[CMS-008](#cms-008)、[CMS-009](#cms-009) |
| `sysconfig` | [注册](../internal/module/sysconfig/inbound/http/sysconfig_router.go#L49) / [系统配置、字典和动态读取](../internal/module/sysconfig/service/sysconfig.go#L69) | 配置修改后的生效范围一致，错误输入不污染运行快照；启动配置与运营配置区别明确。 | [CMS-009](#cms-009) |

### 内容、本地化与媒体

| 模块 | 源码入口与已核对链路 | 二开验收 | 关联项 |
| --- | --- | --- | --- |
| `comment` | [注册](../internal/module/comment/inbound/http/comment_router.go#L82) / [评论审核与访客已通过内容](../internal/module/comment/service/comment.go#L22) | 提交、审核、隐藏、回复与工程边界同时验证。未审核内容不进入访客列表。 | [CMS-001](#cms-001) |
| `content` | [注册](../internal/module/content/inbound/http/content_router.go#L151) / [文章、选项投影及公开搜索来源](../internal/module/content/service/content_article_option.go#L28) | 发布/撤回同步到公开搜索和文章选择；草稿不进入访客结果；公开数据按站点生效。 | [CMS-001](#cms-001)、[CMS-002](#cms-002)、[CMS-007](#cms-007) |
| `i18n` | [注册](../internal/module/i18n/inbound/http/i18n_router.go#L24) / [词条维护、种子同步与恢复默认](../internal/module/i18n/inbound/http/i18n_router.go#L31) | 两语言默认种子、运营覆盖、停用与恢复默认逐一验证，重复装载不污染已有翻译。 | [FW-001](#fw-001) |
| `l10n` | [注册](../internal/module/l10n/inbound/http/l10n_router.go#L49) / [实体翻译槽、语言路径、AI 草稿及发布映射](../internal/module/l10n/service/slug.go#L68) | 主语言改动后草稿、已审译文及旧 URL 各按约定处理，重复任务不覆盖手工译文。 | [CMS-002](#cms-002)、[PUB-005](#pub-005)、[CMS-005](#cms-005)、[CMS-008](#cms-008) |
| `media` | [注册](../internal/module/media/inbound/http/media_router.go#L49) / [上传、引用、变体及定时清理](../internal/module/media/inbound/http/media_router.go#L74) | 图片上传和变体可读；异步失败可恢复；仍被页面引用的文件不被清理。 | [FW-011](#fw-011)、[FW-014](#fw-014)、[CMS-006](#cms-006)、[FW-027](#fw-027)、[FW-029](#fw-029) |
| `navigation` | [注册](../internal/module/navigation/inbound/http/navigation_router.go#L89) / [菜单结构、内容来源、工作台及发布失效](../internal/module/navigation/service/navigation.go#L105) | 改导航后正确失效；多语言站点菜单各自可读；无效引用不留死链。 | 通用闸门 |

### 编辑器与发布引擎

| 模块 | 源码入口与已核对链路 | 二开验收 | 关联项 |
| --- | --- | --- | --- |
| `artifact` | [注册](../internal/module/artifact/inbound/http/artifact_router.go#L27) / [内容产物记录、详情、外部引用与回收](../internal/module/artifact/service/artifact_record.go#L136) | 同一编译稳定复用；历史和活跃引用保留，无引用先预演再回收。 | [FW-011](#fw-011)、[FW-012](#fw-012)、[FW-017](#fw-017)、[FW-018](#fw-018)、[PUB-002](#pub-002) |
| `block` | [注册](../internal/module/block/inbound/http/block_router.go#L113) / [复用块的修订、引用保护与依赖失效](../internal/module/block/service/block.go#L130) | 修改全局块后依赖标旧；仍有引用的块拒删；页面不意外改写其他工程。 | 通用闸门 |
| `blueprint` | [注册](../internal/module/blueprint/inbound/http/blueprint_router.go#L26) / [初始文档克隆与蓝图可见性](../internal/module/blueprint/service/blueprint_service.go#L249) | 公开、私有和跨工程分别验证；新页节点独立，蓝图更新不传播到已初始化的页面。 | [PUB-003](#pub-003) |
| `build` | [注册](../internal/module/build/inbound/http/build_router.go#L82) / [任务领取、执行器分流、重试与租约](../internal/module/build/service/build_worker.go#L17) | 在 worker 中断、超时和重启后租约正常回收；发布任务不重复激活。 | [FW-014](#fw-014)、[FW-017](#fw-017)、[OPS-002](#ops-002) |
| `contenttemplate` | [注册](../internal/module/contenttemplate/inbound/http/contenttemplate_router.go#L155) / [模板、站点绑定、影响面和安全删除](../internal/module/contenttemplate/service/contenttemplate_delete.go#L107) | 绑定模板可预览发布；无引用可删，有引用拒绝；结构变更只使关联产物过期。 | [PUB-001](#pub-001)、[FW-029](#fw-029) |
| `correction` | [注册](../internal/module/correction/inbound/http/correction_router.go#L36) / [冻结单据可更正字段和留痕](../internal/module/correction/service/correction_service.go#L34) | 仅允许声明过的字段；原值、修改原因及派生重算处于同一个事务；不影响其他工程。 | 通用闸门 |
| `page` | [注册](../internal/module/page/inbound/http/page_router.go#L244) / [页面草稿、编译、激活、历史和回滚](../internal/module/page/service/page_publish.go#L109) | 预览不改变访客页；发布后字节与预期产物一致；回滚恢复原 URL 和产物。 | [PUB-001](#pub-001)、[PUB-002](#pub-002)、[PUB-003](#pub-003)、[PUB-004](#pub-004)、[CMS-008](#cms-008)、[CMS-009](#cms-009)、[FW-030](#fw-030) |
| `presentation` | [注册](../internal/module/presentation/inbound/http/presentation_router.go#L119) / [内容实例目标与批量构建、回执及恢复](../internal/module/presentation/service/detail_batch.go#L38) | 同实体两个站点、两语言发布互不覆盖；部分失败可恢复，未切换前旧产物仍可读。 | [PUB-001](#pub-001)、[PUB-002](#pub-002)、[CMS-002](#cms-002)、[PUB-005](#pub-005)、[CMS-009](#cms-009)、[FW-030](#fw-030) |
| `publication` | [注册](../internal/module/publication/inbound/http/publication_router.go#L27) / [发布回执、URL 激活、站点文件与回执清理](../internal/module/publication/service/publication_receipt.go#L157) | 在事务提交和激活之间注入故障，重启后可收敛；sitemap、访客 URL 与实际状态一致。 | [FW-011](#fw-011)、[FW-012](#fw-012)、[FW-017](#fw-017)、[FW-018](#fw-018)、[PUB-002](#pub-002)、[CMS-002](#cms-002)、[PUB-004](#pub-004)、[PUB-005](#pub-005)、[CMS-006](#cms-006)、[CMS-008](#cms-008) |
| `workbench` | [注册](../internal/module/workbench/inbound/http/workbench_router.go#L164) / [工作台画布预览、版本约束与检查器](../internal/module/workbench/inbound/http/canvas_bridge_handle.go#L77) | 草稿预览不落库；过期修订 409；实际浏览器能编辑保存并重新打开，同模板和实例入口权限正确。 | [FW-013](#fw-013)、[FW-030](#fw-030) |

### 商城、交易与供应链

| 模块 | 源码入口与已核对链路 | 二开验收 | 关联项 |
| --- | --- | --- | --- |
| `cart` | [注册](../internal/module/cart/inbound/http/cart_router.go#L79) / [加购校验、冻结结算快照、建单与支付动作](../internal/module/cart/service/cart_checkout.go#L17) | 覆盖目录模式、下架、缺货、建单成功后支付失败与零元单；以合约决定是否清空购物车。 | [FW-016](#fw-016)、[BUS-003](#bus-003) |
| `fx` | [注册](../internal/module/fx/inbound/http/fx_router.go#L45) / [按日期取汇率、冻结引用、同步和审核](../internal/module/fx/service/fx_service.go#L95) | 缺汇率、过期、异常偏离、重试和人工覆盖各有确定语义，采购保有实际采用的历史值。 | [BUS-002](#bus-002) |
| `inventory` | [注册](../internal/module/inventory/inbound/http/inventory_router.go#L108) / [统一库存事实、流水、预占与出入库](../internal/module/inventory/service/inventory_change.go#L101) | 完成预占、分包发货、取消和退货；库存、预占、可售和冻结成本能够对账。 | [BUS-001](#bus-001)、[BUS-002](#bus-002)、[BUS-003](#bus-003)、[BUS-005](#bus-005) |
| `membership` | [注册](../internal/module/membership/inbound/http/membership_router.go#L112) / [等级规则、手动锁定与消费重算](../internal/module/membership/service/membership.go#L181) | 日结不会覆盖手工锁定；解锁后重算；退款后的有效消费口径与订单一致。 | [BUS-003](#bus-003) |
| `order` | [注册](../internal/module/order/inbound/http/order_router.go#L190) / [锁定快照建单、状态机、优惠、履约及账务](../internal/module/order/service/order.go#L47) | 幂等请求、事务回滚、优惠占用、部分发货与退款逐一对账，不直接写其他模块表。 | [BUS-001](#bus-001)、[BUS-002](#bus-002)、[BUS-003](#bus-003)、[BUS-004](#bus-004)、[BUS-005](#bus-005)、[BUS-006](#bus-006) |
| `payment` | [注册](../internal/module/payment/inbound/http/payment_router.go#L39) / [通道适配、支付发起、回执归并与订单账务](../internal/module/payment/service/transaction.go#L26) | 重复回执只落账一次；金额、币种和订单核对；未知结果有可验的后续状态路径。 | [FW-016](#fw-016)、[BUS-003](#bus-003)、[BUS-004](#bus-004)、[BUS-006](#bus-006) |
| `product` | [注册](../internal/module/product/inbound/http/product_router.go#L446) / [商品、变体、结算快照与发布源](../internal/module/product/service/product.go#L31) | 从商品字段变更到访客目录、结算快照及失效重建；未发布变体不能进入成交。 | [BUS-007](#bus-007) |
| `purchase` | [注册](../internal/module/purchase/inbound/http/purchase_router.go#L408) / [采购单、分次收货、账单及原币核销](../internal/module/purchase/service/purchase_receipt.go#L25) | 外币收货、加权成本、到账及退货可对账；重放同收货请求无额外流水。 | [BUS-002](#bus-002)、[CMS-003](#cms-003) |
| `user` | [注册](../internal/module/user/inbound/http/user_router.go#L260) / [访客账号、会话设备及客户投影](../internal/module/user/service/user_session.go#L81) | 注册、登录、设备撤销与过期可验；客户页及订单只读取正确工程投影。 | 通用闸门 |

### AI、运营与外部集成

| 模块 | 源码入口与已核对链路 | 二开验收 | 关联项 |
| --- | --- | --- | --- |
| `ai` | [注册](../internal/module/ai/inbound/http/ai_router.go#L74) / [会话调用和工具审计](../internal/module/ai/service/ai_toolcall_audit.go#L39) | 模拟提供方超时及工具调用失败；返回协议正常结束，审计能关联执行主体且无敏感内容。 | [OPS-001](#ops-001)、[OPS-002](#ops-002)、[OPS-004](#ops-004) |
| `analytics` | [注册](../internal/module/analytics/inbound/http/analytics_router.go#L53) / [访客采集、站点与路径指标](../internal/module/analytics/service/analytics_collect.go#L23) | 用两个站点与同一时间窗核对采集、聚合和查询；不串站，缺数据与零值区分。 | [OPS-005](#ops-005) |
| `imbot` | [注册](../internal/module/imbot/inbound/http/imbot_router.go#L73) / [IM 机器人事件、控制命令与绑定](../internal/module/imbot/service/inbound_dispatcher.go#L33) | 用模拟适配器检查绑定、停用、重复事件和无授权命令；只在合法绑定的工程执行。 | [FW-003](#fw-003)、[OPS-004](#ops-004) |
| `knowledge` | [注册](../internal/module/knowledge/inbound/http/knowledge_router.go#L39) / [工程内文档版本、切片和检索](../internal/module/knowledge/service/knowledge_service.go#L250) | 版本切换后只读当前切片；两个工程隔离；向量依赖不可用时降级按明确契约表现。 | [OPS-001](#ops-001)、[OPS-002](#ops-002) |
| `livechat` | [注册](../internal/module/livechat/inbound/http/livechat_router.go#L73) / [访客会话归属、消息和人工接管](../internal/module/livechat/service/visitor_service.go#L63) | 两站会话隔离；游客开聊、恢复、转人工与断线重连不串线或重复消息。 | 通用闸门 |
| `mail` | [注册](../internal/module/mail/inbound/http/mail_router.go#L110) / [活动展开发送、任务进度与发送记录](../internal/module/mail/service/mail_campaign.go#L329) | 模拟服务抖动、续跑和退订；记录、发送次数和报告可核对，不依赖真实外网。 | [FW-014](#fw-014)、[OPS-003](#ops-003)、[OPS-006](#ops-006)、[FW-027](#fw-027)、[FW-029](#fw-029) |
| `seo` | [注册](../internal/module/seo/inbound/http/seo_router.go#L40) / [站点索引快照、审计和运营报告](../internal/module/seo/service/seo_index.go#L61) | 两站诊断及导入结果不互串；外部数据缺失不伪造为零，历史报告可追踪。 | 通用闸门 |
| `skill` | [注册](../internal/module/skill/inbound/http/skill_router.go#L36) / [内建技能、工程启停及知识依赖](../internal/module/skill/service/skill_service.go#L101) | 技能停用后不可参与新执行；搜索依赖不可用有清晰结果，工程设置隔离。 | 通用闸门 |
| `webhook` | [注册](../internal/module/webhook/inbound/http/webhook_router.go#L37) / [端点订阅、持久投递、入队及重放](../internal/module/webhook/service/webhook_delivery.go#L109) | 使用本地模拟端点验证队列不可用、重启、重复以及有限重试行为。 | [FW-014](#fw-014)、[FW-015](#fw-015)、[FW-027](#fw-027) |

## 问题索引与实施判据

每条在 JSON 中另有完整影响、全部源码依据、硬依赖及机器可读筛选字段。

### B1 生成、接线与开发验收

#### FW-001

**P0 · 源码已核 · 模块生成器与资产清单仍指向退役的词条 SQL**。 生成器输出 sys_i18n 的 SQL 分片，module-info 仍报告该路径；实际内嵌种子消费前后两种语言目录中的 JSON。 [源码依据](../cmd/make-module/main.go#L121)。

**处理**：同时切换生成器和 module-info 到两份当前格式的 JSON；去除旧 SQL 输出与旧断言，不做双写。 **验收**：用合法名称生成临时模块；中英文键一致且可被现行 seed 加载；没有旧路径；module-info 返回两个真实文件。

#### FW-002

**P0 · 源码已核 · 生成代码引用未声明的错误常量且测试未编译它**。 生成的 DTO 和 Service 引用 ErrProjectRequired，但生成的 enums 声明 ErrProjRequired；现有生成器测试只解析 Go 文件。 [源码依据](../cmd/make-module/main.go#L200)。

**处理**：统一标识；对生成物做真实包编译，继续用一个可清理的隔离夹具承接模板、schema 和 seed 静态检查。 **验收**：生成后的 Go 包真实通过编译；人为制造不存在的标识时生成器黄金测试必须失败。

#### FW-003

**P1 · 源码已核 · 新增模块缺一条能定位漏接线的二开检查**。 显式装配、Manifest、权限目录、Casbin、菜单和词条由不同入口维护，生成器打印人工提示，现有对账分散。 [源码依据](../cmd/make-module/main.go#L61)。

**处理**：复用现有判据提供模块范围的统一校验与手工接线定位；可以生成 SQL 草稿供审查，但保留数据库授权为真源，保持显式组合根，不把权限复制进 Go 路由。 **验收**：逐一缺失装配、权限策略、菜单授权关系和一种语言时，校验定位相应文件；同一测试验证授权角色可写而未授权角色被拒。

#### FW-004

**P1 · 源码已核 · 套件是裁剪计划，不是运行时开关**。 ModulePlan 可输出选择结果；应用组合根仍逐一执行 Setup，没有消费该计划。 [源码依据](../internal/routers/module_suites.go#L94)。

**处理**：首发把命令输出标为计划，不承诺运行时插件。只有出现真实发行需求才做一个受测的显式精简组合根，并一并处理任务、表、种子和默认数据依赖。 **验收**：首发帮助与 README 区分计划和运行状态；若提供精简发行，禁用模块的路由、任务和种子均通过真实启动验收。

#### FW-008

**P1 · 源码已核 · 新增工程级实体的行为测试未随骨架交付**。 模板已生成 RLS 策略与作用域读写，但生成文件列表没有真实数据库测试。数据库门禁不能代替新实体的授权、归属和业务断言。 [源码依据](../cmd/make-module/main.go#L121)。

**处理**：生成最小真实库用例，用现有非超用户夹具；工程引用采用项目归属约束，是否用外键按实体删除策略确定。 **验收**：A 正常读写；B 不可跨读跨写；无 scope 不返回其他工程；未知工程按契约拒绝；关键用例跳过即失败。

#### FW-019

**P1 · 源码已核 · 统一 CLI 的显示名参数顺序与生成器解析不一致**。 帮助示例把模块名放在 -display 前，委托层按原序传递，生成器要求解析后只有一个位置参数；现有测试使用假执行器。 [源码依据](../cmd/wp/main.go#L51)。

**处理**：统一帮助和解析，以同一公开参数约定为准。 **验收**：在隔离目录按帮助实际执行带显示名的模块命令，生成正确产物；非法参数明确失败。

#### FW-024

**P1 · 源码已核 · 权限对账把显式引用的鉴权对象误当成已存在的策略**。 正向对账把数据库策略集与声明对象集直接取并集；声明对象本身是否存在数据库策略没有独立检查。 [源码依据](../scripts/check-permission-gaps.sh#L95)。

**处理**：将端点映射和实际策略两个集合分开；针对有效路由的真实鉴权目标校验对应方法存在可用策略，并区分公开与自助入口。 **验收**：隔离测试覆盖普通路由、显式对象、对象换路径和方法差异；无对应策略不能因已声明对象而放行门禁。

#### FW-029

**P1 · 源码已核 · 作业和事件脚手架不能可靠追加到现有模块包**。 两个生成器固定写 package service 到模块的同一 service 目录，不采用实际包名；同时用新模块的长度约束拒绝名称更长的现有模块。 [源码依据](../cmd/wp/generate.go#L17)。

**处理**：以已存在的合法目标模块和包声明为准；对没有 service 的模块明确目标归属或拒绝。生成后验证包内一致性，继续保留显式运行接线。 **验收**：作业和事件在真实形状模块中生成后可编译；覆盖长度超过 8 的现有模块、无 service 模块和重复生成。

#### FW-030

**P1 · 源码已核 · 新交互组件首次构建后产出不兼容访客页面的增强脚本**。 交互脚手架的初始 JS 是普通函数，TS 源却导出初始化函数。资产构建保留模块导出并覆盖初始 JS，发布编译器将组件脚本原样拼进普通内联脚本的函数体。速查文档还把 -interactive 放在位置参数之后，与生成器参数约定不符。 [源码依据](../cmd/make-component/main.go#L35)。

**处理**：让生成器、转译目标和访客内联消费遵循同一种增强脚本契约；同步速查命令，构建时校验实际生成的增强单元，不要求二开者手改 JS 产物。 **验收**：在隔离工作区按速查命令生成交互组件并运行资产构建；发布包含该组件和已有交互组件的页面，断言生成产物可解析且两个初始化均执行。

### B2 数据升级和关键业务一致性

#### ADM-002

**P0 · 源码已核 · 角色启停及权限点更新未复用可重放的策略刷新机制**。 创建角色、更新角色状态、修改权限点提交后直接重载；重载失败返回错误，无关联待办。其他授权写入已采用事务内登记、提交后尝试及 worker 重放。 [源码依据](../internal/module/admin/service/role.go#L96)。

**处理**：让这些路径在原业务事务内登记策略刷新，提交后复用现有重放；区别已保存、已生效与待刷新；对撤权明确可接受的延迟及故障时的保护策略。 **验收**：在隔离角色夹具内让提交后的第一次刷新失败，变更与待办均可追踪；重放后数据库、菜单与授权结果一致，重复执行无额外副作用。

#### BUS-001

**P0 · 源码已核 · 仓库发包与订单直发对预占消费的分类不一致**。 仓库出库把扣减来源标为 outbound_order；扣预占分支只认订单发货来源。普通扣减与订单发货扣减不等价，后续履约同步没有在该调用内替代库存扣预占。 [源码依据](../internal/module/inventory/service/inventory_outbound.go#L211)。

**处理**：由已有仓配和订单端口显式传达本次消费哪笔预占及消费量，而非把所有出库无差别当成订单发货；同事务更新库存、预占与流水。 **验收**：正常预占后的分包发货消费正确预占并保持库存不变量；无预占补发不动其他订单的预占；取消、退货与重复发包不重复扣减。

#### BUS-002

**P0 · 源码已核 · 采购收货的库存成本与收货行冻结成本采用不同金额口径**。 仓库入库行从采购单价加到岸费用获得成本；同一函数仅在收货行计算 BaseUnitCost 时使用冻结汇率。汇率非 1 时两条事实不同。 [源码依据](../internal/module/purchase/service/purchase_receipt.go#L151)。

**处理**：确认到岸费用币种和舍入责任；在采购→库存边界只传明确定义的主币单位成本，将供应商成交价与冻结汇率继续留在采购凭据。先在隔离副本评估历史数据影响，不自动回改。 **验收**：汇率不等于 1、分批入库、合并到岸费用时，库存成本与冻结主币快照可对账；退货与出库按同币种验算。

#### BUS-005

**P0 · 源码已核 · 分包订单取消未撤回待出库任务，迟到回执可覆盖终态**。 允许待发货订单取消；取消只释放预占与优惠，未撤回待出库单。仓库主要校验出库单状态；订单履约同步没有拒绝取消终态。 [源码依据](../internal/module/order/service/order_payment.go#L202)。

**处理**：取消与撤回待出库经契约进入同一事务；明确定义已发包和迟到回执的终态处理与锁顺序。 **验收**：取消与发包竞争只能按有效状态完成；重复取消和迟到回执不改终态，不产生额外库存流水。

#### BUS-007

**P0 · 源码已核 · 变体批量设价把缺省或无效输入当作数值写入**。 表单价格非必填，由不返回解析错误的转换函数生成数值，Service 校验对象归属但未检查价格语义，数据库定义未阻止负数。 [源码依据](../internal/module/product/dto/product_variant_req.go#L119)。

**处理**：服务端严格区分缺省、无效值与明确输入的零，复用金额校验并在修改或记账前拒绝整批；如需增加数据库约束，先盘点历史数据。 **验收**：覆盖缺字段、空白、非法金额、负数、明确零价和合法正价；无效请求不改变任何所选价格和调价台账。

#### CMS-001

**P0 · 待运行验证 · 公开搜索和评论应统一到可信站点作用域**。 已核对的两处入口把请求参数交给业务层，不同于以服务端站点上下文为范围真源的守门方式；是否有更上游强制校验需要真实路由确认。 [源码依据](../internal/module/content/inbound/http/content_search_handle.go#L20)。

**处理**：共享可信站点解析契约并在读写入口落实；范围不明确则拒绝，业务层保留自身工程约束。 **验收**：在受控双站测试夹具中确认每个访客端点只返回或修改宿主站点所属对象，异常范围不会创建数据。

#### CMS-008

**P0 · 源码已核 · 保存站点语言可留下半写配置，后台缺已发布语言下线确认步骤**。 处理器先单独持久化语言 URL 方案，再调用语言清单保存；清单失败直接返回且不会执行页面失效。后台表单未提交服务要求的下线确认值。 [源码依据](../internal/module/project/inbound/http/project_settings_handle.go#L619)。

**处理**：把语言清单与 URL 方案的校验和元数据写入归为一次业务提交；复用发布撤回的可靠收尾，在后台展示并显式确认影响面。 **验收**：无效语言提交不会修改任何设置；已发布语言先展示影响再确认，下线路由和重建记录可追踪；出错后无半成功假象。

#### FW-005

**P0 · 源码已核 · 已有库升级缺受控执行方式**。 空库按终态结构建库；已有库的摘要不符被拒绝重放，接管脚本主要做结构对账与登记。 [源码依据](../public/schema/schema.go#L131)。

**处理**：保留一表一文件作为终态唯一结构源。定义由当前发行到目标发行的显式升级交付：离线计划、批准的变更与回填、锁、前后验证和记录；先以一个真实增列用例验证，不预设要引入另一套永久结构源。 **验收**：在隔离副本上从旧库升级到新库，旧记录与运营配置保留；新装与升级后结构一致；再次执行可识别已完成。

#### FW-006

**P0 · 源码已核 · 接管脚本的只读与删除边界不一致**。 清理分支在只读退出判断之前；显式清理标记可进入该分支，普通水位刷新也可能清理多余空表。 [源码依据](../scripts/schema-adopt.sh#L107)。

**处理**：让预检无目标库写入；水位刷新和破坏性清理分为不同操作。后者需要独立的显式批准和精确目标列表，并先完成其余预检。 **验收**：在一次性临时数据库覆盖空表、有数据表、存在依赖的表；只读模式和非清理的刷新不删除任何对象；验证失败不会推进水位。

#### PUB-002

**P0 · 待运行验证 · 产物清理对外部引用保护的生产接线尚未证实**。 服务在外部引用回查器缺失时视为没有外部引用；生产构造未在当前路线看到显式接入。是否有真实使用的外部引用生产者仍需确认。 [源码依据](../internal/module/artifact/inbound/http/artifact_router.go#L18)。

**处理**：先枚举全部存活引用持有者；接上明确的查找端口，默认只允许预演或拒绝清理，直到可证明引用完整。 **验收**：无法核实外部引用时不实际删除；已激活、历史回滚引用和外部持有对象都保留；无引用回收可复验。

#### PUB-004

**P0 · 源码已核 · 页面改址冲突发生在访问面切换后，回执却直接终结**。 先激活新路径并尝试修改旧路径，再在数据库事务内校验输入版本；版本冲突时直接将回执设为回滚终态，不再由正常待办收敛。 [源码依据](../internal/module/page/service/page_publish_url.go#L187)。

**处理**：在切换前校验可校验事实；切换后失败按回执继续收敛或在锁内按归属回退，不误撤后来发布。 **验收**：删除、重定向两种旧路径配置下并发改草稿；数据库、访问面和回执最终一致，再次恢复幂等。

#### PUB-005

**P0 · 源码已核 · 实例发布恢复按默认规则反推路径，可能误终结翻译路径回执**。 发布优先用冻结的本地化路由；恢复先按规则路径比较，若不同直接回滚，未到已提交账本与访问面补齐分支。 [源码依据](../internal/module/presentation/service/presentation_publish.go#L126)。

**处理**：复用回执与已提交语言账本的路径和代次事实，验证目标站点与回执归属。 **验收**：自定义翻译路径的账本提交后注入物理切换失败；重启恢复正确 URL，重复恢复无副作用且旧回执不覆盖新发布。

#### ADM-001

**P1 · 源码已核 · 不存在的规则可以保存分配并留下孤儿记录**。 规则模型未找到时返回 nil 实体和 nil 错误；保存端只检查错误并在另一事务替换分配，未检查实体是否存在；当前表无阻止孤儿分配的外键。 [源码依据](../internal/module/admin/model/rule_model.go#L63)。

**处理**：沿用规则删除的锁顺序，在同一事务确认存在并替换分配；若新增外键，先对已有孤儿做只读盘点与显式迁移。 **验收**：合法规则可保存并更新快照；已删除、从未存在及与删除并发时没有孤儿记录。

#### BUS-006

**P1 · 源码已核 · 部分退货逐笔截断导致累计退款少分币**。 每笔按当次件数整数除法计算并冻结退款额，不包含累计尾差。 [源码依据](../internal/module/order/service/order.go#L771)。

**处理**：按同一事务中的有效已分配额与累计可退量计算增量；撤销、拒绝及历史已付款遵守明确口径。 **验收**：3 件一次退完、分 1+2、分 1+1+1 结果相同；撤销后重申请不超退。

#### CMS-002

**P1 · 待运行验证 · 文章删除只明确了内容删除与失效通知，撤回结果未贯通验收**。 单删和批删提交后仅通知内容失效；未在这条链上找到与创建/修改相同的显式投放清理。异步下线及表级清理仍需对账，不直接断言线上残留。 [源码依据](../internal/module/content/service/content_service.go#L476)。

**处理**：先约定删除已发布文章是拒绝还是协调撤回；若允许，复用发布撤回回执和译文归档或删除政策，集中承接所有删除入口。 **验收**：两站两语文章从已发布到删除，单删、批删和外部接口对 URL、译文、回执及恢复的语义一致。

#### CMS-003

**P1 · 源码已核 · 采购概览把统计错误或未接入显示为空统计**。 读口忽略 PurchaseOverview 错误并在缺依赖时也返回空结构；无法区分真实零业务与故障。 [源码依据](../internal/module/overview/inbound/http/overview_router.go#L110)。

**处理**：仅未选择工程或正常无数据时显示真空态；有工程但读口故障用统一失败出口；若此页已开启则装配时验证所需读口。 **验收**：验证无工程、真空数据、读口故障、正常数据四种情形；后两类状态不能混淆。

#### CMS-006

**P1 · 源码已核 · 文件覆盖后元数据写入失败，换图无恢复闭环**。 换图先覆盖原文件，元数据更新失败只记录日志；现有附件对账检查路径存在，不确认内容与元数据一致。 [源码依据](../internal/module/media/service/media.go#L631)。

**处理**：选用可恢复版本切换或保留旧对象的有界补偿；同步定义在途替换、元数据与变体的对账。 **验收**：在文件写后与 DB 提交前注入失败，恢复后原路径、实际内容、元数据和变体一致；重复操作可重试。

#### CMS-007

**P1 · 源码已核 · 文章批量删除未限定文章类型，分类保护未被调用**。 文章与分类共用存储；批删只在工程中读取并删除记录，未验证实体类型，也没有走专用的分类引用检查。 [源码依据](../internal/module/content/service/content_service.go#L877)。

**处理**：先在同事务确认整批均为同工程文章，再执行删除；保留分类专用检验，非法标识使用标准批量错误。 **验收**：仅文章的合法批次可删；混入其他类型或非法标识时整批拒绝，文章、分类及其引用保持不变。

#### FW-007

**P1 · 待运行验证 · 分离运维 DDL 与服务启动后是否仍校验版本需实测**。 禁用启动迁移会跳过 schema.Apply；doctor 结构检查只读源码文件与内嵌摘要。这两处不能证明线上实例已检查实际数据库水位。 [源码依据](../config/register.go#L55)。

**处理**：先确认其他就绪组件是否已覆盖等价检查；如缺，抽出只读版本校验，与 DDL 运行开关解耦，并允许显式声明本次支持的库版本。 **验收**：生产应用角色禁用迁移时，正确水位可就绪，旧水位或不可读取时报清晰原因且不接业务流量。

#### FW-022

**P1 · 源码已核 · 接管脚本创建参考库与应用装载参考库使用不同配置解析**。 psql 和 pg_dump 取 Shell 手工抽取的 YAML 字段；临时库的 Go 装载仅显式覆盖库名，其他连接字段仍按应用的环境变量解析。 [源码依据](../scripts/schema-adopt.sh#L24)。

**处理**：统一解析成一份明确的运维连接配置，让参考库创建、结构装载、对账和清理都使用同一来源。连接不一致时提前拒绝，不在日志中输出凭据。 **验收**：用替身验证 YAML 与环境覆盖不同时各命令选择同一端点；在一次性测试库演练预检，确认没有访问另一个端点。

#### FW-023

**P1 · 源码已核 · 接管水位预检没有验证角色、策略与菜单映射的最低可用性**。 结构对账明确排除数据，之后只检查词条、权限目录与菜单的键是否存在；缺少实际授权策略和菜单权限关联不会在这一步被发现。 [源码依据](../scripts/schema-adopt.sh#L96)。

**处理**：复用现有授权与菜单对账作为目标库水位的前置检查；验证发行定义的必需对象与引用一致性，不把用户自定义角色或菜单重置为种子。 **验收**：同结构但关键授权策略或菜单关联缺失的隔离库，给出明确差异且水位不推进；合法自定义配置保留。

#### PUB-001

**P1 · 源码已核 · 内容模板删除要求引用反查端口，但模块桥接未传入**。 Service Link 接收 ReferencePort；当前模块 Link 只转发失效器和影响面 providers；删除分支在端口缺失时拒绝。 [源码依据](../internal/routers/install_wiring.go#L200)。

**处理**：显式注入共用原事务的引用反查端口，延续缺端口拒绝和工程范围，不用测试假实现绕过实际装配。 **验收**：组装真实路由后，无引用可删；有页面、实例或主题引用时不删除且返回影响信息；并发新增引用和删除保持一致。

#### PUB-003

**P1 · 待运行验证 · 页面创建和蓝图按工程初始化使用不同读取路径**。 页面从 blueprint ID 走通用初始化；蓝图另有按工程和版本的初始化入口。数据库已存在 RLS，不从调用差异推定已发生跨工程泄露。 [源码依据](../internal/module/page/service/page_document.go#L98)。

**处理**：先用正式角色验证当前读路径；若未携带工程作用域，统一到既有按工程可见读口，避免再实现一套认领逻辑。 **验收**：同工程私有和全局公共蓝图按规则可初始化，其他工程的私有资源不可读；失败不创建半成品页面。

### B3 单实例发行、安装与灾备

#### FW-009

**P0 · 源码已核 · 默认部署脚本消费旧包路径与环境私有配置包**。 README 和 CI 的资产与 Go 构建没有产出旧部署脚本查找的归档；远端辅助脚本还依赖固定配置压缩包。 [源码依据](../.github/workflows/go-test.yml#L24)。

**处理**：定义一种单实例发行包，按真实运行时依赖列清单；用本地隔离环境验包和启动；移除历史环境默认值，运维目标与密钥由环境控制。 **验收**：从干净工作区构建，脱离仓库启动；核对真实发布文件、持久卷和配置；更新失败不覆盖可用实例，数据库版本不兼容时不盲退二进制。

#### FW-010

**P0 · 源码已核 · 缺可公开交付的生产首管理员初始化流程**。 快速开始涵盖启动与探针，默认数据中存在管理员记录，开发快登受专门条件限制；已检查的公开入口未提供生产首次设置凭据和恢复的闭环。 [源码依据](../../README.md#L45)。

**处理**：优先做本机受授权的一次性管理员初始化和显式恢复；不发布默认明文，不让生产依赖开发登录，不向日志输出凭据。 **验收**：干净发行包、空库、release 模式初始化后可登录并建站；初始化重复执行不覆盖账号；恢复命令明确留痕。

#### FW-011

**P0 · 源码已核 · 站点恢复校验路径与真实激活根不一致**。 restore 检查固定路径，发布内核默认路径多一层，且支持显式指定。 [源码依据](../pkg/publish/root.go#L9)。

**处理**：用同一根目录约定和备份清单定位真实产物、激活状态和媒体；恢复后对启动实例做 URL 抽查而不是只看目录存在。 **验收**：默认根和自定义根均演练；悬空激活必须失败；有效站点 CSS、媒体和页面可读。

#### FW-018

**P0 · 源码已核 · 站点备份归档会解引用激活链接，恢复后不再是符号链接**。 使用与脚本相同的归档参数在本机临时目录实测，解包后的激活路径是普通目录；去掉解引用选项时是指向原结构的符号链接。 [源码依据](../scripts/backup.sh#L80)。

**处理**：归档激活链接本身并在恢复时比对其类型、目标及归档清单；同时收口 FW-011 的路径约定。 **验收**：用已发布两个版本的站点备份到新路径，核对 URL、内容、发布历史并执行回滚，在同一报告中记录两条同步结果。

#### FW-012

**P1 · 源码已核 · 仅恢复站点资产仍预先要求数据库 dump**。 站点分支之前无条件寻找并验证数据库 dump，而脚本声明支持把站点资产恢复和数据库恢复分开做。 [源码依据](../scripts/restore.sh#L82)。

**处理**：按恢复模式校验各自的必要输入；资产缺失必须给明确结果，不能无输入报告成功。 **验收**：资产归档加对应校验清单可离线恢复，无需连接数据库；DB 模式缺 dump 仍明确失败。

#### FW-013

**P1 · 源码已核 · 生产模板与静态资源说明和当前嵌入方式不一致**。 README 仍称后台模板和 /static 从文件系统提供；当前非开发 renderer 使用嵌入模板，静态包也有源码清单。 [源码依据](../../README.md#L82)。

**处理**：基于干净包验收更新 README，明确嵌入部分与配置、上传、产物等持久目录的区别。 **验收**：不复制模板源码，release 包可打开登录、后台和工作台并加载生产资源；不把开发模式行为写成生产要求。

#### FW-025

**P1 · 源码已核 · doctor 用独立配置解析和宽松依赖判据，能给出正式启动不可用的绿灯**。 doctor 自行解析配置子集，不复用正式启动的严格键校验或 GOWP_* 覆盖；Redis 禁用或不可达仅为警告。正式启动要求会话存储。 [源码依据](../cmd/wp/doctor.go#L133)。

**处理**：复用正式配置的纯解析快照；区分只给建议的开发体检与发行前严格预检，后者不能因必需依赖仅告警而报告成功。 **验收**：同份 YAML 与环境覆盖在体检和启动解析得到同一目标；未知键报告失败；必须的会话依赖缺失时发行预检不通过。

#### FW-026

**P1 · 源码已核 · 严格配置只解码首个 YAML 文档，后续配置被静默忽略**。 LoadBytes 启用 KnownFields，但只解码一次，未验证其后是否还有配置文档或错误。 [源码依据](../config/snapshot.go#L149)。

**处理**：明确只支持一份 YAML 配置；在首个文档之后确认结束并拒绝多文档，不隐式叠加。 **验收**：单文档、允许的空输入和注释行为不变；第二份非空文档或第二段语法错误按约定拒绝。

#### FW-027

**P1 · 源码已核 · 队列 Redis 显式指定库 0 仍被主 Redis 库号覆盖**。 队列库号是 int，缺省和显式零合并为同一值；构建快照时以等于零表示继承，环境变量覆盖为零也会再被替换。 [源码依据](../pkg/queue/provider/provider.go#L11)。

**处理**：只在未设置时继承；显式零按零处理。YAML 和环境覆盖沿同一入口保留存在性。 **验收**：默认主库为非零时分别验队列库省略、显式零、显式非零、环境覆盖零；发布与消费选中同一预期端点。

#### FW-031

**P2 · 源码已核 · 公共 UI 和编辑器测试文件仍进入生产静态文件源**。 构建时排除测试文件的显式清单只覆盖应用资产层；公共 UI 和编辑器各自递归嵌入 assets，两个目录内仍有测试文件，随后接入同一静态资源源。 [源码依据](../cmd/assetbuild/main.go#L339)。

**处理**：将测试夹具移出发行资产树，或对所有生产资产层采用同一排除口径；不要仅通过 HTTP 包装隐藏仍嵌在二进制里的文件。 **验收**：生产嵌入清单及静态文件源均不含测试文件，隔离 HTTP 验收确认对应请求返回 404；正常 UI 和编辑器资源仍可读。

### B4 运营扩展、任务及接口契约

#### BUS-003

**P1 · 待运行验证 · 裁剪或自建组合根需要明确结账的必需端口**。 建单中缺库存端口时会跳过预占，购物车缺支付端口时可以返回已创建订单及支付错误；此项不等于默认组合根漏接。 [源码依据](../internal/module/order/service/order.go#L654)。

**处理**：为支持的交易模式列出必需端口，在组合根 fail-fast；只有已定义业务语义的降级才保留，区分订单已创建但支付失败和订单未创建。 **验收**：订货模式启动前验证库存与支付端口；目录和零元模式也单列；网关故障后已有订单可继续处理、无未定义的部分写入。

#### BUS-004

**P1 · 待运行验证 · 退款结果未知后的收敛机制需端到端验收**。 某些网关结果会留下 pending；同退款号重试可直接读取原记录；订单侧保留退款引用。尚未证明所有受支持通道都有后续收敛方式。 [源码依据](../internal/module/payment/service/refund.go#L64)。

**处理**：按驱动列出明确失败、结果未知、迟到成功能走到哪里；只有缺补偿时才加轮询或人工收敛，复用同一退款号幂等。 **验收**：模拟超时、明确拒绝、迟到成功和重复回执；退款与订单均达到终态，且不重复退款。

#### CMS-005

**P1 · 源码已核 · 已取消的预译作业仍可提交迟到草稿**。 取消可把 running 标为 canceled；结果回写先写草稿，再执行带租约和状态条件的任务更新，调用方忽略了零行更新。 [源码依据](../internal/module/l10n/model/job_model.go#L111)。

**处理**：在草稿事务中原子校验作业仍运行且持有相同租约；无权写入则整笔不落，不把成功状态外泄。 **验收**：用受控慢翻译器，先开始后取消再返回；任务保持取消且没有新草稿，正常完成及旧租约也分别验证。

#### CMS-009

**P1 · 源码已核 · 国家字典变化后，新编译仍可使用进程旧国家清单**。 结算国家清单第一次读取成功后按语言缓存在进程 Map，无过期或失效入口；该方法注入页面和实例编译。 [源码依据](../internal/module/sysconfig/service/sysconfig_runtime.go#L16)。

**处理**：为新编译读取的字典提供明确版本或有界缓存；只在支持的字典更新入口触发失效并定义生效时间。不要让已发静态页面即时读取数据库。 **验收**：先预热、再在隔离库按运维流程更新国家字典，新预览和发布在约定时间内使用新值，而静态页仍按发布版本服务。

#### FW-014

**P1 · 源码已核 · 事件脚手架没有被验证的运行时样板**。 CLI 能生成事件监听入口；应用展示出队列、周期任务与发布回调等已用通道，没有在审阅到的组合根看到同一事件总线的注册样板。 [源码依据](../cmd/wp/generate.go#L159)。

**处理**：先区分提交后副作用、进程内异步与持久任务。只选一个已有真实场景接通样板，若暂不接通，则把事件生成入口标为未装配，不新增总线。 **验收**：以真实模块启动 worker；覆盖提交后触发、回滚不触发、失败重试和重复执行的业务幂等。

#### FW-015

**P1 · 源码已核 · 投递记录提交与首次入队不是原子操作**。 Webhook 已先保存投递行、再逐条入队；发生部分入队失败时要依赖待投递重放。重放存在，所以不能直接描述为事件丢失。 [源码依据](../internal/module/webhook/service/webhook_delivery.go#L109)。

**处理**：按当前队列后端能力，复用事务入队或现有投递表作为持久待办；明确稳定的投递标识、重试责任和积压可见性，不承诺恰好一次。 **验收**：临时队列不可用、部分入队、重复回放与重启下最终可追踪；外部重复请求不会产生额外业务副作用。

#### FW-016

**P1 · 源码已核 · OpenAPI 导出是路径目录，不是已校验的 API 契约**。 导出主要从权限种子提取方法、路径、标题，另加手写平台入口；无权限文件时继续输出部分结果。 [源码依据](../cmd/wp/openapi.go#L63)。

**处理**：先明确支持对外集成的 JSON API 范围，将其实际 DTO、身份与错误协议纳入导出，复用路由清单做对账；授权目录仍保留原真源。 **验收**：选一条真实 JSON API 校验请求、成功与拒绝响应；缺失输入或已声明端点漂移时 CI 明确报错。

#### FW-020

**P1 · 源码已核 · 慢定时任务阻塞调度轮询且超时停机未取消在途任务**。 轮询同步执行各任务，任务上下文脱离停机取消；等待超时仅记录日志，随后继续关闭组件。 [源码依据](../pkg/schedule/scheduler.go#L181)。

**处理**：定义单任务超时、异任务调度隔离和停机预算；仍保留同任务互斥，禁止继续接新任务。 **验收**：一个慢任务不推迟另一到期任务；停机验证在途任务退出、超时结果可追踪，组件关闭顺序符合契约。

#### OPS-001

**P1 · 源码已核 · 知识向量重建有固定截断但仍标记为 active**。 只读取有序的前 5000 个当前切片，重建覆盖空间向量并标 active；该路径不报告遗漏。 [源码依据](../internal/module/knowledge/service/knowledge_service.go#L365)。

**处理**：短期在超限时给明确结果，保留原可用索引；需要大知识库时再做有边界的可恢复分批任务，构建完成后才切换可见索引。 **验收**：覆盖 4999、5000、5001 切片；不会把部分索引报告为全量；中断后旧索引仍可用或明确降级。

#### OPS-002

**P1 · 源码已核 · 知识重建的远程批处理直接占用后台写请求**。 HTTP handler 直接调用 BuildSpace；服务在本请求上下文中批次调用外部 embedding 后覆盖向量，构建不是已接线的可恢复作业。 [源码依据](../internal/module/knowledge/inbound/http/knowledge_handle.go#L123)。

**处理**：在模型规模验收支持该需求时复用现有持久任务，保留任务与工程归属、总时间预算、取消、幂等以及最终切换。 **验收**：慢提供方、请求断开、worker 重启及重复请求下，任务可查询且有限时完成或显式失败；不残留无限期 building。

#### OPS-003

**P1 · 待运行验证 · SMTP 自定义服务的出站约束需要部署策略和实际验收**。 配置提供自定义服务器，发送器使用自己的拨号路径；当前审阅未证明有统一的账户级出站授权或等价部署网络策略。 [源码依据](../internal/module/mail/service/mail_account.go#L425)。

**处理**：定义显式目标策略：支持管理员批准的企业中继，默认只允许部署声明的目标；保存、连接测试和 worker 发送共用策略，不仅在 UI 层校验。 **验收**：在隔离环境以假 SMTP 仿真，未批准目标不会连接；批准中继正常工作；探活和发信使用同一归口。

#### OPS-004

**P1 · 待运行验证 · 机器人身份绑定须明确操作人和写委托边界**。 控制器向服务传入绑定请求，服务落库时默认启用写委托；当前证据未证明所有允许访问该入口的角色都获准代理目标账号。 [源码依据](../internal/module/imbot/inbound/http/imbot_handle.go#L114)。

**处理**：先确认实际授权表和产品规则；在服务层显式接收可信操作者，按自助绑定、委派绑定、写委托分开授权并留痕。 **验收**：使用既有角色夹具验证自助、受托和无权限角色；角色变化和解除绑定及时停止委托。

#### OPS-005

**P1 · 源码已核 · 报表请求的取消可以丢弃共享采集缓冲**。 查询在参数校验前以自身上下文触发全工程刷盘；刷盘先拆掉共享缓冲，数据库失败后未归还。 [源码依据](../internal/module/analytics/service/analytics_query.go#L40)。

**处理**：由采集生命周期持有刷盘上下文，独立限时；若选择可丢失策略，显式计量丢弃，不把失败计作正常采集。 **验收**：两工程各有待刷事件时取消报表请求，断言另一工程不被该请求丢弃；注入 DB 故障验证重试或丢弃计数。

#### OPS-006

**P1 · 源码已核 · 取消定时活动可覆盖调度器已经领取的状态**。 取消先读 scheduled 再只按 ID 写 draft；调度器可在两次操作之间将活动领取为 sending。 [源码依据](../internal/module/mail/service/mail_campaign_schedule.go#L52)。

**处理**：取消与启动统一用条件状态转换；只有真正取得状态转换的一方才能执行后续。 **验收**：用隔离夹具让取消与领取同时竞争；只有一方成功，拒绝方不改状态，不发送真实邮件。

#### CMS-004

**P2 · 待运行验证 · 主数据审计批次的同工程契约应固定在入口**。 模型按首行定义写入范围，尚未验证上游所有批次都按工程分组，或混批是否能得到对外一致的失败响应。 [源码依据](../internal/module/masterdata/service/masterdata_record.go#L18)。

**处理**：先查真实调用，再明确单批只能一个工程或服务统一分组；保留既有事务语义。 **验收**：混工程、缺工程和合法同工程三种批次在真实角色下表现符合声明，失败不留下审计半批。

#### FW-021

**P2 · 源码已核 · Map 与 Each 可能把父上下文取消当作完成**。 子任务因取消未进入回调时不记错误，汇总仍返回 nil 错误；批量编译封装也会把零值结果传给进度回调。 [源码依据](../pkg/task/task.go#L235)。

**处理**：保留先发生的真实回调错误；否则取消时按明确约定返回错误，不把未完成标为成功。 **验收**：预取消、中途等待并发额度时取消及回调真实失败分别测试；进度不误报成功。

### B5 可选部署拓扑增强

#### FW-017

**P2 · 源码已核 · 先建立单实例交付基线，不把多实例当作必要条件**。 发布运行时以本机产物与激活路径为基础；项目架构明确单实例边界。 [源码依据](../../architecture.md#L51)。

**处理**：首发明确单实例；仅在部署目标明确后设计共享产物与激活记录、锁和恢复一致性，优先保留静态访客路径。 **验收**：单实例发行写清非目标；如实施多实例，双节点切换启动、并发发布、同步失效、故障转移需实际验收。

#### FW-028

**P2 · 源码已核 · 数据库解析器配置有公开开关但未接入运行时**。 配置公开 resolver.enabled、策略和主从列表，正式连接初始化仍只构造单一连接入口；当前字段仅作为预留结构。 [源码依据](../config.yaml.example#L103)。

**处理**：当前阶段明确不支持启用，把未实现的开关拒绝或移除；如果读写分离立项，再另行定义事务、RLS、写后读取与复制延迟契约。 **验收**：当前版本不会对无效开关沉默；若实施拓扑扩展，真实验收事务不跨连接、读写一致性和故障切换。

---

## 整改实施状态（2026-12-21 收尾更新，基于 HEAD `e42cc398afa05aa6039f4539202a4bcde0573bb8`）

> 保留上方全部原始审阅证据与结论；本节与 `docs/framework-readiness-issues.json` 完全一致。**口径：53 项已通过核心回归、7 项能力边界已收口、0 项已实现待专项验收、0 项阻塞；60 项均已在仓库与隔离环境口径收口。部署期真实主机参数与生产部署、OPS-002 无任务级取消接口与真实浏览器/压测、OPS-003 真实生产出口防火墙与公网 DNS 基础设施策略仍属生产/部署级验收，不表述为框架已在生产环境验收通过。**

| 状态 | 数量 |
| --- | ---: |
| 已通过核心回归 | 53 |
| 能力边界已收口 | 7 |
| 已实现待专项验收 | 0 |
| 阻塞 | 0 |
| 实现未完成 | 0 |
| 合计 | 60 |

### 60 项明细

| ID | 优先级 | 状态 | 实际改动/现状 | 验证证据 |
| --- | --- | --- | --- | --- |
| FW-001 | P0 | 已通过核心回归 | cmd/make-module 与 cmd/module-info 同步切换至配对排序的 public/lang/{zh-CN,en-US}/<name>.json。 | go test -v ./cmd/make-module PASS。 |
| FW-002 | P0 | 已通过核心回归 | 修复脚手架生成代码 ErrProjRequired 常量、未用导入及 c.Page -> c.View。 | TestScaffoldGeneratedModuleCompiles PASS。 |
| FW-003 | P1 | 已通过核心回归 | 新增 cmd/wp/check_module.go（wp check:module <name>）统一检查目录/manifest/双语 JSON/router 接线/SQL 三表（边界正则防误命中），注册至 cmd/wp/main.go:60。 | go test -v ./cmd/wp PASS；check:module project 与 order 均 pass=8 warn=0 missing=0。 |
| FW-004 | P1 | 能力边界已收口 | cmd/wp/main.go 与 README.md 明确标定套件为“计划态裁剪清单，非运行时开关”。 | go test -v ./cmd/wp PASS。 |
| FW-005 | P0 | 已通过核心回归 | docs/quickstart.md 补充受控升级四步流程；scripts/schema-adopt.sh 增加安全只读“仅 CREATE TABLE 列序差异”提示（保留严格 diff -u 退出码 1）。 | 隔离 PG 三态实测：完全一致 exit=0、仅对调列序提示并 exit=1、类型变更无误提示并 exit=1；表尾列升级演练通过并幂等重跑。 |
| FW-006 | P0 | 已通过核心回归 | scripts/schema-adopt.sh 仅在同时传 --drop-extra 与 --apply 时允许删表。 | 隔离 PG 实测 dry-run 与普通 --refresh --apply 均非 0 退出且保留多余表。 |
| FW-007 | P1 | 已通过核心回归 | config/register.go 禁用启动迁移时改为执行只读 verifySchemaWatermark(db) 核验 sys_baseline。 | go test -v ./config -run TestVerifySchemaWatermark PASS（含 SQLSTATE 42501）。 |
| FW-008 | P1 | 已通过核心回归 | cmd/make-module 新增生成非超管 RLS 隔离测试模板 public/test/<name>/rls_<name>_scope_test.go。 | go test -v ./cmd/make-module PASS（含 go test -c 编译验证）。 |
| FW-009 | P0 | 能力边界已收口 | 已移除 `scripts/deploy.sh` 与 `scripts/server-deploy.sh` 全部历史硬编码（`43.106.91.190`、`/www/wwwroot/erp`、`dist/embed/*_amd64.tar.gz`、`config.yaml_iFr7r.tar.gz`、`sshpass`/`StrictHostKeyChecking=no`、`kill -9`/`nohup`），改为消费 `scripts/build-release.sh` 产物的参数化单实例脚本（缺参 `exit 2`、校验 `SHA256SUMS`、挂载持久目录不覆盖、切版前跑 `wp doctor`、重启失败仅在 `schema_digest` 一致且显式要求时回退）；`README.md:70` 已同步。真实主机参数、密钥托管与进程管理由运维部署期显式传入，未执行真实生产部署。 | 隔离 `/tmp` 实测 8/8 通过（缺参 `RC=2`、正常安装保留持久目录、`wp doctor` 失败拒切、校验和篡改拒切、同 `schema_digest` 自动回退、异 `schema_digest` 拒绝盲退旧二进制）；纯发行目录 `restore.sh --site`、`schema-adopt.sh`（含首次接管 `RC=0`）与 `wp doctor queue` 4 态均已通过。 |
| FW-010 | P0 | 已通过核心回归 | cmd/main.go 新增幂等 -init-admin CLI（强校验、环境变量读密、ON CONFLICT 不覆盖、自动复制超管策略、审计留痕）；注：sys_admin.sql 历史默认种子未擅自删除。 | go test -v ./cmd -run TestInitAdmin PASS；/tmp 仓库外 release 演练：-migrate-only -> 建 opsboot(policies_copied=569) -> 复跑 already_exists 未覆盖 PASS。 |
| FW-011 | P0 | 已通过核心回归 | scripts/restore.sh 改为从 env/manifest.env 读取 artifact_root/storage_dir 并校验 $ARTIFACT_ROOT/public/active。 | scripts/restore.sh --site 实测悬空链接与空备份均拒退。 |
| FW-012 | P1 | 已通过核心回归 | scripts/restore.sh 将 .dump 检查移至 --site 分支之后。 | scripts/restore.sh --site 实测无 .dump 可正常恢复站点产物。 |
| FW-013 | P1 | 已通过核心回归 | README.md 已对齐模板/静态资产 go:embed 内嵌与持久目录边界。 | /tmp 脱离源码目录 release 二进制 HTTP 实测：/livez 200、/readyz 200、/admin/login 200（7259B）、/static/js/ui/theme-boot.js 200。 |
| FW-014 | P1 | 能力边界已收口 | cmd/wp/main.go、generate.go 与 docs/quickstart.md 明确标定应用未默认装配全局 event.Bus，持久异步引导用 make:job（queue.EnqueueTx）。 | go test -v ./cmd/wp PASS。 |
| FW-015 | P1 | 已通过核心回归 | webhook_delivery.go DispatchEvent 在 Transaction 内调用 queue.EnqueueTx（postgres 队列原子提交/回滚，非事务队列回退 + errors.Join）。 | go test -v ./internal/module/webhook/service -run TestDispatchEvent_ PASS。 |
| FW-016 | P1 | 能力边界已收口 | cmd/wp/openapi.go 移除读权限目录失败静默降级并明确标定为路径目录（非完整 DTO 契约）。 | TestBuildOpenAPIJSONFailsWhenPermissionCatalogMissing PASS。 |
| FW-017 | P2 | 能力边界已收口 | architecture.md 明确标注单实例首发基线（非多实例目标）及后续扩展前提。 | 文档已核对。 |
| FW-018 | P0 | 已通过核心回归 | scripts/backup.sh 改为 tar -czf 保留符号链接。 | tar 与 restore.sh --site 实测符号链接 ../../../artifacts/hash1 完整保留且可读。 |
| BUS-001 | P0 | 已通过核心回归 | inventory_change.go isShipOut 同时识别 order_shipment 与 outbound_order。 | TestBUS005 真实 PG 验证 ShipOutbound 后 reserved_quantity 2->1、quantity 10->9 且流水记 outbound_order/-1。 |
| BUS-002 | P0 | 已通过核心回归 | purchase_receipt.go applyLandedCosts 同步对 stockLines[i].CostPrice 乘汇率 rate。 | TestBUS002ApplyLandedCostsMatchesFXBaseUnitCost PASS（rate=7.2 下均为 86.4）。 |
| BUS-003 | P1 | 能力边界已收口 | NewOrderModule 与 NewCartModule 启动期对必需端口 panic fail-fast；服务层直接 NewService 的 nil 退让因既有 multi_storefront_commerce_e2e_test.go 夹具保留。 | TestBUS003CheckoutPortFailFastAndModes PASS。 |
| BUS-004 | P1 | 已通过核心回归 | 修复 payment/service/transaction.go:277-287 移除 EventRefunded 按 RefundNo 匹配的 external_app 限制并修正带 RefundNo 的 EventFailed kind=refund。 | TestBUS004RefundConvergenceAndIdempotency（真实 PG + fakeRefundGateway PASS，网关 Refund 仅调 1 次）。 |
| PUB-001 | P1 | 已通过核心回归 | 新增 internal/routers/template_refs_bridge.go（NewCompositeTemplateRefReader）覆盖全 FK 并在 install_wiring.go:203 接线。 | TestPUB001CompositeTemplateRefReaderCoversAllFKs（真实 PG PASS）。 |
| PUB-002 | P0 | 已通过核心回归 | 新增 internal/routers/artifact_refs_bridge.go（PresentationExternalContentRefs）反查未删除 presentation_artifacts.manifest->files 并在 install_wiring.go:209 接线。 | TestPUB002PresentationExternalContentRefsProtectsGC（真实 PG PASS）。 |
| PUB-003 | P1 | 已通过核心回归 | 修复 blueprint_model.go 补齐 TransactionScoped/rls.ScopeTx 与 LatestVisibleVersion，page_document.go 传入 req.ProjectID。 | TestPUB003BlueprintRLSAndPageCreateIsolation（真实非超管 RLS 角色 PASS）。 |
| OPS-001 | P1 | 已通过核心回归 | knowledge_service.go 读取 maxBuildChunks+1 (5001)，超限拒标 active 并置 inactive(chunk_limit_exceeded)，保留旧向量。 | TestOPS001KnowledgeBuildSpaceChunkBoundaries（真实 PG pgvector 4999/5000/5001 PASS）。 |
| OPS-002 | P1 | 已通过核心回归 | 接入持久队列 `public.sys_jobs`（`knowledge:space:build`，仅存 `{projectId,spaceId}`，`WithUnique(30m)`+`WithMaxRetry(2)`）：`POST /knowledge/spaces/build` 原子入队返回 `202`，新增 `GET /knowledge/spaces/build/status`，`install_wiring.go:308` 接线 `RegisterTaskHandlers`；`TryClaimSpaceBuilding` 返回 `claimTime` 围栏；`pkg/queue` 新增 `SupportsTxEnqueue()`（默认 `asynq`/未启用返回 `503`），`cmd/wp/doctor.go` 新增 `checkQueue`；提取 `replaceEmbeddingsTx` 保持裸 SQL 预算=2，清理 `tx_boundary_scan_test.go` 过期条目。**无任务级取消接口**，断开 HTTP 不取消已入队 `sys_jobs`。 | `TestOPS002DurableQueueBuildLifecycle`（PASS 1.27s）+ `TestNoNewRawSQL`（PASS 0.30s）+ `TestServiceWritePathsHaveTransactionBoundary`（PASS 0.16s）+ `pkg/queue/...` + `cmd/wp/...` + `go build ./...` PASS；未覆盖真实浏览器与生产规模压测。 |
| OPS-003 | P1 | 已通过核心回归 | `pkg/mailer/provider/smtp.go` 新增 `CheckSMTPTarget`（复用 `ssrf.IsForbiddenIP`/`ssrf.LookupIP`）与单次解析直连已校验 IP（保 `ServerName` 防重绑定 TOCTOU）、密码脱敏；`CreateAccount`/`UpdateAccount` 与共用工厂 `senderFor` 统一策略，支持 `GOWP_MAIL_SMTP_ALLOWED_HOSTS`。2026-12-22 确认新建 SMTP 端口必填（表单默认 `587`），补齐 `TestMailAccountSaveRedirectHidesInternalError` 夹具端口 `587` 并收口 `mail/feature` 其余 9 项陈旧断言（`401e09ba2`/`canAccess`/`e6e6d85be`），整包全绿。真实生产出口防火墙与公网 DNS 策略仍属部署级验收。 | `go test -count=1 ./public/test/mail/feature/...`（`ok 32.703s` 整包全绿）+ `TestOPS003UnifiedSMTPOutboundPolicy`（PASS 0.15s）+ `TestSMTPSendSSLRespectsCanceledContext` + `TestValidateAccountReqSMTPBoundary` + `internal/module/mail/...` PASS。 |
| OPS-004 | P1 | 已通过核心回归 | DirectBindAdmin 增加显式可信操作者边界与可选 AllowWrite *bool，inbound_dispatcher.go 在 AllowWrite=false 时全面拒绝写委托（prompt 约束 + 不发确认卡 + 拒绝卡片/文本确认）。 | TestOPS004DirectBindOperatorBoundary + TestOPS004DirectBindAllowWriteFalse + TestReadOnlyBindingRejectsWriteDelegation（真实 PG + 单测 PASS）。 |
| CMS-001 | P0 | 已通过核心回归 | 修复 content_public_search_req.go:4（required,uuid -> omitempty,uuid）并统一接入 builtin.SiteScopeFromCtx，跨站 projectId 拒 403，未传自动绑定 A。 | TestCMS001PublicSearchAndCommentScopeIsolation + TestControllerHandlersStayOrchestrationOnly PASS。 |
| CMS-002 | P1 | 已通过核心回归 | content_service.go 单删/批删同事务调用 ReplaceTargetsTx(..., nil) 并提交后调 FinalizeWithdrawReceipts（l10n 译文按现有策略保留，待产品如需级联删除单列决策）。 | TestCMS002TwoSiteTwoLocaleDeleteAndBulkDeleteWithdraw + TestCMS002ArticleDeleteAndBulkDeleteWithdrawTargets（真实 PG 两站两语 PASS，投放全禁用、回执全收尾、物理软链清理）。 |
| CMS-003 | P1 | 已通过核心回归 | overview_router.go readPurchaseStats 改为返回 error，缺端口或查库错误走错误出口。 | TestCMS003ReadPurchaseStatsDistinguishesEmptyMissingAndError（4 态 PASS）。 |
| CMS-004 | P2 | 已通过核心回归 | masterdata_record.go buildChangeRowsBatch 写库前校验同批单一 ProjectID。 | TestBuildChangeRowsBatchRejectsMixedProjects PASS。 |
| FW-019 | P1 | 已通过核心回归 | 统一 cmd/wp/main.go 中 make:module / make:component 帮助参数顺序并同步测试。 | go test -v ./cmd/wp -run TestExecute PASS。 |
| FW-020 | P1 | 已通过核心回归 | pkg/schedule/scheduler.go loop 改为异步派发（保留同步 Tick），Stop 超时触发 jobCancel。 | TestFW020SlowJobDoesNotBlockFastJobAndStopTimeoutCancels PASS。 |
| FW-021 | P2 | 已通过核心回归 | pkg/task/task.go 在 wg.Wait 后无业务错但 subCtx 已取消时返回 subCtx.Err()。 | TestMapAndEachPropagateParentCancel PASS。 |
| BUS-005 | P0 | 已通过核心回归 | inventory 新增 CancelOutboundDraftsTx（排序加锁、已发包拒撤、已撤销幂等）；order_lifecycle.go 同事务撤销待出库单并置分包 cancelled；SyncFulfillment 跳过终态。 | TestBUS005CancelOrderCancelsPendingOutboundsAndBlocksRace（真实 PG PASS，覆盖双竞争与库存流水账本）。 |
| BUS-006 | P1 | 已通过核心回归 | return_model.go 新增 SumQuantityAndAmountByOrderItemsTx，return.go 改用 cumulativeLineRefundAmount 累计件数分摊。 | TestCumulativeLineRefundAmountConservesTotal PASS（100 分 3 次退精确得 33/33/34）。 |
| PUB-004 | P0 | 已通过核心回归 | page_publish_url.go Activate 前校验 InputVersion，切换后遇 ErrInputMoved 保留 pending 并触发待办唤醒。 | TestPUB004SettleUpdateURLInputMovedKeepsPendingAndNotifies PASS。 |
| PUB-005 | P0 | 已通过核心回归 | presentation_publish_paths.go receiptPathStillCurrent 优先读 GetPublication 并归一化路径空白。 | TestPUB005CustomLocalizedPathRecoveryAndIdempotency（真实 PG + LocalStore PASS）。 |
| CMS-005 | P1 | 已通过核心回归 | l10n ai_worker.go finishTx 校验 FinishJobTx updated，已取消/失租约丢弃并回滚草稿。 | TestCMS005CanceledRunningJobDropsLateDraft（真实 PG 慢翻译器取消回归 PASS）。 |
| CMS-006 | P1 | 已通过核心回归 | media.go 覆盖前 rename 备份原文件，ReplaceContentMeta 失败时回滚原文件并清理备份。 | TestCMS006MediaReplaceRollbackOnMetaFailure（真实 PG 触发器故障注入 PASS）。 |
| OPS-005 | P1 | 已通过核心回归 | analytics_query.go 与 analytics_path_views.go 将 Flush 移至校验后并用有界 WithoutCancel ctx；analytics_buffer.go 失败回放并重启定时器。 | TestOPS005AnalyticsSummaryCanceledCtxAndInsertFailureReplay（真实 PG PASS）。 |
| OPS-006 | P1 | 已通过核心回归 | mail_marketing_model.go 新增原子 CancelScheduledCampaign，mail_campaign_schedule.go 防止覆盖已领取 sending 状态。 | TestOPS006CancelScheduleDoesNotOverrideClaimedCampaign（真实 PG PASS）。 |
| FW-022 | P1 | 已通过核心回归 | scripts/schema-adopt.sh 统一优先使用 GOWP_DATABASE_* 并透传给 -migrate-only。 | 隔离 PG 实测 GOWP_DATABASE_PORT=59999 覆盖后一致失败。 |
| FW-023 | P1 | 已通过核心回归 | scripts/schema-adopt.sh 新增 sys_role(role_code) 与 sys_casbin_rule(ptype,v0,v1,v2) 必需键核验。 | 隔离 PG 实测清空 sys_casbin_rule 拒绝接入。 |
| FW-024 | P1 | 已通过核心回归 | 修复 scripts/check-permission-gaps.sh A2 盲展开误报与 dev-only 分支过滤，并顺手修复检出的 2 处真实 403 鉴权缺陷（content_router.go:275,285 改 CasbinMiddlewareForPathAs GET；inventory_router.go:160 改 PageAuthzAs /api/inventory/stock/list GET）。 | 隔离 PG release 模式完整实跑 bash scripts/check-permission-gaps.sh：exit=0（1117 路由 / 475 受保护 / 566 策略 / 257 显式鉴权对象，✓ 全部有策略行 ✓ 双向同源）。 |
| ADM-001 | P1 | 已通过核心回归 | datarule.go 增加 rule==nil 检查并在事务内执行 LockByIDsTx + ReplaceByRuleIDTx。 | TestADM001DataRuleSaveMissingRuleNoOrphan（真实 PG PASS）。 |
| ADM-002 | P0 | 已通过核心回归 | role.go 的 RoleCreate/RoleUpdate/PermUpdate 改为 appendPolicyReloadTx + FlushSideEffect，经 admin_side_effect_tasks 持久重放。 | TestADM002PolicyReloadFailureAndReplay + TestADM002RoleAndPermUpdateEnqueueReplayablePolicyReload（真实 PG 注入 casbin=nil 首次失败后重放收敛且二次重放幂等 PASS）。 |
| CMS-007 | P1 | 已通过核心回归 | content_service.go BulkDeleteArticles 事务内拒绝非 EntityTypeArticle 并整体回滚。 | TestCMS007BulkDeleteArticlesRejectsMixedEntityTypeAtomically（真实 PG PASS）。 |
| BUS-007 | P0 | 已通过核心回归 | product_variant_req.go 与 product_variant.go 校验并拒绝空/NaN/Inf/负数价格及非法划线价，保留显式 0。 | TestBUS007BatchPriceRejectsInvalidInputs（7/7 PASS）。 |
| FW-025 | P1 | 已通过核心回归 | cmd/wp/doctor.go 复用 config.LoadBytes，release 下禁用 Redis 亦判 fail，启用时做真实 RESP PING（AUTH/SELECT/+PONG）；cmd/wp/main.go:195-206 与 doctor.go:428-468 已支持无 go.mod 纯发行目录运行（校验内嵌 schema/lang 摘要，其余 wp 子命令仍要求 go.mod），README.md:61 已同步。 | 纯发行目录（/tmp，无 go.mod/源码表目录）实跑 ./wp doctor：1) release+queue=false+redis.enabled=false → exit=1（仅 redis ❌）；2) release+redis 不可达 → exit=1（仅 redis ❌）；3) release+RESP PONG+PG 可达 → exit=0（10 通过，schema/lang 显示内嵌摘要 20a4903ba1f7/acf95465403a）；4) 同目录 ./wp check:module project → exit=1（仍要求 go.mod）。 |
| FW-026 | P1 | 已通过核心回归 | config/snapshot.go 拒绝 YAML 后续文档或语法错误。 | TestLoadBytesRejects PASS。 |
| FW-027 | P1 | 已通过核心回归 | config/snapshot.go 新增 yamlQueueRedisDBSet 区分显式 queue.redis.db: 0。 | TestLoadBytesPreservesExplicitZero PASS。 |
| FW-028 | P2 | 能力边界已收口 | config/snapshot.go 与 pkg/database/database.go 均显式拒绝启用 database.resolver.enabled: true。 | go test ./config/... ./pkg/database/... PASS。 |
| CMS-008 | P0 | 已通过核心回归 | URL 方案与语言清单合并进单一 ProjectService 事务（TransactionScoped + FOR UPDATE），下线激活路径需勾选 confirmRetire；删行移除同事务写入 retire_locales 待办回执（publication_receipt.go:342 改 RFC3339Nano），恢复跳过重新启用或新版本路径。 | TestCMS008*（5/5 真实 PG PASS）；11 个 locale feature 测试与 write/i18n/arch 门禁 PASS；注：public/test/project/unit 受既有 themeTestDB 阻塞。 |
| CMS-009 | P1 | 已通过核心回归 | sysconfig_runtime.go 增加 5 分钟有界 TTL 并保留 InvalidateCountries() 供 OnChanged 即时失效。 | TestCMS009CountriesCacheInvalidation（真实 PG PASS）。 |
| FW-029 | P1 | 已通过核心回归 | cmd/wp/generate.go 放宽合法长模块名，go/parser 探测既有 service 包名并拒绝覆盖。 | TestMakeJobAndEventDetectExistingPackageAndLongName PASS。 |
| FW-030 | P1 | 已通过核心回归 | cmd/make-component/main.go 改为经典全局 function init<Name>(): void；docs/quickstart.md 同步。 | 实测 make-component -interactive -> assetbuild -> Node vm.Script 同形拼装解析通过（无 export），临时组件已清理且 gen-components -check 通过。 |
| FW-031 | P2 | 已通过核心回归 | pkg/view/ui/assets.go 与 pkg/builder/editor/assets.go 改为显式 css/js/gz //go:embed 模式，剔除 22 个 *.test.cjs。 | 两侧 TestAssetsFSExcludesTestFiles PASS。 |

### 远端实机验收记录（`36.138.252.50`，2026-12-21）

- 环境：Debian 6.1 x86_64（12C/23G），使用隔离 Docker `postgres:17.11-alpine`（`127.0.0.1:15432`）与 `redis:7.4.11-alpine`（`127.0.0.1:16379`）；未停止任何原有业务（`safeline-mgt`、`billionmail-core`、`hbbs` 保持运行）。
- 结果（退出码 `0`，测后已清理临时容器与目录）：`go_wp -migrate-only` 建 225 表；`go_wp -init-admin` 幂等通过（`policies_copied=569`）；`FW-028` resolver 拒启（`exit=1`）；`FW-007` 篡改水位拒启（`exit=1`）；`FW-013`/`FW-031` `/livez=200`、`/readyz=200`、`/admin/login=200`（7011B）、`/static/js/ui/theme-boot.js=200`、`*.test.cjs=404`；`backup.sh` → `restore.sh --site`（软链保留且可读）→ `restore.sh --drill`（225 表对上，`exit=0`）。
- 当次演练暴露 `wp doctor` 脱离源码目录报「没有找到 go.mod」；现已在 `cmd/wp/main.go` 与 `cmd/wp/doctor.go` 修复并在本地隔离纯发行目录实测通过。
