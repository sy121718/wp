# 交易产品能力吸收：阶梯价与可选 SKU 套餐

## 层归属

| 区域 | 层 | 本轮职责 |
| --- | --- | --- |
| product dto/contract | DTO/契约 | 稳定选择项身份、选择数量与统一批量报价输入；完整价格/选择/SKU 需求事实 |
| product model / schema | Model | 商品/变体销售规则与阶梯、套装条目读取和语义写入；批量读取与锁，不作计价 |
| product service | Service | 精确整数分阶梯匹配、最少起订量、套装选择资格/总量/加价/子 SKU 需求计算；事务与规则校验 |
| product HTTP / Jet | Controller/View | 绑定规则维护输入、按既有商品更新权限编排；Jet 显示规则、选择字段和错误，不计算价格 |
| cart service / DTO / signed cookie | Service/请求事实 | 同一规格不同选择保持独立购物车行；保存选择身份，统一报价，不存客户端金额或 SKU 需求 |
| order service / model / schema | Service/Model | 建单、管理新增/调整和导入消费统一报价；成交锁内重验；冻结实际价格规则、选择与 SKU 需求 |
| commerce builder / site UI | View/交互 | 展示原生选择与阶梯价事实，提交稳定选项 ID 与数量，实时刷新 HTML 事实，不补算业务 |
| 已有库存/履约/售后契约 | 消费者 | 按冻结父行 SKU 需求 × 套装数量预占、消耗、释放和退货，不读取后来修改的商品配置 |

## 业务不变量

1. 商品域是交易商品价格与 SKU 构成的唯一计算者，批量 `QuotePurchaseLines` / `QuotePurchaseLinesTx` 共用一套实现；order/cart 不各自推算阶梯、加价或套餐需求。
2. 阶梯按该购物车行的数量命中最高已达档位；商品默认规则可被变体完整覆盖。规则以整数分或整数折扣百分比存储，输入十进制金额精确解析；阶梯起点唯一升序、最低数量至少 1、非法/溢出拒绝。
3. 可选套餐选择使用已有 bundle item UUID + 实际变体 UUID + 每套数量；稳定保留未删除条目身份，拒绝重复/缺失/越界/跨工程/下架与不允许变体，不接受客户端加价或子 SKU 数量。
4. 固定套餐价=命中阶梯的父规格价格+已选条目加价；动态折扣套餐价=所选子商品价×每套数量之和按配置折扣后+条目加价。配置的整套最少/最多选择量和单项数量在服务端同时校验。子 SKU 需求汇总在商品域完成，重复 SKU 合并并查溢出。
5. 同一规格不同选择为不同 cart line；选择重排规范化后身份相同。签名 cookie 仍受真实字节上限约束，超限明确失败，不截断或丢选项。
6. 报价与成交前锁内重算必须一致；配置、价格或 SKU 需求在中间变化时返回可定位冲突并整单回滚。所有订单入口按其职责使用报价，不能只修访客 Create。
7. 成交后价格、选择标签/身份/加价、阶梯依据和每套 SKU 构成都冻结在订单行。取消、部分数量售后和退货沿原冻结需求处理，不回读现价/新选项恢复资源。
8. 访客读取和下单验证站点销售范围；跨工程隔离与同工程跨站点分别验收。管理端通过既有商品更新权限维护，公开页面仍是静态产物，实时选择/价格事实走明确访客端点。

## 保留与改变

保留现有商品/变体、固定 SKULines、优惠券/会员/折扣规则、订单事务和库存真源。普通无规则商品按数量1仍返回现有基准价；已成交历史行使用原快照。

改变现有只保存回显的 BundleConfig：条目配置进入实际报价与选择链；cart 不再按 VariantID 单独合并；成交核对改为核对实际报价价格与冻结构成，而非拿基础价拒绝全部阶梯订单。移除交易链上的各处基础价乘数量重复计价。

## 完成验收

| 能力 | 必须具备的消费者与验证 |
| --- | --- |
| 阶梯价/起订量 | 后台维护商品默认及变体覆盖→访客阶梯事实/选择初值→cart 改数量即时重报价→访客/API/后台/导入建单→锁内验证→订单价格依据快照；覆盖档位边界、零价、非法输入、溢出、规则变化冲突与隔离 |
| 选择套餐 | 后台稳定条目/数量/允许变体/加价/整套规则→访客选择表单→同规格不同选择独立行→重新计价→冻结选择与需求→真实库存预占/取消释放/部分数量售后；覆盖缺失/空选择/重复/篡改/重排/重复SKU/库存竞争、配置变更、cookie上限 |

## 基线与执行

相关原文件已按路径保存在 `/tmp/gowp-plugin-evolution-baselines/commerce/` 并记录 SHA-256。先完成模块业务与消费者，再集中补测试与定向真实 PG 验证；不迁移现有业务库、不提交、不建分支或 worktree。

## 当前实现状态与证据（2026-12-27）

| 可验收能力 | 原件规则证据 | 现有消费者与归属 | 状态、完成判据与验证 |
| --- | --- | --- | --- |
| 商品/变体数量阶梯、起订量 | `tier-pricing-table-9.1.0.zip-aceaf3236b0a/`；`woocommerce-product-options-2.4.0-q3zh-qty10-vso-patched-20261110.zip-ccdde3a3bd0b/`，解包根均为 `/tmp/gowp-plugin-research/sources/` | product model存规则，service批量统一报价；原商品后台、购买选项、cart、checkout、API/后台/导入单及改单新行消费 | 已实施。金额基价读取numeric十进制文本精确取分，规则非法/零/溢出区分；默认规则可由变体覆盖，删除规则不要求无关计价字段。`product/service/product_purchase_test.go`及`public/test/order/feature/purchase_rules_bundle_test.go`覆盖档位和4188分交叉定价 |
| 可选 SKU 套餐与需求冻结 | Product Options上述原件；`woocommerce-product-bundles-8.5.9.zip-7de8f8697e63/` | product核验容器/显式组件资格并生成价格与每套需求；cart按规范化选择形成LineID，order冻结选择、实际加价与SKU，inventory/取消/售后按冻结需求处理 | 已实施。2套×每套3件：子阶梯后每套27元，套餐九折、父阶梯八折、每子件加价50分后，总额4188分、预占6件；改运营配置再取消仍释放6件。组件不要求独立Presentation，但须同工程、启用、已上架、容器配置允许且容器在本站可售。后台换品/补发/改单新增行使用正式选择，手工SKU模式有独立权限、原因、操作者与来源审计 |
| 运费和销售事实锁内一致、幂等回执 | WooCommerce的cart/order生命周期；当前项目shipping配置与既有payment幂等机制 | project按工程读新鲜运费设置并区分无配置/读错；order.QuoteCheckout冻结商品、规则、券、会员、币种、运费依据；cart只编排 | 已实施。100→90、90→100、运费涨1分、同价换SKU及策略改变时409且无订单/券/预占副作用；重报后可成交。同request并发恢复同订单，归属核验工程、站点、币种、邮箱、会话/登录用户。`cart_quote_consistency_test.go`；父代理隔离并发验收同请求6次全同单，异请求超限拒绝 |
| 有限库存/未知库存、失效行 | Product Bundles组件库存与原系统inventory预占规则 | inventory交付Known；product按全批共享SKU和父规格限量计算上限；cart交付State/PriceValid/AvailabilityKnown/HasAvailabilityBound/AvailabilityBound | 已实施。未知不伪装为0，有限组件仍挡超量；真实0明确上限0，混合未知仍可交付部分上限。完全失效行仅保留LineID/数量、可删，不泄漏商品信息，不得提交。未跟踪库存遵守已有预占模式，显式允许无预占单时保存failed/待补占且不虚构数量。`cart_purchase_state_test.go`及协议测试覆盖 |
| 商品/客户限用券、自动应用、精确行分摊 | `woocommerce-smart-coupons-9.77.0.zip-72657f4c4f1c/woocommerce-smart-coupons/includes/class-wc-sc-coupons-by-product-quantity.php:474,748`、`class-wc-sc-auto-apply-coupon.php:354,418`、`class-wc-sc-coupons-by-excluded-email.php:162,250` | 复用order券保存/修改/详情、商品选品器、ValidateCoupon、cart预估、QuoteCheckout、CreateOrder和锁内核销；service决定资格/择优，model批量候选和锁，Jet显示 | 已实施闭环部分：商品/规格包含和排除（排除优先）、仅合资格父行金额/件数门槛、精确邮箱名单、已验证注册身份、显式券优先、自动单券择最大优惠/同额ID稳定。自动候选200一批遍历，过滤未启用/窗口外/耗尽券；超过200张不使结算失败。未带商品上下文的有商品条件券不得仅按客户端总额判可用。邮箱不是登录凭证。前端代理已验收创建/编辑/详情及真实选品；`coupon_eligibility_snapshot_test.go`覆盖资格/自动/退款/只读语义 |
| 冻结优惠与改单/退款一致 | Smart Coupons商品限用规则与本系统售后按行实付口径 | order items新增券/会员/规则分项及初始DiscountSnapshot；建单按券合资格行→会员余款→规则真实受益行冻结；售后按冻结LineTotal退款；改单按保留行重算 | 已实施。新增行不自动继承优惠，删除受益行不挪优惠，减量按初始快照累计边界分配尾分，反复减量不丢分，原零元行仍零元。有优惠行增量/改价/改构成或旧快照不足时409。订单头分项、规则明细和行实付对账；券快照仅安全身份/金额/规则指纹，不保存客户邮箱名单，自动券不公开码。`discount_line_test.go`、`order_items_adjust_test.go`及真实PG新增用例覆盖 |
| 分类身份与历史显示快照 | 原product VariantSnapshots和order概览/分类促销的实际消费者 | product报价批量读取分类名称，CategorySnapshot继续冻结名称，PurchaseSnapshot.CategoryIDs保留规则身份；order规则使用ID、历史销量维度使用名称 | 已修复新报价遗漏。品牌继续批量快照名称，标签维度保留既有product契约口径；实际成本在出库时冻结，不引入旧浮点成本端口。`TestProductOverviewAggregatesBySnapshot`、`TestCategoryRuleUsesFrozenIdentityAndPreservesDisplayNamesPG` |

本轮后端定向证据：`/tmp/gowp-commerce-quote-pg.log`（报价漂移）、`/tmp/gowp-commerce-unknown-pg.log`（未知库存）、`/tmp/gowp-commerce-query-cart-fix.log`（目录UNION及cart新契约）、`/tmp/gowp-commerce-coupon-frozen-pg.log`（券资格/退款/自动/冻结改单及原会员/只读用例）、`/tmp/gowp-commerce-freeze-boundaries-unit.log`（零元尾分、连续减量、损坏快照与身份查询错误）、`/tmp/gowp-commerce-order-followup-pg.log`（分类概览、未知规格、真实报价后并发变更钩）、`/tmp/gowp-commerce-category-facts-pg.log`（分类规则身份和名称快照）。使用隔离PostgreSQL夹具；本模块未迁业务库、未提交。父代理负责最后order/cart整包，前端代理负责契约生成/资产/Jet/浏览器验收，不能用本节替代其最终结果。

本轮非浏览器发布夹具在构造前设 `GO_WP_ARTIFACT_ROOT=t.TempDir()`。早期属于本轮的5份产物已按归属移到 `/tmp/gowp-plugin-research/commerce-fixture-artifacts-1798378292/` 留存，不清理历史产物。

## 下一可执行项及边界

本轮保持既有单券核销，不做自动多券叠加。Smart Coupons批量生成/发放尚未实施；应作为下一项复用现有券管理，并具备数量上限、固定前缀/随机码唯一、整批事务、失败回滚、导出和真实授权消费者，不能只加未使用字段。本轮按父代理收口安排不在已验收接口上继续插入半成品批量域。

积分/礼品卡/储值/返佣/订阅仍须按 `commerce.md` 的独立账本、幂等、退款和并发前置完整实施；税区/含税报价、动态配送承诺及插件其他能力也不因当前交易增强而视为完成。没有将未开发项声明为已吸收，也没有把原PHP授权代码搬入Go。

最后定向门禁：`TestDTOFileNamesAreReqOrResp`通过；`TestNoNewRawSQL`的交易两处登记问题已消除，当前整项仍被并发AI模块 `internal/module/ai/model/ai_expert_model.go:40` 阻塞（`/tmp/gowp-commerce-shape-gates.log`），未改其代码或放行白名单。冻结分项尾分按累计边界分配，覆盖三类优惠合计整行零元、3→2→1连续减量、增量/改价拒绝和损坏/溢出快照；最终定向服务单测通过。

## COM-03 / COM-04 第二轮已接入（2026-12-27）

| 能力 | 来源与落点 | 已完成链路与验收 |
| --- | --- | --- |
| 工程/站点税区与冻结税额 | WooCommerce本机副本 `wp_ipi_shop/test/wp-content/plugins/woocommerce/includes/class-wc-tax.php:62,128,238` 的含税/未税与区域匹配语义；order自有税表/model/service，不搬PHP实现、不附法定税率 | 后台真实站点选择与规则新建/编辑/删除→国家/省份最精确匹配、本站优先→商品折后按行精确半分向上→含税抽税或未税另加→运费可选计税→统一CheckoutQuote及报价令牌→锁内复核配置→订单/行税快照→支付→沿原行分批退款及冻结税冲回账→订单详情显示已冲回税额。默认无税；省份支持代码和完整名称。`NetSubtotal`唯一交付折后商品未税净额，积分/返佣不再从总额重复减税。只支持标准单一非复合税率；复合税、多税类和邮编税区明确422拒绝，已应用税规则订单普通改单/换品明确409拒绝，保留正式售后路径 |
| 区域限用券与受控批量发券 | Smart Coupons归档 `woocommerce-smart-coupons-9.77.0.zip-72657f4c4f1c/woocommerce-smart-coupons/includes/class-wc-sc-coupons-by-location.php` 和 `class-wc-sc-coupon-process.php` | 国家/省份包含与排除（排除优先），收货地址进入cart预估/CheckoutQuote/锁内核销。复用现有券模板，批量生成1–200张独立单次券，保留全部商品/区域/客户限制，可按接收邮箱收窄、不开自动应用、不外发；批次UUID及规范化输入指纹幂等，同号异参拒绝，任一失败整批回滚。并发只发一批；模板删除后仍恢复历史批次回执。后台分页、明细、下一批入口和CSV导出均有真实权限（4100–4105）；现有券详情可直接以该券作为模板 |
| 认证身份与权益事实协作 | 与loyalty/affiliate/subscription/funnel实现协作，order仍是交易事实唯一写入者 | 创建/支付/取消/退款入账事务内冻结、更新权益事实；真实`AuthenticatedUserID`与后台指定客户/按邮箱关联的UserID分开。个人券只认可信认证身份和本站。含税净额、已入账退款随事实交付；外层事务的建单、取消与退款通知提交后执行，回滚不提前外发 |

定向验收已实际通过：`/tmp/gowp-round2-commerce/tax-unit.log`；`feature-final.log`（含税/未税、券、运费、税后分批退款、真实站点发布隔离、批次并发/区域/导出/删除模板重放、空工程HTML入口）；`browser-final.log`（真实Chrome税区保存/回读、批次明细与CSV下载）；`growth-final.log`（持久回归 `public/test/cart/feature/cart_growth_test.go`，真实购物车→税/支付/退款/积分兑换/订阅并发续期/加购及购后另单/返佣结算与退款）。截图保存在本轮 `round2/commerce-tax-rules.png` 与 `commerce-coupon-batch.png`。所有DB为隔离夹具，无真实商户调用和外发；支付原有夹具也已改为真实project服务，定向编译通过。

本轮DTO命名、服务事务边界、组合根依赖和下游契约字段数量门禁通过；全局Raw SQL门禁仍报告并发AI域两文件（`ai_expert_model.go`、`ai_operation_model.go`），交易域未新增裸SQL或放行白名单。统一生成物/资产由前端代理收口，最终模块整包由父代理执行。此前“批量发券尚未实施”的上一轮状态已由本节COM-04取代；税复杂模式等明确不支持项不冒充已完成。

集中验收后续修复：BUS003销售夹具改走正式SKU/默认规格/上架/站点投放与发布；BUS004/005改用本模块CreateTx并补无税净额，模型tax_snapshot与schema的{}默认对齐，三项BUS定向均通过。导入独立draft在提交事务内补统一计税，新增无税与配置税PG；券注册/自动应用复选框使用实例唯一id及对应label。RefundNoReturn与冻结PostAdjustment退款两入口补税冲回/权益事实钩，非退款调整不受影响，151单水位及含税两入口累计冲税回归通过。

构建器电商消费者已按当前HTML片段协议同步：购物车/数量/购买选项读取保留语言、session独立；远程可写片段使用真实data-write-host与状态区，不虚报静态产物中不存在的写表单；加购按作者设置隐藏数量控件时仍提交服务端起订量。新版结算控件字段回归真实执行核价、支付选择及二次核价，包含quoteToken；读取与资源断言由实际消费者验证。checkout CSS复用统一令牌兜底，公开商品绑定仅要求其实际消费的目录规格读口。对应定向证据见 `/tmp/gowp-round2-commerce/{bus345,coupon-labels,import-unit,import-tax-pg,builder-domain,builder-crosscheck,benefit-revision,refund-entry-pg}.log`。共享账号/资产组装与移动底栏仍由其他代理集中验收，本域未恢复退役JSON购物车画行或放宽门禁。
