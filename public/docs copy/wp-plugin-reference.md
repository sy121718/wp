# WordPress / WooCommerce 电商插件产品解析（go_wp 借鉴清单）

> 本文保留此前一轮研究与交付记录，不代表当前完整功能状态。本次全部资料的覆盖清单、源码证据与迁入验证见 [插件全量解析](plugin-research/README.md)。

来源：本机 WordPress 站点 `/home/sky/project/php/wp_ipi_shop`（WooCommerce + Woodmart）与
`/home/sky/115open/资料备份/wp插件/插件/` 下的插件包（解压到 `/tmp/wpplugins` 阅读源码）。

本文件只记录**产品模型**（设置项、数据模型、页面结构），不搬代码。

## 1. 通用设置页形态（WooCommerce Settings）

- 顶部一级 **tab 分组**（常规 / 产品 / 税 / 配送 / 付款 / 帐户和隐私 / 电子邮件 / 集成 / 站点可见性 / 销售点 / 礼品卡 / 云途物流 / 智能优惠券 / 高级），每个 tab 内再分 `h2` 小节。
- 每个字段 = 标签 + 控件 + 一段 `description`（解释它影响什么），部分字段带示例/默认值。
- 每个 tab 末尾统一「保存更改」；设置按 tab 归属，不混在一个长表单里。
- 借鉴结论：go_wp 的「xx 设置」页改为 **顶部 tab 分组 + 分节 + 字段说明 + 底部保存**，与已确认的方向一致。

## 2. Cart Abandonment Recovery（弃购挽回）

设置项（`classes/class-cartflows-ca-settings.php`）：

| 设置 | 含义 |
| --- | --- |
| Enable Tracking | 是否开始记录购物车 |
| Cart abandoned cut-off time | 加购后 N 分钟未下单即判弃购（分钟） |
| Disable Tracking For | 忽略的角色/用户（登录用户不追踪） |
| Exclude email sending For | 这些订单状态下不再发挽回信，直接标记 recovered |
| Notify recovery to admin | 挽回成功通知管理员 |
| UTM parameters | 挽回链接附加 UTM |
| Delete Coupons Automatically / Manually | 自动/手动删过期券 |
| From Name / From Address / Reply To | 发件身份 |
| Send recovery report emails / Email address | 日报邮件 |
| Enable Webhook / Webhook URL | 弃购事件外推 |
| Create Coupon Code / Discount Type / Coupon Amount / Coupon Expires After | 自动生成召回优惠券 |
| Enable GDPR Integration / GDPR Message / Delete Plugin Data | 隐私与卸载清理 |

数据模型：`cart_abandonment`（购物车快照）、`email_templates`（多封跟进邮件模板）、`email_history`（发送历史）。
页面结构：Dashboard（弃购/挽回转化漏斗）→ Abandoned & Recovered 列表（可筛选时间、状态）→
Follow-up emails（序列模板，3 封递进）→ Settings。

go_wp 借鉴：gift_cart 目前只有 cookie 态，无持久化；需要新增购物车快照与状态流转
（active / abandoned / recovered / completed）+ 判定时长设置 + 后台列表 + 挽回动作（邮件模板 / 优惠券）。

## 3. Order 客户轨迹（WooCommerce 订单页）

- 订单详情有**状态时间线 + 订单备注**（内部备注 / 给客户备注分开），可追加。
- 订单关联客户（`wc_customer_lookup`）：该客户历史订单、总消费、地址、最近下单。
- 发货信息与 tracking 记录挂在订单上（Advanced Shipment Tracking 插件：承运商、追踪号、批量导入、发货邮件）。
- 借鉴：go_wp 订单已有状态日志（`order_logs` / `VisitorOrderLogResp`），但管理端没有「客户轨迹」视图；
  应把 浏览 → 加购 → 下单 → 支付 → 发货 → 售后 串成时间线，并在订单页/客户页展示。

## 4. Product 浏览与统计

- WooCommerce Analytics 提供 Orders / Products / Variations / Categories / Coupons / Revenue / Taxes / Stock 等报表
  （`src/Admin/API/Reports/`），其中产品报表是销售口径，没有「浏览量」列。
- 核实：WooCommerce 核心 `wc_track_product_view()`（`includes/wc-product-functions.php:956`）只把最近浏览的
  最多 15 个商品写进 cookie `woocommerce_recently_viewed`，供「最近浏览的商品」小部件使用——**不是统计**。
  「商品能看浏览量」来自统计类插件或自建埋点。
- go_wp 只有 `page_views`（按 path 的访问），没有按商品的浏览聚合与转化；
  可新增 `product_views`（product_id、visitor_hash、session_id、viewed_at）并在商品列表/详情显示浏览量，
  在 analytics 出「浏览 → 加购 → 下单」转化。

## 5. 其它插件可吸收的能力

| 插件 | 产品能力 | go_wp 现状 |
| --- | --- | --- |
| WooCommerce Smart Coupons | store credit、自动发券、批量生成、BOGO | 有 coupon，无 store credit |
| WooCommerce Points and Rewards | 积分获取/兑换比例、最低/最高抵扣、积分过期 | 无 |
| WooCommerce Memberships | 会员计划、内容访问限制、时长 | membership 模块简化版 |
| WooCommerce Gift Cards | 礼品卡余额、活动日志、收件人、过期提醒 | 无 |
| Advanced Shipment Tracking | 承运商字典、追踪号、批量导入、发货邮件 | 有 order_carriers，无 tracking 明细 |
| Tier Pricing Table | 数量阶梯价 | 需确认 product 定价是否已含 |
| Discount Rules Pro | 条件 + 动作的折扣规则引擎 | 优惠码列表，无条件规则引擎 |
| Product Bundles | 套装子项与 lookup | 已有套装布局设置 |
| Product Options 2 | 商品自定义选项（字段 + 加价） | 无 |
| WooCommerce Subscriptions | 订阅周期、续费重试、健康检查 | 无 |

## 6. 落地进度（截至本轮）

- 已落地：设置页 tab 化（订单/商品/库存/采购/系统/文章；汇率补说明）；修 `order_no_prefix` 未消费；订单客户历史订单 + 访客轨迹（attribution trail）；商品列表浏览量（analytics `PathViews`）；购物车弃购全链（快照/判定/列表/设置/召回券/挽回邮件/模板可选/24h 冷却/状态计数/recovered_at）；订单通知「状态→模板」后台可配（默认绑已有模板）与各状态自动发送（含退款）。
- 已核实：库存 13 项、采购 7 项、商品 7 项设置均有业务消费点。
- 未做：站点设置/主题设置/支付设置的 tab 重组；浏览→加购→下单转化率报表；部分发货通知细分；Webhook 外推、管理员通知、GDPR 清理。

## 7. 落地顺序

1. 设置页统一改造（顶部 tab 分组 + 分节 + 字段说明 + 底部保存），全部模块设置页一次到位。
2. 修掉「设置保存了但业务没消费」的项（如 `order_settings.order_no_prefix` 未被 `newOrderNo` 使用）。
3. 订单客户轨迹（行为时间线 + 客户历史）。
4. 商品浏览统计（product_views + 商品列表/详情展示 + analytics 转化）。
5. 购物车弃购（持久化快照 + 判定 + 后台列表 + 挽回动作/设置）。
