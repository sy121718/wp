# 折扣规则引擎（discount rules）设计

对标：`woo-discount-rules-pro`（条件 + 动作，配置化规则）；go_wp 现有 `coupons` 只有
`discount_type / discount_value / min_subtotal / max_uses / per_user_limit / starts_at / ends_at / status`，
没有条件树、没有商品/用户/首单范围、没有 BOGO/免运费。

## 目标（一次做全的三期范围）

### 数据模型（每工程独立，RLS）

- `discount_rules`：`id`、`project_id`、`name`、`status`(0/1)、`priority`、`stackable`、`stop_further`、
  `starts_at`、`ends_at`、`create_time`、`update_time`
- `discount_rule_conditions`：`id`、`rule_id`、`kind`、`operator`、`values jsonb`（字符串数组）
- `discount_rule_actions`：`id`、`rule_id`、`kind`、`value`（percent / fixed 金额，分）、`params jsonb`
  （bogo 的 buy/get 数量与商品范围、free_shipping 等）

### 条件 kind（一期 → 二期）

| 期 | kind | 说明 |
| --- | --- | --- |
| 1 | `products` / `categories` / `skus` | 指定商品 / 分类 / SKU 命中 |
| 1 | `user_roles` / `logged_in` | 用户角色 / 是否登录 |
| 1 | `first_order` | 首单（该客户已付/已完成订单数 = 0） |
| 1 | `min_spent` / `min_orders` | 累计消费 / 历史订单数阈值 |
| 1 | `min_subtotal` / `min_items` | 订单小计 / 件数阈值 |
| 1 | `date_range` / `weekday` / `time_range` | 时间窗 |
| 2 | `product_attributes` / `product_tags` / `product_onsale` | 属性 / 标签 / 在售 |
| 2 | `billing_city` / `shipping_country` / `shipping_state` / `shipping_zip` | 地址 |
| 2 | `payment_method` / `cart_coupon` | 支付方式 / 已用券 |

### 动作 kind

| 期 | kind | 说明 |
| --- | --- | --- |
| 1 | `percent` / `fixed` | 整单或命中商品按比例 / 固定额减免 |
| 2 | `bogo` / `buy_x_get_y` | 买 X 赠 Y / 买 X 件 Y 折 |
| 2 | `cheapest` | 最便宜商品打折 |
| 2 | `set_price` | 改价 |
| 2 | `free_shipping` | 免运费 |

### 评估器

纯函数：`Evaluate(rules, ctx, history) -> []AppliedDiscount`（明细：rule_id、kind、命中行、金额）。
- `ctx`：购物车行（product_id、variant_id、sku、category_ids、quantity、unit_price、line_total）、
  user（id、roles、logged_in）、subtotal、item_count、payment_method、时间、地址；
- `history`：由 order 的只读端口一次性预取（订单数、已付累计消费、是否首单）；
- 规则按 `priority` 升序评估，命中后按 `stackable` / `stop_further` 决定是否继续；输出逐行折扣；
- 接入点：`order.CreateOrder`（`resolveCoupon` 之后合并折扣，写入 `discount_total` 与订单行折扣）与
  `cart` 结算预览（同一评估器，避免两套口径）。

### 后台管理

- 路由前缀 `/admin/discounts`：列表（启停/优先级/时间窗）→ 新建/编辑规则（条件组 AND/OR 行 + 动作行）；
- 权限码：`order:discount_list`（GET 页面）、`order:discount_save`（POST 保存）、`order:discount_delete`；
- 词条：`disc.*` 中英文。

### 生效方式

规则存 DB；保存后清按工程缓存（或带版本号）即刻生效，**不需要热重载**（Go 代码改动才需重启）。

## 实施状态（已落地）

- 表：`discount_rules`、`discount_rule_conditions`、`discount_rule_actions`、`order_discount_details`（均 RLS）。
- 模型：`discount_rule_model.go`（规则/条件/动作 CRUD、`CustomerOrderStats`、`ListDiscountDetails`）。
- 评估器：`service/discount_rule_eval.go` —— 条件 16 种（products/categories/skus/user_roles/logged_in/first_order/min_orders/min_spent/min_subtotal/min_items/payment_method/shipping_country/shipping_province/weekday/date_range/time_range），动作 6 种（percent/fixed/free_shipping/bogo/cheapest/set_price），priority 升序、`stackable`/`stop_further` 控制。
- 接入：`CreateOrder` 算价（规则折扣计入 `DiscountAmount`/`Total`/行分摊；`free_shipping` 时运费置 0）；逐规则明细写 `order_discount_details`；订单详情页「折扣明细」卡片展示。
- 后台：`/admin/discounts` 列表 + 新建/编辑表单（条件/动作为结构化行：下拉选 kind + 逗号分隔 values + 数值列）；`/admin/discounts/save`、`/admin/discounts/delete`；权限 `order:discount_list/save/delete`、菜单 326、词条 `disc*`。
- 测试：`discount_rule_eval_test.go`（首单/指定商品/停用/叠加停止）。

## 已知未做

- 条件 `user_roles`：`sys_role` 仅后台管理角色、库里没有「用户 ↔ 角色」关联表，`DiscountContext.UserRoles` 恒空，该条件不会命中；要启用需先有客户角色数据源。
- 购物车侧没有独立「结算预览」接口（cart 只有 `Checkout`），规则折扣只在**下单时**生效。
- 规则命中明细已落库（只在下单时），购物车预览/试算尚未复用。
