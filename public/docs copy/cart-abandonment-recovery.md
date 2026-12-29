# 弃购挽回（Cart Abandonment Recovery）设计

对照：WooCommerce Cart Abandonment Recovery 插件的设置项与数据模型（见 `docs/wp-plugin-reference.md` §2）。
本文是 go_wp 落地的操作设计，不是规范条款。

## 已落地

| 层 | 内容 |
| --- | --- |
| 表 | `cart_snapshots`（每工程每访客一行：items、line_count、item_count、total、currency、status、last_active_at）、`cart_settings`（tracking_enabled、abandon_after_minutes） |
| 写入 | `cart.Service`：Add / SetQuantity / 删除行 / Clear → upsert 快照（空车 `cleared`、非空 `active`）；Checkout 成功 → `completed`；`tracking_enabled=false` 时跳过 |
| 判定 | 展示时计算：`status='active'` 且 `last_active_at < now - abandon_after_minutes` → 「已弃购」（不额外写状态） |
| 后台 | `GET /admin/cart/abandoned`（列表 + 状态筛选 + 工程切换）、`POST /admin/cart/abandoned/settings/save`（追踪开关、判定分钟） |
| 权限 | `order:abandoned_view`（GET 页面）、`order:abandoned_save`（POST 保存设置），对应 `sys_casbin_rule` 行已登记 |

## 已实施（第 2 批）

> 下表是设计初稿；已落地：`cart_settings.recovery_*` 全部列、`cart_snapshots.recovery_coupon_code / recovery_email_sent_at / recovered_at / recovery_attempts / email`、
> 召回券生成（`POST /admin/cart/abandoned/coupon`，权限 `order:abandoned_coupon`）、
> 挽回邮件（`POST /admin/cart/abandoned/email`，权限 `order:abandoned_email`，模板可在设置里选 `recovery_email_template_key`，24 小时冷却）、
> 结算成功回填 `recovered_at`、设置页「挽回」字段与列表状态计数。
> 未做：弃购/挽回漏斗图表、Webhook 外推、管理员通知邮件、GDPR 清理。

### 1. 设置项（在 `cart_settings` 增列）

| 列 | 默认 | 含义 |
| --- | --- | --- |
| `recovery_enabled` | false | 是否允许对弃购快照发起挽回 |
| `recovery_coupon_enabled` | false | 一键生成召回优惠券 |
| `recovery_coupon_type` | `fixed` | 折扣类型（`fixed` 减免 / `percent` 百分比） |
| `recovery_coupon_amount` | 0 | 面额（分或百分比） |
| `recovery_coupon_expire_days` | 7 | 券有效期（天） |
| `recovery_email_enabled` | false | 是否发挽回邮件（接 mail 模块） |

### 2. 数据

- `cart_snapshots` 增列：`recovery_coupon_code text`、`recovery_email_sent_at timestamptz`、`recovered_at timestamptz`、`recovery_attempts integer`。
- 复用 `setting_audit_logs` 记录设置变更；发送历史落 mail 模块的 campaign/log（不新建第二套发送日志）。
- 状态口径：`completed` = 下单成功（含弃购后回来下单 → 视为 recovered）。

### 3. 动作与入口（`/admin/cart/abandoned` 列表每行）

- **生成召回券**：POST `/admin/cart/abandoned/coupon`（参数：snapshot id）。调用 `ordercontract.OrderService.CreateCoupon`（`CouponSaveReq`），
  券码规则：`RECOVER-<访客键前 8 位>-<随机 4 位>`；记录 `recovery_coupon_code` 与 `recovery_attempts+1`；
  券用 `PerUserLimit=1`、截止时间 = now + `recovery_coupon_expire_days`。
- **发挽回邮件**：POST `/admin/cart/abandoned/email`（参数：snapshot id）。走 mail 模块现有 campaign/template 通道；
  模板变量：访客邮箱（若快照有）、购物车商品清单、券码（若已生成）、回站链接。
- 两个动作都写操作审计（`setting_audit_logs` 或动作日志），并刷新列表行状态。

### 4. 权限

- 新增 `order:abandoned_recover`：POST `/admin/cart/abandoned/coupon` 与 `/admin/cart/abandoned/email`（`sys_permission` + `sys_casbin_rule`）。
- 菜单沿用现有「弃购购物车」。

### 5. 测试

- 服务：券码生成唯一性、有效期计算、`recovery_attempts` 累加、未开启 `recovery_enabled` 时拒绝。
- 页面：列表状态徽章、生成券后行内显示券码、无权限 403。
- 门禁：`check-write-fields.sh`（新 POST 端点的字段契约）、`check-permission-gaps.sh`。
