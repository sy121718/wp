# 电商插件解析与 go_wp 落地

本报告基于本地插件源码静态阅读和当前 go_wp 调用链，不执行插件，不导入备份业务 SQL。完整文件覆盖与版本信息见同目录 inventory.md / inventory.json。

## 本轮层归属与行为

| 改动 | 层归属 | 职责 |
| --- | --- | --- |
| `internal/module/order/service/discount_rule_eval.go` | Service | 在已有折扣规则引擎中按命中商品的实际数量选择赠品、计算整数分折扣；保持同一计算供报价和建单使用 |
| `internal/module/order/service/discount_bogo_test.go` | 模块单测 | 验证多 SKU、同价、多轮、范围、叠加、上限和金额守恒 |
| `public/test/order/feature/discount_bogo_test.go` | 链路测试 | 真实 schema、保存规则、报价、建单及读取持久化折扣明细之间的等式 |
| 本文 | 研究文档 | 插件事实、系统覆盖、明确待实施项与验收证据 |

保留：后台现有 `bogo` 动作、买件数/赠件数/赠品折扣百分比输入，按每组 `buy_qty + get_qty` 计算赠品数量，商品/分类/SKU 范围、生效时间、规则优先级、叠加与停止规则。仍由服务重新计价，不信任客户端金额。

改变：取消“用最低价单行的价格近似全部赠品并截断到该行余额”的算法。赠品数量跨命中行按单价由低到高消耗，单行赠品数量不超过该行实际数量；金额按该行剩余应付比例计算并向下取整，不使用浮点数，不超过行余额。

依据：`woo-discount-rules-pro-2.6.16.zip` 中 `App/Rules/Cheapest.php` 的 `getCheapestItemsFromCart`（218–289 行）逐行扣减 `discount_quantity`、记录 `cart_item_quantity_to_apply`；`App/Rules/CheapestCommon.php`（278–292 行）按该数量计算对应行折扣。借鉴业务行为，未复制 PHP 实现。

当前消费者：`QuoteDiscountRules` → `evaluateDiscountRules` → `EvaluateDiscountRules`；`CreateOrder` → 同一评估入口 → 订单总额与 `orders.discount_details`。后台已有折扣规则页及买赠参数表单，本次无需新增页面、端点、表或迁移现有业务库。

验证计划：先以旧实现运行新回归确认混合行少折，再修改实现；定向运行规则单测与真实 PG 报价/建单用例。保留原文件到 `/tmp/gowp-plugin-research/commerce-baseline/discount_rule_eval.go`，便于区别已有工作区改动。

## 插件对照（以实际代码消费者为准）

五个金融/物流原件已逐文件与本机副本校验一致：Gift Cards 185、Points 162、Memberships 667、Bundles 8.5.9 182、Shipment Tracking 274 个文件。此处是业务语义对照；全文件扫描属于 inventory 清单，不能等同于逐行人工审计。相同插件不同版本分别进入 inventory，下表按业务族归并，版本差异另述。

| 插件/资料 | 源码证据（归档内路径） | 可借鉴的业务行为 | go_wp 当前覆盖及结论 |
| --- | --- | --- | --- |
| Woo Discount Rules Pro 2.6.16 | `App/Rules/Cheapest.php:218`、`CheapestCommon.php:278`；`App/Conditions/ShippingCountry.php:25`、`ShippingState.php:25` | 买赠按实际商品件数跨行选择；配送条件使用本次收货地址；规则优先级和叠加 | 已有条件/动作引擎、后台维护、购物车报价与建单；本轮补齐跨行买赠和地区报价链路。城市/邮编、重量、标签组合等高级条件尚未全部提供 |
| Tier Pricing Table 9.1.0 | `src/PriceManager.php:56`、`PricingRule.php:73`、`Addons/RoleBasedPricing/`、`Addons/UserBasedPricing/` | 按购买数量命中最高已达档位，支持固定单价/百分比；客户/角色覆盖；最少起订量 | `product_pricing.go` 是批量修改持久价格，不能当作运行时数量阶梯价。order 的 `min_items + set_price` 仅能表达部分促销，尚缺商品档位事实、统一阶梯报价契约与前台价格表；待实施 |
| Product Options 2.4.0 qty10 / qty9 | `src/Choice_Stock_Sync.php`（qty10 中 `validate_group_total_qty:666`、`capture_bundle_choices:1019`、`requirements_for_order_item:1140`）；`src/Handlers/Add_To_Cart.php`、`src/Rest/Routes/Group.php` | 套餐选满指定数量、选择项到 SKU 需求量、订单选项快照、扣减与恢复、缺失选项服务端拒绝 | go_wp 固定变体 SKU 构成已用于建单预占；后台 BundleConfig 的 `pricing/discount_pct/min_total_qty/max_total_qty` 目前仅保存和回显，未进入购物车/建单消费链。可选口味套餐尚待完整实现，不能视作已有 |
| Product Options 定制说明与两份套餐 SQL | `woocommerce-product-options-VCA定制说明.md`；`...bundle-config-20260914.sql`、`...20260918.sql` | 外部 SKU 与站内实体稳定映射；容器价格与子 SKU 数量分开；无选项、空值、SKU 变更、取消恢复等回归样例 | 说明反映原站历史口径；SQL 含原站 ID/产品配置，不能直接导入 go_wp。应设计按 SKU 解析、归属验证、预览冲突、同事务写入的专用导入流程；本轮未导入任何业务数据 |
| WooCommerce Subscriptions 9.0.0 | `includes/core/class-wc-subscriptions-renewal-order.php`；`includes/payment-retry/class-wcs-retry-manager.php:231`、`class-wcs-retry-rules.php:25` | 周期合约与每期订单分开；持久重试规则与尝试、暂停/取消、续费通知 | 现有订单/支付是单次交易，会员有效期不等于订阅扣款；尚缺订阅合约、周期账单、授权扣款、去重和恢复。应建立独立 subscription 域后经 contract 接 order/payment；待实施 |
| AffiliateWP 2.27.3 | `includes/class-tracking.php:343`、`class-referrals-db.php:119`、`class-payouts-db.php:123`、`integrations/class-woocommerce.php:966,1399,1446` | 访客归因→待结佣金→订单完成确认→退款/取消撤销→批量结算 | go_wp 有订单 Attribution 和访问统计，尚无推广者、佣金账本或结算；不得把 UTM 归因直接当成返佣。新 affiliate 域需以订单生效/退款事件对账，资金流水与幂等后再开放结算；待实施 |
| Smart Coupons 9.77.0 | `includes/class-wc-sc-coupon-process.php`、`class-wc-sc-coupon-refund-process.php`、`class-wc-sc-store-credit-balance.php:130`、`class-wc-sc-coupons-by-location.php:526`、`class-wc-sc-auto-apply-coupon.php` | 储值券余额、购买赠券、收件人约束、自动应用、地点/商品/角色等资格、导入和到期提醒 | go_wp `coupons` 仅折扣类型/面额、最低小计、总次数/每用户次数、起止时间；已有核销行锁/流水及批量启停删除。没有储值余额账本、收件人资格、购后发券或批量生成导入；待实施。不能把一次性折扣券作为可多次扣减的资金余额 |

下表中的“辅助副本”来自 `/home/sky/project/php/wp_ipi_shop/test/wp-content/plugins/`。已读取插件头并记录关键源码 SHA-256；除另有说明，头版本与归档文件名对应，但尚不宣称与指定归档字节相同。辅助静态阅读共 10 个插件、6,975 个文本文件；计数和关键文件摘要见 [commerce-local-evidence.json](commerce-local-evidence.json)。这补足业务语义研究，原件解析覆盖仍以 inventory 为准。

| 插件/资料 | 辅助源码证据与版本 | 可借鉴的业务行为 | go_wp 当前覆盖及结论 |
| --- | --- | --- | --- |
| WooCommerce 核心 11.0.1 | `woocommerce/woocommerce.php` 头版本；`includes/class-wc-cart.php`、`class-wc-order.php`、`class-wc-tax.php` | 商品、购物车、订单、地址、税、支付、退款及状态生命周期的职责分离 | 已有 product/cart/order/payment/inventory/fx/会员等独立域。当前订单建单 `TaxTotal: 0`，未见完整税区/含税报价链，不能称核心所有能力均已迁入。原 PHP 钩子和订单存储结构不迁入 |
| Gift Cards 2.7.4 | `includes/class-wc-gc-gift-card.php:226,246,314,360`；`includes/db/class-wc-gc-activity-db.php` | 发行额/余额/处理中余额、收件人、领取、消费、退款、到期与活动流水 | 未见礼品卡独立实体与活动账本。待实施 giftcard 域，交 order/payment 明确占用/核销/释放/退款窄口；发送日期和提醒交 mail；不用普通 coupons 计次字段代替余额 |
| Points and Rewards 1.18.21 | `includes/class-wc-points-rewards-manager.php:154,239,458,485`、`class-wc-points-rewards-order.php:77,214,307,367`、`class-wc-points-rewards-points-log.php:43` | 积分赚取与抵扣比例分开；订单获赠、兑换扣减、取消和部分退款冲正；积分流水 | 当前会员等级消费额不是积分余额，尚无积分账本。待实施 loyalty 域，通过 order 生效/退款事实记账；cart 只能请求报价，最终订单提交重新校验并占用 |
| Memberships 1.29.1 | `src/class-wc-memberships-rules.php:216`（内容限制/商品限制/购买折扣）、`class-wc-memberships-membership-plan.php:929`、`class-wc-memberships-user-membership.php` | 会员计划与用户会员分开；时长、商品/内容资格、购买获得权益、分阶段开放 | 当前 membership 已有人工/自动等级、消费额/订单数和滚动窗口、有效期、降级策略、折扣与免邮，order/cart 有实际消费者；未见与原插件等价的内容分阶段访问和购特定商品授予计划。内容访问需发布守卫 contract，不能把私有内容直接编入公开静态产物 |
| Product Bundles 8.5.9 与 8.5.17（`.zip.tar` 内包） | `includes/class-wc-pb-stock-manager.php:54,205`、`class-wc-product-bundle.php:556,696,2266,2277`、`class-wc-pb-cart.php` | 套装子项上下限/可选项、组合可用量、重复子 SKU 汇总、套装价格与单独定价 | go_wp 固定 SKULines 已进入库存真源和订单快照；可选子项与后台 BundleConfig 仍需接完整链路，见 P1。已核实 `.zip.tar` 内头版本为 **8.5.17**，并非 8.5.9 的同一构建；两包共有文件中149项变化，不能因未带版本文件名而丢弃 |
| Advanced Shipment Tracking 4.0.4 | `includes/api/class-wc-advanced-shipment-tracking-rest-api-controller.php:64,238`、`class-wc-advanced-shipment-tracking-admin.php:108` | 承运商/运单号、多个 tracking item、CSV 导入、部分发货与通知 | order 已有承运商和运单/发货明细，inventory 出库驱动履约。未找到运单 CSV 导入和外部轨迹同步链；可复用 order/inventory 事实，外部适配交 shipping 域，不能靠把订单直接改成 completed 代替真实履约 |
| IPI YunExpress 1.1.0 | 原件 5 文件已完整读取且与本机副本逐个摘要一致；`includes/class-yp-api.php` 的 `quote/collapse_quotes/create_order/get_order_info/get_label/cancel_order`；`class-yp-shipping-method.php:154,205,349` | 报价中运输费与挂号费合并；普通货/带电渠道、重量尺寸单位、汇率；下单与面单/撤单 | 当前 cart 是工程基础运费/免邮门槛和会员免邮，未见 YunExpress 供应商接线。待实施 shipping 报价/运单适配；实时供应商调用失败、未知下单结果和撤单需可追踪，不将无报价解释为零运费 |
| CartaDiCreditoPay / Wintopay 3.4.1、3.4.11、Google/Apple 4.5.2 与 PDF | 三个提供的 ZIP 均已完整读取：3.4.1/3.4.11/4.5.2 各 59/64/28 文件；`wintopay-payments.php`、`wc-wintopay-functions.php`、Google/Apple 的 `wintopay-ga-payments.php`；安装 PDF 已用 `pdftotext -layout` 读取正文（8页） | 付款发起、嵌入收银台令牌、支付回调、浏览器返回分开；订单与交易绑定 | go_wp 已注册 Wintopay 重定向及卡支付驱动，有接口签名/金额校验用例；当前驱动 `Query`、`Refund` 返回 unsupported，`SupportsRefund=false`。3.4.11 新增远程订阅 ID 与取消/扣款失败通知；4.5.2 为独立 Google/Apple 网关与支付令牌。go_wp 尚未接这两类订阅与钱包能力，未宣称真实商户端到端联调 |
| Cart Abandonment Recovery（旧包与 official 2.2.2） | 旧归档与辅助副本头版本 **1.2.19**（旧归档全部 62 个文件 SHA-256 比对一致）：`modules/cart-abandonment/classes/class-cartflows-ca-tracking.php`、`class-cartflows-ca-email-schedule.php:387,464`、`classes/class-cartflows-ca-settings.php` | 弃购快照、时间阈值、跟进邮件序列、召回券、恢复事件、管理员日报与隐私清理 | 当前 cart 已有站点快照、弃购/挽回状态、召回券、邮件、冷却、日志与自动任务，不能重复建第二套。多封序列、UTM恢复归因、隐私清理与事件外推尚需补足；已回读 official 2.2.2：`email-schedule.php:579` 在退订/已完成状态不再排期、按模板去重并发出排期事件，`:759` 检查缺货商品；旧包同源逻辑与新增行为分开记录 |
| CartFlows 外包（免费版 2.2.4 + Pro 2.2.3） | 外层只有两个内 ZIP；Pro 的 `modules/checkout/classes/class-cartflows-pro-order-bump-rules.php:51,86`、`class-cartflows-pro-checkout-rules.php:207`、`class-cartflows-pro-order-bump-product.php:848,1085`、`modules/ab-test/classes/class-cartflows-pro-ab-test-factory.php:338` | 条件加购项、购后 upsell/downsell、按订单事实选择后续步骤、流量分配与胜出版本 | 现有构建器可组合商品/结算组件，order 折扣引擎只负责优惠，尚无活动步骤/offer资格/订单支付后接受动作/A-B归因实体。待实施活动与实验能力；Jet 决定入口，服务重验资格，已支付订单不能因界面选项静默追加扣款 |

`setup-bundle-group.php` / 示例 JSON 是按容器与口味 SKU 重建选项组、生成固定数量选择槽并合并组规则的运维脚本，已静态读到业务步骤；不在 go_wp 执行。其输入形状可作未来 P1 导入预览的样本，归属校验和事务按本系统重新实现。

IPI Driver 辅助副本头版本 0.1.0，实际目录是 devices/protocols/console 与设备控制应用，属于产品外设能力，已转总清单/前端专项，未误归为物流驱动。



## 第二项落地：收货区域促销与免邮门槛口径

| 改动 | 层归属 | 职责 |
| --- | --- | --- |
| `order/dto/discount_rule_resp.go` | DTO / contract 别名 | 报价请求携带已有 `OrderAddress` 事实 |
| `order/service/discount_rule.go` | Service | 以报价请求的收货地址评估现有国家/省份条件 |
| `cart/service/cart_checkout.go` | Service | 用实际结算地址报价，再按折后小计判断免邮；报价读取失败停止建单 |
| 模块单测与 order feature | 测试 | 核对地址透传、读取失败无建单及国家/省份规则报价与落单等式 |

依据：Discount Rules Pro 的 shipping 条件与 Smart Coupons 的收货区域限制均按本次结算的配送地址评估。go_wp 已支持 `shipping_country` / `shipping_province` 条件，但报价请求遗漏地址，导致规则在报价和建单之间口径不一。保留现有管理入口、地区规则和免邮阈值语义，补齐事实传递并让读取失败显式返回。当前无收货地址的购物车概览继续按未知地址报价；最终结算具备完整地址，必须重新校验。

## 本轮验证记录

- 新买赠回归先在原实现稳定失败：最低价行件数不足、同价跨行多轮、赠品百分比、前序折扣、大整数金额五类反例；修复后定向通过。
- `go test ./internal/module/order/service ./internal/module/cart/service -count=1`：两个 service 包完整通过（仅本轮收尾各执行一次）。
- `go test ./public/test/order/feature -run 'TestBogoQuoteEqualsPersistedOrderAcrossProducts|TestShippingRegionDiscountQuoteEqualsOrder' -count=1 -v`：真实 PostgreSQL 两个用例通过，地区用例 CN/US 子例均通过；未跳过。以隔离模板库克隆建测试库，未迁移现有业务库。
- 首次 feature 验证曾被工作区并发修改中的 membership 词库排序/scope 阻塞；仅排序的临时 Go overlay 确认嵌入覆盖有效，但仍因 scope 失败。没有更改词库或绕过校验。后续原工作区词库被其他任务修复，以上最终成功命令完全不使用 overlay。
- 原有行级总折扣分摊方式保持；新增买赠测试验证评估行数量和金额，PG 验证报价、订单头、规则明细及订单行金额守恒。未宣称新增独立“赠品行”或赠品专用退款协议。

相关定向架构门禁：`go test ./public/test/architecture -run '^(TestNoCrossModuleServiceModelImport|TestDTOFileNamesAreReqOrResp|TestNoHTMLLiteralsInBackend)$' -count=1` 通过。

## 后续迁入优先级与完成条件

| 优先级 | 能力 | 归属与真实消费者 | 完成条件 |
| --- | --- | --- | --- |
| P1 | 可选 SKU 套餐/口味数量绑定 | product 维护选择规则与可售事实；cart 存提交选择；order 再校验并落订单选择/价格/SKU 需求快照；inventory 按订单归属预占与释放；Jet 输出选择表单 | 缺失/空值/非法选项/少选/超选均拒绝；父套餐数量乘子正确；跨工程与同工程跨站点范围正确；提交前后改 SKU/删品能定位冲突；并发预占、取消释放与退款不重复 |
| P1 | 商品数量阶梯价与起订量 | product 维护档位；统一业务报价契约同时供商品页、cart、order 使用；Jet 呈现档位表 | 边界件数、固定/百分比、档位冲突和币种舍入明确；前台预估与订单快照一致；不能只加价格表界面 |
| P1 | 条件优惠券、批量发券与个人券资格 | order 持有券规则和核销；cart/checkout 交客户与商品事实；mail 负责发送 | 按稳定身份限制受益人；券码冲突整批回滚；核销并发上限及取消/退款处理一致；不依赖浏览器隐藏券码 |
| P1 | 运单轨迹同步与失败恢复 | 独立 shipping 集成域拥有外部承运协议及轨迹，order/inventory 通过 contract 交履约事实 | 外部请求身份、重试和未知结果对账持久化；多包裹和部分发货正确；Webhook 重放不重复生效；需要实际测试账号才能完成供应商联调 |
| P2 | 积分/礼品卡/储值 | 按资金或权益语义独立建账；order/payment 通过窄 contract 使用与冲正 | 余额=生效流水净额；处理中额度占用；退款依据、币种、到期规则、并发和幂等一并完成；不能仅新增余额列或折扣类型 |
| P2 | 订阅和推广返佣 | 独立 subscription / affiliate 域，向 order/payment/mail/analytics 单向接契约 | 合约/期次/佣金与付款/退款分别落库；周期任务重放、支付未知结果、已结算后退款及人工核对入口齐备 |

原插件中的展示、后端取词、钩子链、PHP 数据序列化、缓存失效方式不作为 go_wp 的架构目标；按 AGENTS.md 在 service 交完整业务事实、在 Jet 交互，复用既有静态发布与实时交易边界。Product Options 定制包中的总量方法本身对无 POST、无匹配项等情况有提前返回，未来迁入应以完整调用链上的拒绝行为编写回归，不能只照搬该方法。

## 支付与物流原件的补充核实

- 三份支付 ZIP 与 YunExpress ZIP 均已完整读取、逐文件计算摘要和静态展开；原件摘要、扫描文件数及与本机副本差异已追加至 `commerce-local-evidence.json` 的 `provided_archive_supplements`。
- CartaDiCreditoPay 3.4.1 全部 59 文件与本机副本一致；3.4.11 与其同路径比较，17 文件有变化、5 文件新增，包括订阅远程 ID/取消及失败通知、请求模型与设置、埋点/更新文件。仅迁入业务需求，不搬其 WordPress 更新机制或跟踪脚本。
- Google/Apple 4.5.2 是另一插件根，28 文件，含独立 `GaLocalGateway`、回调/浏览器返回模型和浏览器支付令牌；不把它当成旧卡支付驱动的改版本号即可支持。
- YunExpress 1.1.0 全部 5 文件与本机副本一致，报价合并与创建/查询/面单/取消接口确已在所提供原件中出现。尚未向供应商发任何请求。

CartFlows 活动/实验能力的后续落点：活动域维护步骤、offer 引用、条件组和实验版本；product 交报价与可售事实，cart/order 接收顾客显式选择并重新计价，payment 只处理已建立的可信支付/补款请求，analytics 记录曝光、接受与交易结果。构建器发布各版本不可变页面，访问分配不回到控制面动态渲染。验收需要稳定分组、禁用/胜出版本处理、跨步骤归因、防重复接受、拒绝与网络失败无多扣款、退款回流，以及未接受 offer 不改订单。此项待实施，优先级在 P1 基础交易能力之后、返佣与订阅之前按运营收益安排。


Product Options qty9→qty10 已直接读取提供的 qty9 原件中的四个关键文件比对：`Util/Cart.php` 与 `Handlers/Add_To_Cart.php` 相同；插件头与 `Choice_Stock_Sync.php` 改变。实际业务差异是 `is_bundle_container` 增加从 `wp_wpo_groups.products` 回读容器关联的兜底，防止旧客户端保存总量规则后丢失 products 造成选择口味不再捕获。此差异佐证 P1 设计应让容器—规则关联只有一处权威存储，订单选择必须显式快照，不在两个配置副本间猜测。这里只比对这四份关键文件，不把它表述成两包全部源码相同。


Wintopay 安装 PDF 是 WordPress 安装与商户配置说明，正文涉及 API/卡支付/本地支付配置及回调、公钥设置，未给出可替代服务端协议契约的完整测试向量。本轮已读取 8 页文档正文并记录摘要；没有使用其中截图中的商户配置、没有连接商户后台。go_wp 继续通过现有通道设置和 outbound 驱动接线，安装截图与 WordPress 菜单不迁入。
