# 邮件营销模块升级计划书（外包交付版）

- 适用仓库：`/home/sky/project/go/wp`，模块 `internal/module/mail`
- 规则源：仓库根 `AGENTS.md`（分层、取词、响应协议、门禁）。**乙方必须先通读，违反即验收不通过。**
- 参考实现（只读借鉴，不得整段拷贝，notifuse 有 LICENSING 限制）：
  - `/home/sky/project/go/notifuse`：队列/限速/熔断、条件树分群、服务商 webhook、退信分类、RFC 8058 退订
  - `/home/sky/project/go/crm`：发送风控纯函数、阶段「不可发原因」、默认拒绝的发送端口、HMAC 追踪
- 开发阶段不做兼容：旧形状有问题直接改，同步改调用方与测试，不留双轨与适配层。

---

## 0. 现状基线（甲方已核实）

| 项 | 现状 | 证据 |
|---|---|---|
| 追踪注入 | `InjectTracking` 已实现但**发送路径未调用**；当前输出相对路径 `/_t/o/`、`/_t/c/`，`shouldTrackLink` 缺 `/_t/u/` 且仅匹配相对前缀，`rewriteLinks` 仅匹配双引号 `href="` | `service/mail_tracking.go:86-155`；`mail_campaign.go`、`mail_template.go` 无调用 |
| 限速 | `rate_per_hour` 只存取 | `mail_account.go`，发送侧无引用 |
| 定时发送 | `scheduled_at` 无消费方 | `model/mail_marketing_model.go:161` |
| 退订头 | 无 `List-Unsubscribe` | 全模块无命中 |
| 投递商 | 仅 SMTP | `pkg/mailer/provider/smtp.go` |
| 退信/投诉 | 仅 SMTP 同步永久错误 | 无 webhook 入口 |
| 分群 | 仅 `tags text[]` | `mail_contacts`、`mail_campaigns.target_tags` |
| 入队错误 | `DispatchCampaign` 处调用 `enqueueMailSend(...)` 返回值被 `_ =` 丢弃（现状事实） | `mail_campaign.go:327` |
| 发送错误处理 | `handleMailSend` 与 `sendNowOutcome` 两套分支 | `mail_campaign.go:392/525` |
| 回复退出 | `OnEmailReplied` 无生产调用方（`OnEmailOpened`/`OnEmailClicked` 已在 `mail_tracking.go:259-265` 调用） | `mail_automation.go` |
| 邮件头队列载体 | `MailSendPayload` 无 `Headers` 字段，`sendNowOutcome` 也未透传 `Headers` | `mail_campaign.go:405/472` |
| Suppression 查询 | `SuppressedEmails` 不返回原因，无法对事务邮件放行 `unsubscribe` 同时拦 `hard_bounce`/`complaint` | `model/mail_account_model.go:402-426` |
| 自动化发信与日志 | `mail_automation.go:555` 调 `SendTemplate` 未传 `AccountID`，由 `mail_template.go:221-228` 回退 `DefaultAccount(transactional)`（属业务口径待定项，非技术缺陷）；`writeLog` 忽略 `ContactID`/`CampaignID`（确属技术缺陷） | `mail_automation.go:555`、`mail_template.go:221-228/263` |
| 固化统计口径 | `CampaignReport` 按 distinct 联系人统计，而 `EnsureCampaignTotals` 按原始事件数固化，180 天归档前后不一致 | `mail_campaign.go:654-662/806` |

---

## 1. 总体目标与范围

### 1.1 目标
让现有邮件功能**真正可用且合规**，再补齐分群、投递商、A/B、报表、模板能力。

### 1.2 里程碑总览

| 阶段 | 内容 | 建议工期 | 依赖 |
|---|---|---|---|
| M1 | 发送链路修复：统一发送出口、追踪注入、退订与头、入队错误处理 | 1.5 周 | 无 |
| M2 | 限速、定时发送、发送风控 | 1.5 周 | M1 |
| M3 | 投递商抽象 + SES/Mailgun 其一 + 入站 webhook + 退信分类 | 2 周 | M1 |
| M4 | 分群（条件树）+ 多列表/偏好中心 + double opt-in | 3 周 | M1 |
| M5 | 活动 A/B、回复/退订/分群自动化触发、机器人过滤 | 1.5 周 | M1、M3 |
| M6 | 模板增强：版本/乐观锁、变量选择器、预设库、动态商品块 | 2 周 | 无（可并行） |
| M7 | 报表与后台体验、域名认证引导 | 2 周 | M1~M3 |

**每个里程碑独立交付、独立验收。** 验收未过不得开始依赖它的下一阶段。

### 1.3 不做的事（明确排除）
- 不引入库级多租户（每租户一库）；沿用现有 RLS。
- 不把自动化触发器编译成 PG 触发器；继续应用层 `OnXxx` + 队列。
- 不引入外部 MQ；沿用 `pkg/queue`。
- 不做 SPA 迁移；不新增 Repository 层；不在 enums 登记界面 key。
- 不新增 jsonb 内嵌条目表达可查询数据（crm 反例）。

---

## 2. 通用约束（每个里程碑都适用）

### 2.1 分层（摘自 AGENTS.md，违反即返工）
- `model`：只做本模块表 CRUD、分页筛选、count。不写业务规则。
- `service`：业务规则、事务、聚合。**禁止**取词、拼界面文案、import templates/pkg/view。
- `inbound/http`：用 `binding.ParseForm/ParseJSON/ParseQuery`，禁止直接 `ShouldBind*`。
- `dto`：只含请求校验与 JSON 响应对象。
- 文案：模板里用全局 `t`/`tf`，key 为 ASCII 字母数字、首字符字母、长度 1–15、扁平。业务错误在 `enums` 声明（key + 状态码）。
- 跨模块走 `contract`。
- 表结构只改 `public/schema/tables/*.sql`，按 `-- @phase` 分段，**不写逐版本迁移链**。
- 新入口权限：`scripts/check-permission-gaps.sh` 只对 `/api/*`（不含 `/api/site/*` 与登录自助端点）对账：只有新增 `/api/*` 后台接口才在 `sys_permission` + `sys_casbin_rule` 各补一行，否则全部 403；根级访客端点（`/_t/*`、`/webhooks/*`）不走后台 Casbin，也不写入两张权限表。
- 路由不写权限码；MCP 入口用密钥鉴权。
- 裸 SQL 只减不增；JSON 只用 `pkg/jsonx`。
- 访客业务端点（`/_t/*` 追踪与退订、`/webhooks/*`、`/api/site/*`）必须在鉴权/CSRF 之前可识别，并按自身机制鉴权（token 签名、webhook 验签、访客会话）与限流 + 请求体上限保护。

### 2.2 每个 PR 的提交要求
1. 一个 PR 只对应一个任务编号（如 `M1-T3`），包含代码 + 测试 + 门禁结果截图/日志。
2. PR 描述必须有：改动文件清单、验收用例对应编号、已执行命令输出。
3. 必须通过：

```bash
go run ./cmd/assetbuild
go vet ./...
go test ./... -race
bash scripts/check-all.sh --with-db
```
4. 新增行为必须有测试；纯函数（风控、分类器、条件树编译）必须表驱动单测。
5. 不得修改 `AGENTS.md`、`public/test/architecture/**` 门禁，除非甲方书面同意。

### 2.3 测试位置
- 单元：与源码同目录 `_test.go`。
- 链路：`public/test/**` feature 测试。
- 页面渲染：`public/test/viewtest/`。

---

## 3. M1：发送链路修复（最高优先级）

### 目标
所有出站邮件走**同一个发送出口**；营销邮件都带追踪与退订；入队失败不再静默。

### M1-T1 统一发送出口
**现状**：实际入队调用只有**两条代码路径**——`DispatchCampaign`（`mail_campaign.go:327`）与 `SendTemplate`（`mail_template.go:234`），后者同时承接 `SendTransactional` 与自动化 `NodeTypeEmail`（`mail_automation.go:555`），逻辑上是三种业务来源。且 `MailSendPayload` 与 `sendNowOutcome` 均未传递 `Headers`，`writeLog` 忽略 `ContactID`/`CampaignID`；`mail_automation.go:555` 未传 `AccountID` 时按 `mail_template.go:221-228` 回退默认事务账号（因自动化也常用于订单通知等事务场景，账号归属属业务决策，非既定技术缺陷）。
**做法**：
1. 在 `service/` 新增 `mail_send.go`，定义内部方法：
   ```go
   // 输入：明确业务用途(marketing/transactional)、账号、联系人、模板渲染结果、来源(campaign/automation/transactional)、关联 ID
   func (s *Service) prepareOutbound(ctx, in OutboundInput) (OutboundMessage, error)
   func (s *Service) enqueueOutbound(ctx, logID uint64, ...) error
   ```
2. `OutboundInput` / `SendTemplateReq` **显式传业务用途（营销 vs 事务），不得只靠猜测**：
   - 活动固定为营销口径：未指定 `AccountID` 时默认取营销账号（`AccountPurposeMarketing`），日志落库 `ContactID`/`CampaignID`，注入追踪与退订。
   - `SendTransactional` 固定为事务口径：未指定 `AccountID` 时默认取事务账号（`AccountPurposeTransactional`），**不注入追踪像素与退订**、不加退订头。
   - 自动化 `NodeTypeEmail`：第一单只修 `writeLog` 落库 `ContactID`/`CampaignID`，**保持未传 `AccountID` 时现有的默认账号兜底不变**。由于默认回退 `DefaultAccount(transactional)`，**第一单自动化 `NodeTypeEmail` 未传 `AccountID` 时按 `transactional` 账号判定，默认不注入追踪与退订（仅在显式绑定 `marketing` 账号时注入）**；自动化是否应默认营销口径，随 M2 账号归属与限速策略一并定案（若甲方发包前书面确认「全部自动化均视为营销」，再按甲方口径切为默认营销账号）。
3. **Suppression 按原因改造**：在 `model/mail_account_model.go` 新增按原因过滤或返回原因映射的查询方法（替代单一 `SuppressedEmails` 布尔结果）：营销来源拦截全部原因；事务来源仅拦截 `hard_bounce`/`complaint`，放行 `unsubscribe`。
4. **Headers 贯穿队列与同步两条路径**：`MailSendPayload`（`mail_campaign.go:472`）新增 `Headers map[string]string`（`json:"headers,omitempty"`），`handleMailSend`（`mail_campaign.go:557`）与 `sendNowOutcome`（`mail_campaign.go:405`）透传至 `mailer.Message.Headers`（`pkg/mailer/provider/smtp.go:150` 已支持写出，补单测）。
5. **同步兜底边界**：`SendTemplate` 保留 `!queue.IsInited()` 时的同步兜底（保障无队列环境下注册验证、重置密码以及现有 mail feature 同步基线测试可用）；`DispatchCampaign` 禁止同步兜底。
6. `DispatchCampaign` 与 `SendTemplate` 全部改调统一出口；删除旧的重复组装与入队分支，不留双轨。

**验收**：
- 代码检索：`grep -rn 'enqueueMailSend(' internal/module/mail | grep -v 'func enqueueMailSend'` 确认 `service/mail_send.go` 之外无任何调用。
- 单测：覆盖活动（营销）、`SendTransactional`（事务）与自动化 `NodeTypeEmail`（分别测默认 `transactional` 不带追踪与显式 `marketing` 账号带追踪），断言营销类 HTML 含像素与重写链接、事务类不含；事务邮件放行 `unsubscribe` 但拦截 `hard_bounce`；自动化发信 `mail_logs` 正确写入 `contact_id`；`Headers` 经队列与同步两条路径均能落入 `mailer.Message.Headers`。

### M1-T2 追踪注入落地
**做法**：
1. 在 `prepareOutbound` 里仅对营销口径调用现有 `InjectTracking(html, TrackPayload{...})`。`TrackPayload` 需含 `LogID`、`CampaignID`（可空）、`ContactID`。**明确边界**：第一单自动化 `NodeTypeEmail` 未传 `AccountID` 时按实际 fallback 的 `transactional` 账号判定，不注入追踪（仅活动发信与显式绑定 `marketing` 账号的发送注入追踪）；自动化是否默认营销口径留到 M2 定案。
2. 站点基址复用 `pkg/seo.SiteBaseURL()`（读环境变量 `WP_SITE_BASE_URL`，进程级基址、非按工程），**不得硬编码域名**。`InjectTracking` 输出的打开像素与点击重写链接必须是绝对地址（`https://<站点>/_t/o/<token>.gif`、`https://<站点>/_t/c/<token>`）；基址缺失时营销发送返回明确错误。同步更新 `public/test/mail/feature/tracking_test.go`（测试中设置 `WP_SITE_BASE_URL`）。
3. 修 `rewriteLinks`（`mail_tracking.go:106`）：
   - 同时支持双引号、单引号、无引号 `href`，以及大小写不敏感 `HREF`。
   - **修复 `shouldTrackLink`（`mail_tracking.go:140`）bug**：把 `TrackUnsubscribePath`（`/_t/u/`）加入跳过清单，并解析绝对 URL 的 `Path` 检查 `/_t/c/`、`/_t/o/`、`/_t/u/` 前缀（防止绝对地址退订链接被改写为点击追踪）。
   - 继续跳过 `mailto:`、`tel:`、`sms:`、`cid:`、锚点、`{` 模板占位，仅追踪 `http://`/`https://`；`trackingHandle.Click`（`mail_tracking_handle.go:48`）补 `http://`/`https://` 协议校验防开放重定向。
4. 打开像素放在 `</body>` 前（大小写不敏感）；没有 `</body>` 时追加末尾。
5. **统一统计口径**：`CampaignReport`（`mail_campaign.go:806`）已按 `CountDistinctContactsByEvent` 去重统计“每联系人每活动一次”，但 `EnsureCampaignTotals`（`mail_campaign.go:654-662`）仍按 `CountEventsByType` 原始事件数固化，T2 必须同步将 `EnsureCampaignTotals` 改为按 `CountDistinctContactsByEvent` 固化，确保 180 天事件归档前后统计一致。

**验收**：
- 表驱动单测至少 13 例：双引号、单引号、无引号、大写 `HREF`、`mailto:`、锚点、重复链接、带 query、相对链接、无 `</body>`、含相对/绝对退订链接 `/_t/u/`（均不被改写）、非法协议。
- 手工：发一封测试活动，邮件源码中链接均为 `https://<站点>/_t/c/<token>`，像素为 `https://<站点>/_t/o/<token>.gif`，点击后 302 到原地址，`mail_campaign_events` 有记录。

### M1-T3 退订与 List-Unsubscribe
**做法**：
1. 营销邮件正文底部注入退订链接（绝对地址 `https://<站点>/_t/u/<token>`）：
   - **现状注意**：`internal/templates/fragment_render.go:53-67` 的 `RenderFragment` 执行时 `vars` 传 `nil`，而 `t` 不在全局函数表（`pkg/view/jet/funcs.go`）中，仅通过请求级 `VarMap` 注入，因此直接在 `RenderFragment` 片段里写 `{{ t(...) }}` 会在渲染时直接失败。
   - **唯一落地方案（不改 `pkg/view/jet`，不踩 `TestModulesDoNotTranslate` 门禁）**：在 `internal/templates/fragment_render.go`（共享渲染基础设施，已 import `go_wp/pkg/view/jet`）新增 `RenderFragmentForLang(name, lang string, data any) (string, error)`，内部用 `(jetpkg.RenderScope{Lang: lang, Translate: jetpkg.TranslateFunc(lang)}).VarMap()` 注入 `t` 与 `lang` 后执行；发送出口在渲染后注入点（与打开像素同源）调用 `templates.RenderFragmentForLang("mail_template_unsubscribe", localeOrDefault, view)` 渲染退订区块并插入 `</body>` 前（大小写不敏感；无 `</body>` 时追加末尾），模板作者无需写占位符（Go 不拼界面 HTML）。
   - **严禁**在 `internal/module/mail/**` 直接调用 `TranslateFunc`（会被 `public/test/architecture/presentation_owner_test.go` 的 `TestModulesDoNotTranslate` 拦住）；`mail/service` 只传入语言标识 `locale`（空则回退 `"zh-CN"`）与视图结构体。
   - 视图结构体 `TemplateUnsubscribeView` 放在 `internal/module/mail/dto/mail_template_resp.go`（参照同文件第 32 行 `TemplateDocumentView`），新增片段 `internal/templates/fragments/mail_template_unsubscribe.jet`（使用扁平短 key 如 `{{ t("mailUnsubLink", "退订此邮件") }}`），并在 `internal/templates/template_field_contract_test.go`（L108-L116）的静态列表中追加一行 `{"mail_template_unsubscribe.jet", maildto.TemplateUnsubscribeView{}}`。
   - **词库落库（必做，否则门禁必红）**：片段里新增的短 key（如 `mailUnsubLink`）会进入 `check-i18n-keys-seeded.sh`（`check-all.sh` 必跑项）扫描范围且不能用旧基线放行；必须同步在 `public/schema/tables/sys_i18n/mail.sql` 的 `-- @phase data` 段补齐 `zh-CN` 与 `en-US` 两行真实词条，id 从当前最大水位 `14374` 之后顺延取值，`category='mail'`、`remark` 注明来源片段（如 `fragments/mail_template_unsubscribe.jet`）。
2. 发送头增加（**本期只输出 URL 版头，不加 `mailto:`**——仓库无退订邮箱配置项，不做隐性扩容）：
   ```
   List-Unsubscribe: <https://<站点>/_t/u/<token>>
   List-Unsubscribe-Post: List-Unsubscribe=One-Click
   ```
3. `pkg/mailer` 的 `Message.Headers` 已存在，由 SMTP provider（`pkg/mailer/provider/smtp.go:150`）写出；结合 M1-T1 的队列与同步透传，补测试保证两个头实际写出。
4. 现状 `GET /_t/u/:token`（`mail_tracking_handle.go:61-74`）为直接退订并渲染成功页，**M1-T3 保留 GET 现有行为**（确认页/偏好中心留 M4）；新增 **`POST /_t/u/:token`** 处理 RFC 8058 One-Click（校验请求体含 `List-Unsubscribe=One-Click`，直接退订，返回 200）。
5. `POST /_t/u/:token` 挂在根路由 `setupMailTrackingRoutes`（`mail_router.go:165`），属访客业务端点：token 验签 + 限流 + 请求体上限，**免登录、免 CSRF、不走后台 Casbin，也不写入 `sys_permission`/`sys_casbin_rule`**。
6. 退订动作：联系人置 `unsubscribed`，写 `mail_suppressions(reason=unsubscribe)`，写事件。退订触发自动化 `OnContactUnsubscribed` 留到 M5-T2，T3 不加空钩子。

**验收**：
- 用 `curl -X POST -d 'List-Unsubscribe=One-Click' <站点>/_t/u/<token>` 返回 200，联系人状态变为 `unsubscribed`，`mail_suppressions` 与 `mail_campaign_events` 均有记录；缺少 One-Click 参数或篡改 token 返回 4xx，不泄漏内部信息。
- 抓取 SMTP 发出的原始邮件（测试用 mock sender，分别走队列与同步两条路径），均含 `List-Unsubscribe` 与 `List-Unsubscribe-Post` 两个头。

### M1-T4 统一错误分类与重试
**做法**：
1. 新增 `service/mail_send_error.go`：
   ```go
   type SendOutcome int // Success / Temporary / Permanent / Suppressed / RateLimited
   func classifySendError(err error) (SendOutcome, string /*kind*/)
   ```
   分类依据 SMTP 响应码：4xx→Temporary；5xx 且含用户不存在类→Permanent；5xx 内容/策略拒绝→Permanent 但不计 hard_bounce（见 M3 退信三分类，此处先预留 `BounceClass`）。
2. 合并 `handleMailSend` 与 `sendNowOutcome` 的重复分支，只保留一份处理：
   - Success：`mail_logs.status=sent`，记 `provider_msg_id`。
   - Temporary：返回错误交给队列重试（MaxRetry 3），更新 `retry_count`。
   - Permanent：`status=failed` + `error_kind`；hard bounce 写 suppression，联系人置 bounced。
3. 重试耗尽后日志必须落为 `failed`，不得停留 `pending`。

**验收**：表驱动测试覆盖各 SMTP 码；断言重试耗尽后 `mail_logs.status=failed`。

### M1-T5 入队失败处理与站点配置
**做法**：
1. 区分两类队列语义（承接 T1 统一出口）：
   - `DispatchCampaign`：`enqueueMailSend` 返回任何错误（含队列未初始化 `!queue.IsInited()`）均把对应 `mail_logs` 置 `failed`、`error_kind=enqueue` 并累计活动失败计数；**禁止 `_ =` 吞错、禁止同步兜底**。
   - `SendTemplate`：`!queue.IsInited()` 时**保留同步兜底**（保障注册验证、重置密码在无队列环境下可用）；当 `queue.IsInited()` 为真但 `Enqueue` 报错时，置 `mail_logs` 为 `failed`（`error_kind=enqueue`）并返回错误，不得静默吞错或隐式兜底。
2. 追踪/退订基础 URL：复用 `pkg/seo.SiteBaseURL()`（环境变量 `WP_SITE_BASE_URL`，进程级基址、非按工程）；缺失时营销发送拒绝并报业务错误（在 `enums` 声明 key + 状态码，如 `MailErrNoBaseURL`，经 Jet 错误模板展示）。

**验收**：
- 单测模拟队列返回错误，断言 `DispatchCampaign` 日志 `failed`、活动失败计数 +1，且 `SendTemplate` 在 `queue.IsInited()` 为真时返回错误而非静默吞错；同时保留 `!queue.IsInited()` 下事务邮件同步发送通过的用例。
- 未配置 `WP_SITE_BASE_URL` 时启动营销活动返回 4xx 业务错误，页面经 Jet 错误模板展示。

### M1 完成定义
五项任务（T1~T5）全部合入，且：发一封测试活动 → 邮件含绝对地址像素（`https://<站点>/_t/o/<token>.gif`）、绝对地址重写链接（`https://<站点>/_t/c/<token>`）、退订链接（`https://<站点>/_t/u/<token>`）与 `List-Unsubscribe` 头；打开、点击、退订均产生事件与状态变化；`grep` 确认无 `_ = enqueueMailSend`。

---

## 4. M2：限速、定时发送、发送风控

### M2-T1 账号级限速
**参考**：notifuse `service/queue/rate_limiter.go`（令牌桶，按集成限速）。
**做法**：
1. 新增 `service/mail_ratelimit.go`：按 `account_id` 的令牌桶，速率 = `rate_per_hour/3600`/秒，burst 取 `min(10, rate_per_hour)`；`rate_per_hour=0` 表示不限。
2. 多实例部署要正确：限速状态存 Redis（`pkg/cache` 已有则复用；没有则用 DB 按小时窗口计数 `mail_logs` 中该账号近 1 小时 sent 数，**走索引**，必要时在 schema 加 `(account_id, sent_at)` 索引）。二选一并在 PR 说明理由。
3. 发送 handler 取令牌失败时**不算失败**：返回延迟重新入队（`EnqueueAt` 延后到下一个可用时刻），`retry_count` 不增加。
4. 优先级：事务邮件不受营销限速约束（按 purpose 区分账号即可）；自动化 `NodeTypeEmail` 的营销/事务账号归属口径在本阶段与限速策略一并定案。

**验收**：
- 单测：账号限速 60/h，连续发 100 封，1 小时窗口内实际 sent ≤ 60，其余被延后而非失败。
- 压测说明：1 万联系人活动，不得一次性全部变成 SMTP 并发。

### M2-T2 定时发送
**做法**：
1. 活动状态机新增 `scheduled`（`mail_campaigns.status`，改 `public/schema/tables/mail_campaigns.sql` 的约束；同步 enums、dto、模板徽标）。
2. 启动页增加「立即发送 / 定时发送」，定时需选时间与时区（时区取项目时区 `pkg/utils/sitetz`）。
3. 新增周期任务 `mail.campaign_schedule`（复用 `inbound/tasks` 注册方式，参照 `mail.automation`）：每分钟扫描 `status=scheduled AND scheduled_at<=now()`，**用 `UPDATE ... WHERE status='scheduled' ... RETURNING` 原子抢占**，再入队 `mail:campaign_dispatch`，保证多实例不重复。
4. 允许取消定时（scheduled→draft），不允许修改已 sending 的活动内容。
5. 定时到点时重新校验：账号可用、模板可渲染、目标人数 > 0，失败置 `failed` 并写原因。

**验收**：
- 单测：并发两个调度器抢同一活动，仅一个成功入队。
- 手工：设 2 分钟后发送，到点自动开始；取消后不发送。

### M2-T3 发送风控
**参考**：crm `service/logic.go` 的 `CheckRisk`（纯函数）与 `IsDuplicate`。
**做法**：
1. 新增 `service/mail_risk.go`，**纯函数**：
   ```go
   type RiskInput struct { SentToday, Bounced24h, Sent24h int; LastSentToDomain time.Time; Now time.Time; Policy RiskPolicy }
   func CheckRisk(in RiskInput) RiskDecision // Allow / Deny + Reason key
   ```
2. 规则：退信率超阈值熔断（默认 5%，最小样本量 50）；账号日限；同收件域最小间隔（营销默认 0，可配）；去重 key = `account|to|NormalizeSubject`（去 Re:/Fwd:、小写），窗口默认 10 分钟。
3. **阈值可配置**：`mail_accounts` 增加列 `daily_limit`、`bounce_break_pct`、`domain_gap_sec`（0=不启用）；账号表单页增加输入项（Jet 取词）。不得像 crm 写死常量。
4. 统计用聚合 SQL（count + 条件），**不得全量拉日志到内存**。
5. 熔断后账号 `status` 置 `paused`，原因写 `last_check_*`；后台账号页展示原因，需人工恢复。
6. 被拦截的邮件日志置 `failed`，`error_kind` 为风控原因，**Reason 只存 key**，文案在模板取词。

**验收**：`CheckRisk` 表驱动测试 ≥ 15 例（边界：样本不足不熔断、刚好阈值、跨零点、域名大小写）。

### M2 完成定义
限速、定时、风控均有自动化测试；手工演示：设账号 30/h，发 100 人活动，分批发出；定时与取消各演示一次。

---

## 5. M3：投递商抽象与入站 Webhook

### M3-T1 Provider 接口
**做法**：
1. 现有 `pkg/mailer/provider/provider.go` 先阅读，抽出：
   ```go
   type Sender interface { Send(ctx, Message) (providerMsgID string, err error) }
   type EventParser interface {
       Verify(r *http.Request, body []byte, secret string) error
       Parse(body []byte) ([]Event, error) // 统一事件
   }
   type Event struct { Type; Email; ProviderMsgID; At; BounceClass; Reason; RawKind string }
   ```
2. `pkg/` 内不得 import `internal/**`。
3. SMTP provider 保持，改为实现新接口，补测试。

### M3-T2 新增一个 API 投递商（二选一：AWS SES 或 Mailgun，乙方报价时说明）
**做法**：
1. 新增 `pkg/mailer/provider/ses.go`（或 `mailgun.go`），含：发送、凭据校验（对应账号页「测试连接」）、`EventParser`。
2. 账号表单按 provider 切换字段（Jet 条件渲染）；密钥继续加密存 `password_cipher`，新增 `config_cipher`（或 jsonb 加密）存额外参数（region、domain、webhook secret）。结构改 `mail_accounts.sql`。
3. 错误分类：每家厂商一个 `classify*Error`（参考 notifuse `pkg/emailerror/`），映射到 M1-T4 的 `SendOutcome`。
4. 集成测试用 `httptest` 模拟厂商 API，**不得在 CI 调真实厂商**；另附一份手工联调清单（见 §11）。

### M3-T3 入站 webhook
**参考**：notifuse `inbound_webhook_event_handler.go`。
**做法**：
1. 路由 `POST /webhooks/mail/:accountToken`（访客业务端点：不走登录、不走 CSRF，走验签 + 限流 + 请求体上限）。`accountToken` 是随机不可猜串，存账号表，用于定位账号，**不得暴露自增 ID**。
2. 流程：定位账号 → `Verify`（Mailgun HMAC、SNS 签名证书校验等，**验签失败返回 401 且不写库**）→ `Parse` → 事件入队 `mail:provider_event`（异步落库，响应尽快 200）。
3. 事件幂等：以 `(provider, provider_event_id)` 唯一约束去重，重复推送不重复处理。新增表 `mail_provider_events`（一表一文件）。
4. 事件处理：
   - delivered：`mail_logs.status=delivered`（新增状态），写 `delivered_at`。
   - bounce：按 §M3-T4 分类。
   - complaint：联系人 `complained`，写 suppression(reason=complaint)，停止其自动化 run。
5. 若厂商支持，增加「自动注册回调」按钮；否则文档写明手动配置步骤（页面提供复制回调地址）。

### M3-T4 退信三分类
**参考**：notifuse `domain/bounce_classification.go`。
**做法**：
1. `BounceClass`：`Hard`（立即 bounced + suppression）、`SoftCount`（累计，7 天内 ≥3 次转 bounced）、`SoftIgnore`（邮箱满、内容过大、策略拒绝，不归咎收件人）。未知默认 SoftCount。
2. `mail_contacts` 增加 `soft_bounce_count`、`soft_bounce_at`（或用事件表聚合，二选一并说明）。
3. 映射表做成纯函数 + 表驱动测试，每家厂商 ≥ 10 例真实错误样本。

### M3 完成定义
- httptest 模拟 delivered/bounce/complaint/重复推送/验签失败五种情形全部通过。
- 联调：真实厂商沙箱账号发信，页面可见 delivered；人为发到不存在地址，收到 bounce 并联系人置 bounced。

---

## 6. M4：分群、多列表、偏好中心、double opt-in

### M4-T1 条件树模型（核心，先评审再开发）
**参考**：notifuse `domain/segment.go`、`tree.go`、`service/query_builder.go`。
**做法**：
1. **先交设计文档**（甲方评审通过后再编码），内容：条件树 JSON schema、可用字段白名单、操作符、编译后的 SQL 形态、性能预期。
2. 树结构：
   ```json
   {"op":"and","children":[
     {"field":"tags","cmp":"contains","value":"vip"},
     {"field":"status","cmp":"eq","value":"subscribed"},
     {"field":"attr.country","cmp":"eq","value":"CN"},
     {"field":"event.open","cmp":"within_days","value":30},
     {"op":"or","children":[...]}
   ]}
   ```
3. 字段白名单：`status`、`tags`、`source`、`subscribed_at`、`last_activity_at`、`attr.*`（限定键名正则）、事件类（open/click 在 N 天内次数）、列表成员关系。
4. **编译规则**：只生成参数化 SQL（GORM 条件与参数），键名走正则 + 白名单，**禁止字符串拼值**；深度上限 5、节点数上限 50。
5. 编译器放 `service/mail_segment_query.go`，model 层只接收「已编译条件」执行 count/分页（遵守 model 不含业务规则；编译产物是 service 交给 model 的筛选对象）。
6. 同一份条件树同时用于：分群、自动化 `filter` 节点、活动选人（统一，**不要做第二套条件模型**）。自动化现有结构化条件向条件树迁移，旧形状直接删。

### M4-T2 分群表与管理页
**做法**：
1. 新表 `mail_segments`：name、condition_json(jsonb，仅存树，不存结果)、status、member_count、counted_at、project_id。
2. 页面：列表、新建/编辑（条件构建器，Jet+原生 JS，每行「字段/操作符/值」，可嵌套，实时「预览人数」走 HTMX 局部请求）、删除。
3. 「预览人数」限流并设置 3 秒语句超时。
4. 活动表单「目标」改为：选分群（或临时条件），**替代 `target_tags`**。`mail_campaigns` 改列 `segment_id`；旧 `target_tags` 删除，现有数据在 schema 的 data 段无需迁移（开发阶段不做兼容，由甲方确认）。
5. 活动启动时**快照受众**：写 `mail_campaign_recipients`（campaign_id、contact_id、status），保证发送期间分群变化不影响本次，也方便统计。

### M4-T3 多列表与订阅关系
**做法**：
1. 新表 `mail_lists`（name、description、double_opt_in、is_public）、`mail_list_members`（list_id、contact_id、status: pending/active/unsubscribed/bounced/complained、subscribed_at、unsubscribed_at）。
2. 退订语义：订阅者可「退订某个列表」或「全部退订」；全部退订 = suppression。活动选择列表时只给该列表 active 成员发。
3. CSV 导入可选择目标列表。
4. 迁移现有联系人：现有 `subscribed` 联系人归入默认列表 `default`（schema data 段处理，说明做法）。

### M4-T4 偏好中心与 double opt-in
**做法**：
1. 访客页 `GET /_t/p/:token`：展示该联系人所属公共列表，可勾选订阅/退订；POST 保存（HTMX 局部更新，Jet 取词，token 验签 + 限流 + CSRF 视路由声明）。
2. 公共订阅表单接口（站点前台可嵌入）：`POST /api/site/mail/subscribe`（访客面，无会话依赖；服务层强制验证码 + IP 限流 + 请求体上限，Cloudflare/验证码按现有 `pkg/captcha`）。
3. double opt-in：列表开启时订阅状态为 `pending`，发送确认邮件（事务类、带签名确认链接 `/_t/v/:token`），点击后变 `active`。token 24 小时过期。
4. 记录同意来源（`consent_source`）、IP、时间。

### M4-T5 GDPR 基础
1. 后台联系人详情「导出个人数据」（JSON 下载）与「彻底删除」（保留 suppression 的哈希邮箱以防再发）。
2. 删除需二次确认与审计日志（沿用现有审计机制）。

### M4 完成定义
- 条件树编译单测 ≥ 30 例，含注入尝试（恶意字段名、超深树、超长值）全部被拒。
- 分群预览 10 万联系人在 3 秒内返回（需索引方案，PR 附 `EXPLAIN`）。
- double opt-in、偏好中心、全部退订端到端演示。

---

## 7. M5：活动 A/B、事件触发、机器人过滤

### M5-T1 活动 A/B
**参考**：notifuse `BroadcastTestSettings`；wp 自动化 `ab_test` 节点。
**做法**：
1. `mail_campaigns` 增加 `ab_enabled`、`ab_sample_pct`（1–50）、`ab_wait_hours`、`ab_metric`（open/click）、`ab_auto_winner`。
2. 新表 `mail_campaign_variants`（campaign_id、label、subject、template_id、sent/open/click 计数）。上限 4 个变体。
3. 流程状态：`testing` → `test_completed` → `winner_selected` → `sending`。样本按 contact_id 哈希确定性分桶，**不得随机，保证可复现**。
4. 到点由调度任务统计指标，自动选胜者或等待人工选择，再发送剩余受众。
5. 报表分变体展示。

### M5-T2 补齐自动化触发
1. 打开/点击：`OnEmailOpened` 与 `OnEmailClicked` 已在 `handleTrackEvent`（`mail_tracking.go:259-265`）调用；补齐端到端测试，并修正 `mail_tracking.go:259` `NewService(db, "")` 传入空 `cipherSecret` 的隐患。
2. 回复：M3 的入站解析若支持收件回复（SES/Mailgun inbound），调用 `OnEmailReplied`，并实现 `exit_on_reply`：发送前守卫检查（参考 notifuse 的“即刻守卫”）。若本期不接入站回复，必须在 PR 中把 `exit_on_reply` 选项从界面与定义里**移除**，不留死路径。
3. 新增触发：`contact_unsubscribed`、`segment_joined`（分群成员变化检测，先做定时扫描，每 10 分钟，仅对被自动化引用的分群）。
4. 触发防环：自动化不得因 `email_sent/delivered` 触发（与 notifuse 注释一致）。

### M5-T3 机器人过滤
1. 追踪端点识别 User-Agent（常见邮件安全扫描、Apple Mail Privacy Proxy、Gmail 代理）；点击在邮件发出 3 秒内发生视为机器人。
2. 事件表加 `is_bot bool`；统计默认排除，页面可切换显示。
3. 过滤规则是纯函数 + 表驱动测试。

### M5 完成定义
A/B 端到端（含自动选胜者）、点击触发自动化、机器人事件被标记且不计入默认统计。

---

## 8. M6：模板增强

### M6-T1 版本与乐观锁
1. `mail_templates` 增加 `version bigint`，每次保存 +1；保存请求携带 `base_version`，不一致返回 409（业务错误 key），编辑页提示刷新。
2. 新表 `mail_template_versions` 保留最近 20 个历史版本（body_json），编辑页提供「回滚到某版本」。

### M6-T2 变量选择器
1. 后端提供「可用变量目录」（联系人字段、`attr.*` 已出现的键、系统变量 `unsubscribe_url`、`preview_url`），经 JSON 数据接口给编辑器。
2. 编辑器属性面板文本框旁增加「插入变量」下拉；模板 `variables` 自动由正文解析得出，不再手输。
3. 缺失变量处理：预览时用样例值，正式发送时缺失变量**留空并记日志**，不得输出 `<no value>`。

### M6-T3 预设库与可复用块
1. 内置 8 套预设（欢迎、促销、新品、订单确认、弃购提醒、月报、活动邀请、简约通知），以 `body_json` 形式存在 schema data 段或模板资产，新建模板时可选。
2. 「可复用块」：新表 `mail_template_blocks`，编辑器可把选中节点保存为块、在别的模板插入（插入为拷贝，非引用，保证确定性构建）。

### M6-T4 新增块类型
列表、两列图文、视频封面（链接图）、倒计时图（先做服务端生成图占位，可选）、**商品卡片**。
- 商品卡片：编辑器选择商品 → 块里存商品 ID；编译期通过 `contract` 读口（product 模块提供只读端口，在组合根接线）取标题、价格、图片、链接，写入编译产物。引擎不得直接 import product 包（AGENTS.md 不变量 9）。
- 价格显示格式调用 `money.*` 模板侧函数。

### M6-T5 其他
- 多语言回退：`(key, locale)` 查不到时按 联系人语言 → 项目默认语言 → 通用，三级回退，补测试。
- `raw` 块 HTML 净化：保存时使用白名单净化（去 script、事件属性、`javascript:`），补测试。
- 模板预览支持「选一个联系人渲染」与「桌面/手机宽度切换」；增加「发送测试邮件到我的邮箱」。

### M6 完成定义
所有新增块有编译单测与「确定性」测试（同输入两次编译字节一致，AGENTS.md 不变量 5）。

---

## 9. M7：报表、后台体验、域名认证

### M7-T1 全局仪表盘
1. 页面 `mail` 总览增加：近 30 天发送量、送达率、打开率、点击率、退订率、退信率、投诉率趋势（按日）。
2. **聚合口径统一**：同屏数字回答同一批行时，筛选条件抽成共享常量；多序列共用横轴，聚合粒度由调用方统一传；日期桶用 `AT TIME ZONE 'UTC'`（AGENTS.md 聚合口径）。
3. 后端交事实（日期桶、计数），**图表、徽标、百分比格式在模板侧**，Go 不拼成品句。
4. 活动详情：漏斗（发送→送达→打开→点击→退订）、链接点击排行、失败原因分布、变体对比。

### M7-T2 账号健康看板
展示每个账号：近 7 天退信率、投诉率、日用量/日限、限速剩余、熔断状态、最近一次连接检测。

### M7-T3 域名认证引导
**参考**：crm `EmailDomainAuthentication`。
1. 账号页输入发信域名后，后端用 `net` DNS 查询检查 SPF、DKIM（用户输入 selector）、DMARC，返回逐项结果事实（通过/缺失/不合规），模板取词给出修复建议文案。
2. DNS 查询限超时 3 秒，限流，禁止对内网地址解析结果发起后续请求。
3. 活动启动前若营销账号域名认证未通过，给出**非阻断警告**。

### M7-T4 体验优化
1. 每个「不可操作」状态都展示原因与下一步（借鉴 crm：`CanSend`/`BlockReason`）：如活动不能启动的原因列表（无模板、无受众、账号暂停、无站点域名）。
2. 每页一个主操作按钮；长列表分页与空态使用现有 `pagination.*` 与空态约定。
3. 活动发送中进度条：HTMX 轮询局部区域（间隔 3 秒，完成后停止轮询）。
4. 自动化画布：运行统计叠加到节点（每个节点显示进入/完成/失败人数）；补节点右键菜单快捷键提示。

### M7 完成定义
仪表盘各数字与活动详情页同口径可互相对账（验收时抽 3 个活动手工比对）。

---

## 10. 数据库变更汇总（乙方须据此改 `public/schema/tables`）

| 表 | 变更 |
|---|---|
| `mail_accounts` | 新增 `daily_limit`、`bounce_break_pct`、`domain_gap_sec`、`config_cipher`、`webhook_token`；status 增 paused 原因 |
| `mail_campaigns` | status 增 `scheduled/testing/test_completed/winner_selected`；新增 `segment_id`、A/B 列；删除 `target_tags` |
| `mail_logs` | status 增 `delivered`；新增 `delivered_at`；索引 `(account_id, sent_at)` |
| `mail_campaign_events` | 新增 `is_bot` |
| `mail_contacts` | 新增 `soft_bounce_count/at` |
| 新表 | `mail_segments`、`mail_lists`、`mail_list_members`、`mail_campaign_recipients`、`mail_campaign_variants`、`mail_provider_events`、`mail_template_versions`、`mail_template_blocks` |
| `mail_templates` | 新增 `version` |

要求：一表一文件；`-- @phase` 分段；索引、外键、注释齐全；主键 bigint identity（内部流水）；时间列用 `create_time/update_time`、业务时刻 `*_at`，`timestamptz`；软删除 `deleted_at`；所有表带 project 维度并纳入 RLS（对照现有 mail 表写法）。

---

## 11. 验收流程（甲方侧）

### 11.1 每个里程碑的验收步骤
1. 乙方提交里程碑 PR 合集 + 《验收报告》（对照本计划每项任务的“验收”条款，逐条贴证据）。
2. 甲方执行：
   ```bash
   git fetch && git checkout <分支>
   go run ./cmd/assetbuild && go vet ./... && go test ./... -race
   bash scripts/check-all.sh --with-db
   ```
3. 甲方抽检：架构扫描（分层、取词、裸 SQL、JSON 入口）、权限缺口脚本、手工演示脚本。
4. 结论三档：通过 / 带条件通过（限期修复清单）/ 不通过（返工）。

### 11.2 一票否决项
- 在 service/dto/model 取词，或在 Go 里拼界面 HTML/属性。
- 直接调用 `ShouldBind*`。
- 新增裸 SQL 或直接用 `encoding/json`。
- 新增逐版本迁移链、兼容别名、双轨实现。
- 跨模块直连别人的表或 import 别人的 service/model。
- 门禁脚本失败，或修改门禁以通过。
- 静默吞错（`_ =` 丢弃入队/落库错误）。
- 访客端点缺验签、限流或请求体上限。

### 11.3 联调清单（需甲方提供沙箱凭据）
- 一个 SMTP 测试账号；一个 SES 或 Mailgun 沙箱账号（含已验证域名、可达的公网回调地址或隧道）。
- 三个测试收件邮箱（Gmail、Outlook、企业邮箱）验证 List-Unsubscribe 与渲染。

### 11.4 回归基线（M0：核验、缺口补齐与明确新增）
每个里程碑结束必须保证原有功能不退化：联系人 CSV 导入、活动发送、自动化运行、模板编辑器撤销/重做、事务邮件（注册/重置密码）。

- **关键基线事实**：现有 mail feature 测试**全部不初始化队列**（`newFixture` 在 `public/test/mail/feature/contact_import_test.go:26-37` 只调用 `NewService(db, secret)`，无 `queue.Init`），现有发送测试走的是 `!queue.IsInited()` 同步兜底主路径——因此 M1 保留 `!queue.IsInited()` 同步兜底是在保基线主路径，而非小众开关。
- **已有现成覆盖（先跑通出基线报告，不按重写计价）**：
  - `public/test/mail/feature/contact_import_test.go`、`contact_import_batching_test.go`（联系人 CSV 导入）
  - `public/test/mail/feature/campaign_test.go`（活动发送）
  - `public/test/mail/feature/automation_test.go`（自动化结构与流程运行）
  - `public/test/mail/feature/tracking_test.go`（追踪与退订基础）
  - `public/test/user/feature/user_register_test.go`、`user_password_reset_test.go`（注册与重置密码事务邮件）
- **覆盖为零的明确新增项（单独计价）**：
  - 自动化 `NodeTypeEmail` 真实发信用例（现有 `automation_nodes_test.go` 不建发信账号、无真实发信用例），以及队列开启状态下 `DispatchCampaign`/`SendTemplate` 的异步路径测试、模板编辑器端到端回归边界。
- 乙方在 M0 先跑通既有测试并提交《基线核验报告》，再补齐上述缺口与新增项并先行合入。

---

## 12. 风险与对策

| 风险 | 对策 |
|---|---|
| 厂商 webhook 格式变化 | 解析器用真实样本做固定测试，保留原始 payload 到事件表（限长度） |
| 分群查询慢 | 设计评审时必须附索引方案与 EXPLAIN；预览语句超时 |
| 限速在多实例下失准 | M2-T1 要求共享状态实现并给并发测试 |
| 追踪像素导致垃圾邮件判定 | 退订头 + 域名认证检查 + 机器人过滤；活动前警告 |
| 乙方不熟悉本仓规则 | 开工前 1 天只读 `AGENTS.md`、`internal/module/CLAUDE.md`、`internal/templates/CLAUDE.md` 并书面答疑 |
| 范围蔓延 | 变更一律走书面变更单，未经确认不做 §1.3 排除项 |

---

## 13. 乙方交付物清单

1. 代码（按任务编号的 PR）。
2. 每里程碑《验收报告》（含命令输出与手工演示录屏）。
3. M4-T1 条件树设计文档（评审后才可编码）。
4. 更新后的 `public/schema/tables/*.sql`、`sys_permission`/`sys_casbin_rule` 数据行、词库（UI key 直接写 Jet，业务错误 key 在 enums 声明并补词库中英文）。
5. 运维说明：webhook 配置步骤、DNS 记录示例、限速与风控参数建议值。

## 14. 建议执行顺序

M1 → M2 →（M3 与 M6 并行）→ M4 → M5 → M7。
最小可用版本：**M1 + M2** 完成即可正式对外发营销邮件；M3 完成后具备生产级投递反馈；M4~M7 为体系化增强。

---

## 附录 A：第一单任务包（M0 + M1-T1~T3）

**定位**：不改表结构、不引入外部依赖与厂商联调；先把发送出口、追踪注入、退订头打通并建立基线，便于小 PR 审查与试合作。建议工期：1～1.5 周。

### A.1 包含任务与顺序（严禁合并成一个大 PR）
1. **PR-1：M0 回归基线核验与补齐**（见 §11.4）
   - 先跑通既有测试（注意现有 mail feature 测试不初始化队列、全走同步兜底主路径）：`public/test/mail/feature/{contact_import_test.go,contact_import_batching_test.go,campaign_test.go,automation_test.go,tracking_test.go}`、`public/test/user/feature/{user_register_test.go,user_password_reset_test.go}` 及现有门禁。
   - 提交《基线核验报告》；**明确区分**：活动/导入/注册重置密码已有覆盖不重写，自动化 `NodeTypeEmail` 真发信（`automation_nodes_test.go` 无建账号与真发信覆盖）及队列异步发信边界属新增项；**PR-1 验收合入后才可开始 T1**。
2. **PR-2：M1-T1 统一发送出口**
   - `DispatchCampaign`（`mail_campaign.go:327`）与 `SendTemplate`（`mail_template.go:234`，含自动化 `NodeTypeEmail` at `mail_automation.go:555` 与 `SendTransactional`）收敛到统一发送出口 `service/mail_send.go`。
   - 显式传入营销 vs 事务用途；**第一单只修 `writeLog` 落库 `contact_id`/`campaign_id`，自动化未传 `AccountID` 时的默认账号兜底保持不变**。由于默认回退 `DefaultAccount(transactional)`，**第一单自动化 `NodeTypeEmail` 未传 `AccountID` 时按 `transactional` 账号判定，默认不注入追踪与退订（仅在显式绑定 `marketing` 账号时注入）**；自动化默认账号归属留 M2 与限速一并定案（除非甲方发包前书面指定全部视为营销）。
   - 改造 `SuppressedEmails`（`model/mail_account_model.go:402-426`）：营销拦全部原因，事务仅拦 `hard_bounce`/`complaint`、放行 `unsubscribe`。
   - `MailSendPayload` 新增 `Headers map[string]string`，`handleMailSend` 与 `sendNowOutcome` 透传至 `mailer.Message.Headers`。
   - `SendTemplate` 保留 `!queue.IsInited()` 同步兜底，保证无队列下注册/重置密码及现有同步基线测试可用；`DispatchCampaign` 禁止同步兜底。
3. **PR-3：M1-T2 追踪注入落地**
   - 统一出口里仅对营销口径调用 `InjectTracking`（**第一单自动化 `NodeTypeEmail` 未传 `AccountID` 时按 fallback 的 `transactional` 账号判定，不注入追踪；仅活动与显式 `marketing` 账号注入**）。
   - 站点基址调用 `pkg/seo.SiteBaseURL()`（读 `WP_SITE_BASE_URL`，进程级基址）；输出绝对地址 `https://<站点>/_t/o/<token>.gif`、`https://<站点>/_t/c/<token>`；缺失基址时营销发送返回明确错误（先返回明确错误，完整 `enums` 业务错误 key 规范化可在第二单 T5 收口，或按现有 `enums` 写法直接补齐）。同步更新 `public/test/mail/feature/tracking_test.go`。
   - `rewriteLinks` 支持双引号、单引号、无引号与大小写 `HREF`；`shouldTrackLink` 补 `/_t/u/` 并校验绝对 URL 的 `Path`；`trackingHandle.Click` 补 `http://`/`https://` 校验防开放重定向。
   - 同步修正 `EnsureCampaignTotals`（`mail_campaign.go:654-662`），与 `CampaignReport` 一致按 `CountDistinctContactsByEvent` 固化，防止 180 天归档前后数据不一致。
4. **PR-4：M1-T3 退订与 List-Unsubscribe**
   - **唯一注入方式**：在 `internal/templates/fragment_render.go` 新增 `RenderFragmentForLang(name, lang string, data any)`（注入 `RenderScope.VarMap()` 的 `t` 与 `lang`；**严禁**在 `internal/module/mail/**` 直接调用 `TranslateFunc`）；营销正文在渲染后注入点（与打开像素同源）调用 `templates.RenderFragmentForLang("mail_template_unsubscribe", localeOrDefault, view)` 渲染退订区块并插入 `</body>` 前（无 `</body>` 时追加末尾），含绝对地址退订链接 `https://<站点>/_t/u/<token>`。视图结构体 `TemplateUnsubscribeView` 放 `internal/module/mail/dto/mail_template_resp.go`（参照 `TemplateDocumentView`），新增片段 `internal/templates/fragments/mail_template_unsubscribe.jet`，并在 `internal/templates/template_field_contract_test.go` 静态列表追加登记。
   - **词库落库**：片段新增的 `mailUnsubLink` 等短 key 必须同步在 `public/schema/tables/sys_i18n/mail.sql` 的 `-- @phase data` 段补 `zh-CN` 与 `en-US` 两行（id 从 `14374` 之后顺延、`category='mail'`、`remark` 注明来源片段），否则会被 `check-i18n-keys-seeded.sh`（`check-all.sh` 内）直接拦住。
   - 写出两个发送头（**本期只出 URL 版，不出 `mailto:`**）：
     - `List-Unsubscribe: <https://<站点>/_t/u/<token>>`
     - `List-Unsubscribe-Post: List-Unsubscribe=One-Click`
   - 保留 `GET /_t/u/:token` 现有直接退订行为；新增 `POST /_t/u/:token` 挂在根路由 `setupMailTrackingRoutes`，校验 `List-Unsubscribe=One-Click` 返回 200，免登录、免 CSRF、**不写入** `sys_permission`/`sys_casbin_rule`，补限流与请求体上限。

### A.2 明确不在第一单范围内的项
- **M1-T4**（统一发送错误分类与重试分支合并）→ 放第二单（与 T1 同区代码，避免 PR 过大）。
- **M1-T5 剩余项**（`DispatchCampaign` 入队报错标 `failed` 与完整枚举错误码收口，以及 T2/T3 未用到的部分）→ 放第二单。
- 自动化 `NodeTypeEmail` 默认账号归属口径调整（留 M2 与限速一并定案，除非甲方发包前书面指定）。
- `List-Unsubscribe` 的 `mailto:` 头（仓库无配置项，不做隐性扩容）。
- `GET /_t/u/:token` 二次确认页与偏好中心（留 M4）。
- 退订触发自动化 `OnContactUnsubscribed`（留 M5-T2）。
- M2 及之后全部里程碑。

### A.3 开工条件
1. 开工前 1 天通读 `AGENTS.md`、`internal/module/CLAUDE.md`、`internal/templates/CLAUDE.md`，并书面确认理解分层、Jet 取词、绑定入口与门禁规则。
2. 明确使用 `pkg/seo.SiteBaseURL()`（`WP_SITE_BASE_URL`）作为追踪与退订绝对地址基址（**注意仓库没有 `pkg/siteurl`**）。
3. 先交 M0 PR，甲方验收通过后再开始 T1，T1→T2→T3 逐个提 PR 合入。

### A.4 第一单验收口径
1. `grep -rn 'enqueueMailSend(' internal/module/mail | grep -v 'func enqueueMailSend'` 确认 `service/mail_send.go` 之外无任何调用。
2. 发一封测试活动，邮件源码中所有可追踪外链均为 `https://<站点>/_t/c/<token>`，像素为 `https://<站点>/_t/o/<token>.gif`，退订链接为 `https://<站点>/_t/u/<token>` 且未被改写为 `/_t/c/`；队列与同步两条路径均输出 `List-Unsubscribe` 与 `List-Unsubscribe-Post` 头（无 `mailto:`）。
3. 事务邮件（注册验证/重置密码）不含追踪像素与退订头，且仅被 `hard_bounce`/`complaint` 拦截、不被 `unsubscribe` 拦截；`!queue.IsInited()` 时仍可同步发送成功。
4. `curl -X POST -d 'List-Unsubscribe=One-Click' <站点>/_t/u/<token>` 返回 200，联系人变为 `unsubscribed`；缺参数或篡改 token 返回 4xx。
5. `go run ./cmd/assetbuild && go vet ./... && go test ./... -race && bash scripts/check-all.sh --with-db` 全部通过，M0 基线无退化。
