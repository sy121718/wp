# 支付模块设计任务书（独立模块 · 填入即跑 · 通用外部扩展）

> **执行时机与分支纪律**：建议在「订单工作台与统一售后重构」合入 `main` 后执行，或在**独立 `git worktree` 分支**中开发（合入 `main` 前统一顺延对齐 `sys_menus.sql` / `sys_permission.sql` / `sys_casbin_rule.sql` 主键 ID 与 `public/schema/order.txt` 尾部顺序）。
> **遵循规则**：全仓唯一规则源 [AGENTS.md](../../AGENTS.md)；继续严守并行会话隔离红线（不碰 `pkg/builder/**`、`internal/builder/**`、`mail`、`contenttemplate`、`project_workbench`、`project_theme_settings`）。

---

## 一、设计目标与核心原则

1. **WooCommerce 同款「后台填入即跑」配置体验**
   - 每个支付驱动通过声明式 `ConfigSchema()` 描述自己所需配置项（公开配置字段、加密密钥字段、选择项、默认值与说明）；
   - 后台「支付设置」自动按驱动 Schema 渲染配置抽屉，密钥经 [cipher.go](../pkg/crypto/cipher.go)（`pkg/crypto.Encrypt` / `pkg/crypto.Decrypt`，AES-GCM）加密落库、前端仅掩码回显；
   - 填入凭证并启用后，前台结账页自动展示该支付方式，直接可下单、回调、查单与退款。

2. **两层扩展架构（拒绝盲塞未测驱动、拒绝后台手拼脆弱签名脚本）**
   - **主力层（进程内原生驱动 `outbound/<driver>`）**：仅内置规范透明且可通过沙箱 / `httptest` 真测验证的主力渠道：
     - `bacs`（银行转账，零接口）
     - `cod`（货到付款，零接口）
     - `wintopay_card`（Wintopay / CartaDiCreditoPay 信用卡 Iframe Token，RSA-SHA256）
     - `wintopay_redirect`（Wintopay 本地支付 & Google/Apple Pay 跳转，SHA256）
     - `stripe`（官方 `github.com/stripe/stripe-go`，Checkout Session + Webhook + Refund）
     - `paypal`（PayPal REST v2 Orders + 官方 Webhook 验签 + Capture + Refund）
   - **无限通用扩展层（Shopify/Saleor 同款 `external_app` 外部支付协议）**：
     - 内置 `outbound/externalapp` 驱动，由 `go_wp` 定义唯一标准的 `HMAC-SHA256` 双向 HTTP 协议；
     - 后台可动态新增任意数量外部支付通道（填写通道码、显示名、外部 App URL、Shared Secret），由外部小桥接服务（任意语言/SDK）负责对接各家奇葩签名/证书/XML 回调，验签后统一回调 `go_wp`；主站零改代码、零重编发版、零安全黑洞。

3. **资金安全底座由 `service` 统一兜底**
   - 无论走哪家原生驱动还是外部协议，均由 `payment/service` 强制执行 **5 重安全防线**：脱敏落日志 → 验签失败恒拒 → 查单强比对币种与最小单位金额（防 1 分钱改包）→ 事务内幂等锁防重 → 通知订单落账并按通道费率自动记录支付手续费。

4. **单向依赖与模块自包含**
   - 依赖方向：`cart → payment/contract`、`order → payment/contract`（可选原路退款）、`payment → order/contract`（回调落账与记通道手续费）；
   - 若 `payment` 与 `order` 在构造期形成环（`order` 调 `payment` 退款，`payment` 调 `order` 落账），按 [AGENTS.md](../../AGENTS.md) **不变量 8**：在 [install_commerce.go](../internal/routers/install_commerce.go) 组合根通过窄接口 `Link` 函数显式回接，绝不引入全局容器或跨模块查表。

---

## 二、模块目录结构与分层红线（`internal/module/payment/`）

| 子目录 | 职责与只准 | 严格禁止 |
|---|---|---|
| `contract/` | 对外窄接口 `PaymentService`、`AvailableChannel`、`InitiateReq`、`PaymentAction`、`RefundReq`、`RefundResp`；优先 `type X = dto.X` 别名 | 跨模块 `contract` 接口引入泛型参数；import 业务 `service`/`model` |
| `dto/` | 后台设置表单、交易与日志列表查询、前台可用通道响应、回调输入/输出结构体及基础校验 | 业务逻辑、DB 查询、`gin.H` |
| `enums/` | 驱动标识（`bacs`/`cod`/`wintopay_card`/`wintopay_redirect`/`stripe`/`paypal`/`external_app`）、交易种类与状态、错误声明（key + 状态码） | 硬编码前端中文提示词库、取词函数调用 |
| `model/` | **严格一表一 `*_model.go`**（受 `TestModelDoesNotImportDTO` 与 `TestModelFileNaming` AST 门禁约束）：<br>- `payment_channel_model.go`（`payment_channels`）<br>- `payment_transaction_model.go`（`payment_transactions`）<br>- `payment_webhook_log_model.go`（`payment_webhook_logs`） | **禁止 `import .../dto` 或 `.../service`**；禁止新增不以 `_model.go` 结尾的非测试文件 |
| `service/` | 通道配置 CRUD（AES 加密密钥、空提交保留旧密文、写 `setting_audit_logs`）、可用通道过滤、发起支付幂等、回调 5 重安全校验与落账、查单、原路退款、通道手续费计算与入账 | 直写 HTTP 报文、直接 `import gin` |
| `outbound/` | 统一 `Gateway` 驱动接口 + 40+ 币种精度工具 + 驱动注册表 + 独立驱动子包（`bacs`、`cod`、`wintopay`、`stripe`、`paypal`、`externalapp`） | 写业务规则或直接操作 PG 数据库 |
| `inbound/http/` | 后台设置/流水/回调日志页面与抽屉（`payment_router.go`、`payment_settings_handle.go`、`payment_tx_handle.go`、`manifest.go`）+ 公开 Webhook/回跳入口（`payment_webhook_handle.go`） | 违反 [控制器分层判据](../../AGENTS.md#分层判据)、使用 `gin.H`、在控制器定义业务结构体 |

---

## 三、数据库 Schema（直接新增 3 个表文件到 `public/schema/tables/`）

严格遵循 [AGENTS.md](../../AGENTS.md) 表文件规范（`-- @phase pre|ddl|constr|idx|fk|comment` 分段、强制 RLS `project_isolation`、无 GORM 列型 tag），并在 [order.txt](../public/schema/order.txt) 注册加载顺序（同批合入时避免与并行会话冲突）。

### 3.1 `public/schema/tables/payment_channels.sql`（支付通道配置表）
- 列定义：
  - `id uuid DEFAULT gen_random_uuid() NOT NULL`
  - `project_id uuid NOT NULL`
  - `code character varying(40) NOT NULL`（同工程唯一，如 `bacs`、`cod`、`stripe`、`wintopay_card`、`ext_airwallex`）
  - `driver character varying(32) NOT NULL`
  - `title character varying(80) NOT NULL`
  - `description character varying(300) DEFAULT ''::character varying NOT NULL`
  - `icon_url character varying(255) DEFAULT ''::character varying NOT NULL`
  - `enabled boolean DEFAULT false NOT NULL`
  - `mode character varying(16) DEFAULT 'sandbox'::character varying NOT NULL`
  - `sort integer DEFAULT 100 NOT NULL`
  - `supported_currencies jsonb DEFAULT '[]'::jsonb NOT NULL`（空数组 `[]` = 不限制币种）
  - `min_amount bigint DEFAULT 0 NOT NULL`（最小适用金额，分/最小货币单位；`0` = 不限）
  - `max_amount bigint DEFAULT 0 NOT NULL`（最大适用金额；`0` = 不限）
  - `fee_rate_bps integer DEFAULT 0 NOT NULL`（百分比费率万分比，如 `3.4%` = `340`）
  - `fee_fixed_cents bigint DEFAULT 0 NOT NULL`（每笔固定费用，主/通道最小单位分，如 `$0.30` = `30`）
  - `public_config jsonb DEFAULT '{}'::jsonb NOT NULL`（非密钥配置：账号、商户号、公钥、银行信息、External App URL 等）
  - `encrypted_secrets text DEFAULT ''::text NOT NULL`（`pkg/crypto.Encrypt` 加密后的 JSON 字符串，存 API Key / Private Key / Webhook Secret / Shared Secret）
  - `create_time timestamp with time zone DEFAULT now() NOT NULL`
  - `update_time timestamp with time zone DEFAULT now() NOT NULL`
- 约束与索引：
  - `CONSTRAINT ck_payment_channels_driver CHECK (driver IN ('bacs', 'cod', 'wintopay_card', 'wintopay_redirect', 'stripe', 'paypal', 'external_app'))`
  - `CONSTRAINT ck_payment_channels_mode CHECK (mode IN ('live', 'sandbox'))`
  - `CONSTRAINT ck_payment_channels_bounds CHECK (min_amount >= 0 AND max_amount >= 0 AND (max_amount = 0 OR max_amount >= min_amount))`
  - `CONSTRAINT ck_payment_channels_fee CHECK (fee_rate_bps >= 0 AND fee_rate_bps <= 10000 AND fee_fixed_cents >= 0)`
  - 唯一索引：`CREATE UNIQUE INDEX uq_payment_channels_project_code ON public.payment_channels (project_id, code);`
  - RLS：`FORCE ROW LEVEL SECURITY` + `project_isolation`。

### 3.2 `public/schema/tables/payment_transactions.sql`（支付与退款流水表）
- 列定义：
  - `id uuid DEFAULT gen_random_uuid() NOT NULL`
  - `project_id uuid NOT NULL`
  - `order_id bigint NOT NULL`
  - `order_no character varying(40) NOT NULL`
  - `channel_id uuid NOT NULL`
  - `channel_code character varying(40) NOT NULL`
  - `driver character varying(32) NOT NULL`
  - `kind character varying(16) NOT NULL`（`charge` / `refund`）
  - `status character varying(24) NOT NULL`（`pending` / `requires_action` / `succeeded` / `failed` / `cancelled` / `expired`）
  - `currency character varying(8) NOT NULL`
  - `amount_minor bigint NOT NULL`
  - `provider_trade_no character varying(128) DEFAULT ''::character varying NOT NULL`
  - `idempotency_key character varying(128) NOT NULL`
  - `action_type character varying(24) DEFAULT ''::character varying NOT NULL`
  - `action_payload jsonb DEFAULT '{}'::jsonb NOT NULL`
  - `error_code character varying(64) DEFAULT ''::character varying NOT NULL`
  - `error_message character varying(500) DEFAULT ''::character varying NOT NULL`
  - `paid_at timestamp with time zone`
  - `create_time timestamp with time zone DEFAULT now() NOT NULL`
  - `update_time timestamp with time zone DEFAULT now() NOT NULL`
- 约束与索引：
  - `CONSTRAINT ck_payment_tx_kind CHECK (kind IN ('charge', 'refund'))`
  - `CONSTRAINT ck_payment_tx_status CHECK (status IN ('pending', 'requires_action', 'succeeded', 'failed', 'cancelled', 'expired'))`
  - `CONSTRAINT ck_payment_tx_amount CHECK (amount_minor >= 0)`
  - 唯一防重索引：`CREATE UNIQUE INDEX uq_payment_tx_idem ON public.payment_transactions (project_id, idempotency_key);`
  - 通道外部交易号防重：`CREATE UNIQUE INDEX uq_payment_tx_provider_trade ON public.payment_transactions (project_id, channel_id, kind, provider_trade_no) WHERE (provider_trade_no <> '');`
  - 索引：`idx_payment_tx_order (project_id, order_id)`、`idx_payment_tx_order_no (project_id, order_no)`；强制 RLS。

### 3.3 `public/schema/tables/payment_webhook_logs.sql`（脱敏回调与网关交互调试日志表，append-only）
- 列定义：
  - `id uuid DEFAULT gen_random_uuid() NOT NULL`
  - `project_id uuid NOT NULL`
  - `channel_id uuid`
  - `driver character varying(32) DEFAULT ''::character varying NOT NULL`
  - `direction character varying(16) NOT NULL`（`webhook` / `return` / `external_report` / `outbound_api`）
  - `order_no character varying(40) DEFAULT ''::character varying NOT NULL`
  - `provider_trade_no character varying(128) DEFAULT ''::character varying NOT NULL`
  - `verified boolean DEFAULT false NOT NULL`
  - `http_status integer DEFAULT 200 NOT NULL`
  - `headers_json jsonb DEFAULT '{}'::jsonb NOT NULL`（入库前脱敏 Authorization / Cookie / Secret 头）
  - `payload_text text DEFAULT ''::text NOT NULL`（入库前脱敏卡号/密钥等敏感键，并截断至最大 32KB）
  - `error_message character varying(500) DEFAULT ''::character varying NOT NULL`
  - `latency_ms integer DEFAULT 0 NOT NULL`
  - `create_time timestamp with time zone DEFAULT now() NOT NULL`
- 约束与索引：
  - `CONSTRAINT ck_payment_webhook_dir CHECK (direction IN ('webhook', 'return', 'external_report', 'outbound_api'))`
  - 索引：`idx_payment_webhook_time (project_id, create_time DESC)`、`idx_payment_webhook_order (project_id, order_no)`；强制 RLS；挂 append-only 触发器（禁止 UPDATE/DELETE）。

---

## 四、统一 `Gateway` 驱动接口与 `service` 资金安全铁律

### 4.1 统一 `Gateway` 抽象接口（`internal/module/payment/outbound/gateway.go`）

```go
type Gateway interface {
	Driver() string
	Spec() DriverSpec
	ValidateConfig(pub map[string]any, sec map[string]string) error
	TestConnection(ctx context.Context, cfg ChannelRuntimeConfig) error
	Initiate(ctx context.Context, cfg ChannelRuntimeConfig, req *InitiateReq) (*InitiateResp, error)
	VerifyWebhook(ctx context.Context, cfg ChannelRuntimeConfig, req *RawWebhookReq) (*WebhookEvent, error)
	Query(ctx context.Context, cfg ChannelRuntimeConfig, req *QueryReq) (*QueryResp, error)
	Refund(ctx context.Context, cfg ChannelRuntimeConfig, req *RefundReq) (*RefundResp, error)
	SupportsRefund() bool
}
```

- `DriverSpec` 声明后台自动表单字段（`Key`、`LabelKey`、`Kind`: `text|secret|textarea|select|checkbox|number`、`Required`、`Secret`、`Options`、`Default`、`Help`）。
- `PaymentAction`（`InitiateResp` 内返回前端）统一四种动作：
  1. `none`：线下待付（BACS 附收款说明 / COD / 0 元单），前端直接跳订单结果页；
  2. `redirect`：附 `RedirectURL`，前端 `window.location.href` 跳转第三方收银台；
  3. `form_post`：附 `ActionURL` + `FormFields`，前端构建隐藏表单自动 POST；
  4. `iframe_sdk`：附 `ScriptURL` / `ClientToken` / `SDKParams`（Wintopay Iframe / 3DS 质询等前端组件参数）。

### 4.2 回调处理的 5 重资金安全防线（全部在 `payment/service` 强制执行）

1. **防线 1 · 全量脱敏审计**：收到回调立即解析基础元信息，落一条 `payment_webhook_logs`（不论后续成功或失败，方便排障；绝不记录原始密钥和卡信息）。
2. **防线 2 · 强制验签**：调用驱动 `VerifyWebhook`（对 `external_app` 校验时间戳窗口 + `HMAC-SHA256`），验签失败直接更新日志 `verified=false` 并返回 `400 / 401`，**绝对不得进入业务落账**。
3. **防线 3 · 币种与金额强比对**：按 `event.OrderNo` 读取订单与 `payment_transactions` 原记录，强制校验 `strings.EqualFold(event.Currency, order.Currency)` 且 `event.AmountMinor > 0 && event.AmountMinor == order.Total`（对 Stripe/Wintopay 等零小数/三位小数币种按 `currencyExponent` 统一换算比对）；任意不一致直接拒绝并记录高危告警错误 `amount_mismatch` / `currency_mismatch`。
4. **防线 4 · 事务内幂等锁**：同一 `provider_trade_no` 或订单已处 `paid` 及后续态时，直接幂等返回驱动所需的 `AckBody`（如 `"ok"` / `"success"`），**严禁重复调用 `PayOrder` 或重复记手续费**。
5. **防线 5 · 订单落账与手续费自动入账**：同流程调 `order/contract.PayOrder`（传入 `ChannelCode`、`ChannelTitle`、`ProviderTradeNo`），若通道配置了 `fee_rate_bps > 0 || fee_fixed_cents > 0`，自动计算 `fee = round(amount_minor * fee_rate_bps / 10000) + fee_fixed_cents`（折算为订单/主币分），通过 `order/contract` 记入 `order_fees(kind='payment_fee')`（幂等防重）。

### 4.3 40+ 币种最小单位精度工具（`internal/module/payment/outbound/currency.go`）
- 内置标准货币小数位映射表，严禁所有驱动硬编码 `/100`：
  - `0` 位小数：`JPY`, `KRW`, `VND`, `IDR`, `HUF`, `CLP`（内部 `amount_minor` 按常规展示面额整数元处理，对接网关格式化不除 100）；
  - `3` 位小数：`BHD`；
  - `2` 位小数：`USD`, `EUR`, `CNY`, `GBP`, `HKD`, `AUD`, `CAD`, `SGD` 等其余常规币种；
  - 明确统一内部 `orders.Total` 与各驱动请求/回调金额的换算函数 `FormatDecimal(amountMinor int64, currency string) string` 与 `ParseToMinor(decimalStr string, currency string) (int64, error)`。

### 4.4 密钥安全规范
- `channel` 保存时使用 [cipher.go](../pkg/crypto/cipher.go) 的 `crypto.Encrypt(secretsJSON, masterKey)` 加密存入 `encrypted_secrets`（`masterKey` 从平台配置/环境变量读取；开发与测试环境提供安全兜底测试 key，生产缺失即拒绝启动/保存）；
- 查询或渲染设置表单时**严禁下发明文密钥**，仅返回是否已配置与掩码（如 `****1a2b`）；
- 再次编辑通道提交表单时，若密钥输入框留空（或原样掩码），**保留数据库原有密文不覆盖**；仅当用户填入新值时覆盖对应密钥字段，并写 `setting_audit_logs`。

---

## 五、七大驱动精确协议规格（附录）

### 附录 A：零接口基础驱动 & Wintopay 双模式（对照本地插件实拆规范）

1. **`bacs`（银行转账）**
   - 配置字段：`account_name`、`account_number`、`bank_name`、`iban`、`bic_swift`、`instructions`（汇款提示）；
   - `Initiate` 返回 `action_type = "none"` + 银行收款详情；订单维持 `pending`，待财务确认收款后后台人工点击确认付款。
2. **`cod`（货到付款）**
   - 配置字段：`allowed_countries`（可选国家列表）、`instructions`；
   - `Initiate` 校验国家命中后返回 `action_type = "none"`，订单维持 `pending` / 标记 `payment_method=cod` 供跟单分包推仓。
3. **Wintopay 公共环境与地址兜底**：
   - Live：`API = https://api.cartadicreditopay.com`，`IframeJS = https://widget.cartadicreditopay.com/iframe.js`
   - Sandbox：`API = https://stg-gateway.wintopay.com`，`IframeJS = https://stg-gateway.wintopay.com/icashier/iframe.js`
   - 内置**跨境地址兜底表**（照抄自 `WTPGatewayService.php`）：
     - 无州国家（`AF, AX, AT, BH, BB, BE, BZ, BA, BG, BI, HR, CW, CZ, DK, EE, ET, FI, FR, GF, DE, GR, GP, GG, HU, IS, IR, IM, IL, KW, LV, LB, LI, LU, MT, MQ, YT, NL, NZ, NO, PL, PT, PR, RE, RW, MF, RS, SG, SK, SI, KR, LK, SE, CH, AE, GB, VN`）：`state` 为空时用 `city` 或 `"default"` 补齐；
     - 无邮编国家（`BH, BD, CL, CO, GH, HK, IE, JM, NP, UG, VN, ZW, BO, MZ, NL, NG, NO, WS, ST, AO, BS, BZ, CW, GT, KN, AE`）：`postal_code` 为空时自动补 `"000000"`；
     - 无城市国家（`SG`）：`city` 为空时用 `state` 或 `"default"` 补齐。
4. **`wintopay_card`（信用卡 Iframe Token 模式 —— 卡号不经 `go_wp` 服务器）**
   - 配置字段：`merchant_id`（`X-MERCHANT-ID`）、`api_key`（secret，`X-API-KEY`）、`private_key`（secret，商户 RSA 私钥）、`wtp_public_key`（可选覆盖，内置 Live/Sandbox 默认公钥）、`site_domain`、`accepted_cards`；
   - **初始化 Token**：结账页调用 `GET /v3/merchants/token`，Header 携带 `X-MERCHANT-ID`、`X-SITE-DOMAIN`、`X-TIMESTAMP`（毫秒）、`X-SIGNATURE = base64(RSA-SHA256(privateKey, "merchant_id="+merchantId+"&site_domain="+siteDomain+"&timestamp="+timestamp))`；
   - **发起支付**：`POST /v3/merchants/payments`，携带前端 `Cartadicreditopay.confirmPay()` 换回的一次性 `payment_information`（card token）、格式化 `amount`、`currency`、`merchant_reference`（`order_no`）、`products`、`billing_details`、`shipping_details`、`ip`、`user_agent`、`return_url`；Header 加签：将请求体**递归按键名升序排序并剔除 `nil` 与空串 `""`**（保留 `0` 和 `false`），序列化 JSON（不转义 `/` 与 Unicode）后用商户私钥 `RSA-SHA256` 加签放 `X-SIGNATURE`；
   - **响应 & 异步回调验签**：
     - 响应：把响应头 `X-TIMESTAMP` 合并进 `data` 后递归排序去空序列化 JSON，用 Wintopay 公钥 `RSA-SHA256` 验签 `X-SIGNATURE`；
     - 异步回调：剔除载荷中的 `sign_verify` 后递归排序去空 JSON，用 Wintopay 公钥 `RSA-SHA256` 验签 `sign_verify`。
5. **`wintopay_redirect`（本地支付 + Google Pay / Apple Pay 跳转模式）**
   - 配置字段：`merchant_id`、`md5_key`（secret）、`api_key`（secret）、`private_key`（secret）、`local_gateways`（如 GooglePay/ApplePay/多本地方式）；
   - **发起**：`POST /v3/payments` 获取跳转收银台 URL，返回 `action_type = "redirect"`；
   - **同步回跳 & 异步回调验签**：严格按公式计算并常量时间比较（`hmac.Equal`）：
     `sha256_hex(id + status + amount_value + md5_key + merchant_id + request_id) == sign_verify`。

### 附录 B：Stripe & PayPal 原生驱动

1. **`stripe`（官方 `github.com/stripe/stripe-go`）**
   - 配置字段：`publishable_key`、`secret_key`（secret）、`webhook_secret`（secret）；
   - **多工程隔离铁律**：严禁修改全局 `stripe.Key`，必须按通道配置每次创建或获取独立 `stripe.NewClient(secretKey)`；
   - `Initiate` 创建 Checkout Session（`Mode = payment`，传 `ClientReferenceID = order_no`，`SuccessURL` / `CancelURL`），返回 `action_type = "redirect"`；
   - `VerifyWebhook` 使用 `webhook.ConstructEvent(rawBody, sigHeader, webhookSecret)` 验签 `checkout.session.completed`（校验 `PaymentStatus == "paid"`）；
   - `SupportsRefund() = true`，`Refund` 调用 Stripe Refunds API 按 `payment_intent` 原路退款。
2. **`paypal`（PayPal REST v2 Orders）**
   - 配置字段：`client_id`、`client_secret`（secret）、`webhook_id`、`brand_name`；
   - OAuth2 `POST /v1/oauth2/token` 换取 Bearer Token（按通道短时缓存并提前刷新）；
   - `Initiate` 调 `POST /v2/checkout/orders`（`intent=CAPTURE`，带 `custom_id = order_no` 与 `return_url` / `cancel_url`），提取 `approve` 链接返回 `redirect`；
   - 回跳或 Webhook 收到 `CHECKOUT.ORDER.APPROVED` 后触发 Capture（`POST /v2/checkout/orders/{id}/capture`）或直接处理 `PAYMENT.CAPTURE.COMPLETED`；Webhook 通过 PayPal `/v1/notifications/verify-webhook-signature` 校验；
   - `SupportsRefund() = true`，`Refund` 调用 `/v2/payments/captures/{capture_id}/refund`。

### 附录 C：Shopify/Saleor 同款 `external_app` 通用外部支付协议（任意第三方免改代码接入）

- 后台允许同一工程添加**多个** `external_app` 通道实例（例如 `ext_airwallex`、`ext_oceanpay`），配置：`app_base_url`（HTTPS 外部服务根地址）、`shared_secret`（secret）、`timeout_seconds`（默认 10s，1–30s）、`supports_refund`（checkbox）。
- **统一签名规范（双向请求完全一致）**：
  - 请求头必须携带：`X-GWP-Timestamp`（Unix 秒）、`X-GWP-Signature = hex(HMAC-SHA256(shared_secret, timestamp + "." + rawBody))`、`X-GWP-Channel`（`channel_code`）；
  - 接收方强制校验 `|now - timestamp| <= 300s`（防重放）并用 `hmac.Equal` 常量时间验证签名。
- **3 个标准协议端点**：
  1. **发起支付（`go_wp → App`）**：`POST {app_base_url}/initiate`
     请求体：`{project_id, channel_code, mode, order_no, currency, amount_minor, amount_decimal, customer, billing, shipping, items, return_url, cancel_url, notify_url}`
     响应体：`{action_type, redirect_url, form_action, form_fields, sdk_params, provider_trade_no}`
  2. **原路退款（`go_wp → App`）**：`POST {app_base_url}/refund`
     请求体：`{project_id, channel_code, mode, order_no, provider_trade_no, refund_no, currency, amount_minor, reason}`
     响应体：`{status, provider_refund_no, error_message}`
  3. **异步支付结果上报（`App → go_wp`）**：`POST /api/site/payments/external/report`
     请求体：`{project_id, channel_code, event_type, order_no, provider_trade_no, currency, amount_minor, raw_status}`（其中 `event_type` 为 `paid` / `failed` / `refunded`）
     → 外部服务验完第三方奇葩签名/证书后按本协议加签上报，进入 `payment/service` 同一 **5 重安全防线** 完成校验、落账、记手续费。

---

## 六、前台结账、订单联动与后台管理界面

### 6.1 `cart` 模块结账改造（彻底退役 `mockpaypal`）
1. 新增访客面接口 `GET /api/site/checkout/payment-methods?project=...&currency=...&amount=...&country=...`：
   - 返回当前工程可用通道列表（`code`, `driver`, `title`, `description`, `icon_url`, `action_mode`；若命中 `wintopay_card` 一并返回 `iframe_js_url` 与实时 `client_token`）。
2. `CartCheckoutReq` 增加 `paymentMethod`（`form:"paymentMethod" json:"paymentMethod"`）、`paymentToken`、`returnUrl`、`cancelUrl`。
3. `Checkout()` 改造：
   - 不再写死 `s.pay.Method()` 或同步当场 `PayOrder`（`0 元`免支付订单除外）；
   - 建完 `pending` 订单后调用 `payment/contract.Initiate(...)`，把返回的 `PaymentAction` 带在 `CheckoutResp` 中交给前台执行跳转或内嵌付款；
   - 真正把订单变为 `paid` 统一通过回调/回跳落账完成（彻底删掉旧 `pkg/mockpaypal` 或将其收口到测试夹具）。
4. 新增公开回调与回跳路由（**不要求后台登录与 CSRF，靠各自通道签名鉴权 + 限流，并在访客面策略/文档登记**）：
   - `POST /api/site/payments/webhook/:projectId/:channelCode`
   - `GET  /api/site/payments/return/:projectId/:channelCode`
   - `POST /api/site/payments/external/report`

### 6.2 `order` 模块联动
1. 支付成功回调通过 `order/contract.PayOrder` 落账，若通道配了 `fee_rate_bps` / `fee_fixed_cents` 则自动记录 `order_fees(kind='payment_fee')`。
2. 订单侧与售后退款时：若原单关联的支付通道 `SupportsRefund() == true`，提供「发起原路退款」入口调 `payment/contract.Refund`；失败不静默，返回清晰错误允许回退人工打款。

### 6.3 后台「支付设置」与排障视图（全遵循 `AGENTS.md` UI 规范）
1. **菜单与路由**（挂载在订单/系统设置目录下，四表权限严格对齐）：
   - **支付设置** `/admin/payments/settings`（`payment:settings_view` / `payment:settings_save`）
     - 展示内置原生通道卡片与外部扩展通道列表（启用徽标、Live/Sandbox 徽标、排序、费率摘要）；
     - 点击「配置」打开右侧抽屉，按驱动 `Spec()` 动态渲染字段（密钥字段密码框+已配置掩码提示、只读 Webhook 复制框、支持币种/限额/费率设定），支持一键「测试连通性」；
     - 右上角提供 **「+ 添加外部支付通道（External App）」** 抽屉按钮。
   - **支付流水** `/admin/payments/transactions`（`payment:tx_list`）：按订单号、通道、状态筛选只读列表（复用 `list_shell`）。
   - **回调调试日志** `/admin/payments/webhooks`（`payment:webhook_list`）：展示请求方向、验签是否通过、HTTP 状态码、错误摘要及脱敏报文展开查看，接新通道时一眼排障。
2. **模板目录三分层（遵循 [AGENTS.md](../../AGENTS.md)）**：
   - `internal/templates/admin/payment/` 顶层只放 `payment_settings.html`、`payment_transactions.html`、`payment_webhooks.html` 三张整页；
   - 抽屉表单（如 `channel_config_form.html`、`external_app_form.html`）放 `drawers/`（引用公共部件用 `../../partials/...`）；
   - 本模块局部复用组件与 HTMX 片段放 `components/`。
3. **门禁红线**：
   - 所有新增/修改 Handler 遵守 [控制器分层判据](../../AGENTS.md#分层判据)，结构体全放 `dto/`，**零 `gin.H`**；
   - 所有写表单带 `{{csrfField(.["csrf_token"])}}`，走 `pkg/binding` + `write-base.js`，同步生成 `write-contracts.json`；
   - 新增 UI 词条一律 **1–15 位扁平 ASCII 字母数字**，成对写入 `public/schema/tables/sys_i18n/payment.sql`；
   - 补全 `internal/module/payment/inbound/http/manifest.go` 与 `payment/contract` 零循环/零泛型约束。

---

## 七、交付验收真库测试（必测 8 项，全绿提交）

1. **通道配置 AES 加密存储与审计**：保存带密钥通道（如 Wintopay / Stripe）→ 断言 DB 中 `encrypted_secrets` 非明文、不含输入明文片段；留空密钥再次保存 → 原密文保留；查接口返回掩码；`setting_audit_logs` 写入审计行。
2. **可用通道动态过滤**：按工程、启用态、币种、最小/最大金额测试 `ListAvailableChannels` 精确过滤并按 `sort` 排序。
3. **零接口通道（`bacs` / `cod`）结账闭环**：前后端选 `bacs` 结账返回汇款信息且订单保持 `pending`；选 `cod` 正确标记支付方式。
4. **Wintopay 双模式协议向量单测**：
   - `wintopay_card`：`GET /v3/merchants/token` RSA-SHA256 签名、`POST /v3/merchants/payments` 递归排序去空 RSA-SHA256 签名、响应/回调公钥验签、JPY 0 位小数格式化、HK 无邮编自动补 `000000`、SG 无州兜底；
   - `wintopay_redirect`：SHA256 拼接回调验签通过与篡改失败。
5. **Stripe & PayPal 驱动验证**：验证 `stripe` 多工程不同密钥独立 client 互不串号 + Webhook 签名校验；使用 `httptest.Server` 模拟 PayPal OAuth / CreateOrder / VerifyWebhook / Refund 全流程。
6. **External Payment App 双向协议真库测试**：配置 `external_app` → `httptest.Server` 验证请求含正确 `X-GWP-Signature` → 返回 `redirect`；外部服务回调 `POST /api/site/payments/external/report`：断言过期时间戳（>300s）拒收 401、错签名拒收 401、合法签名自动落账 `paid` 并写流水与日志。
7. **资金安全 5 重防线真库测试**：
   - 假签名回调拒收 400 且订单仍 `pending`；
   - 金额篡改（订单 `10000` 分、回调 `1` 分）拒收 400 且订单仍 `pending`；
   - 同一成功回调连续重放 2 次，幂等只落账 1 次、不重复写入 `order_fees`；
   - 配置费率 `fee_rate_bps=340, fee_fixed_cents=30` 后回调成功，断言 `order_fees` 自动生成精确 `payment_fee`。
8. **全量测试与架构门禁**：
   - `go test ./internal/module/payment/... ./internal/module/cart/... ./public/test/payment/feature ./public/test/cart/feature ./public/test/order/feature` 全绿；
   - `TestModelDoesNotImportDTO`、`TestModelFileNaming`、`TestControllerBusinessStructsLiveInDTO`、`TestControllerHandlersStayOrchestrationOnly`、`TestControllerNoInfraImport`、`TestControllerNoPaginationMath`、`TestPageViewDTOGate`、`check-write-fields.sh`、`check-permission-gaps.sh`、`check-menu-page-binding.sh`、`TestServiceDBBoundaryGate`、`check-i18n-keys-seeded.sh`（本线零违规）全绿。
