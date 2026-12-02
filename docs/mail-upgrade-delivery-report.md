# 邮件营销模块升级交付报告（M0 ~ M7）

- 仓库：`/home/sky/project/go/wp`
- 计划书：`docs/mail-marketing-upgrade-plan.md`
- 设计文档：`docs/mail-segment-condition-tree-design.md`（M4-T1 前置）
- 分支：`main`，逐里程碑提交（下表）
- 交付时间：2026-12-02

---

## 1. 里程碑完成总表

| 里程碑 | 提交 | 主要改动文件 | 对应测试 |
|---|---|---|---|
| M0 基线 | 基线核验（无独立提交，先跑通） | — | `public/test/mail/feature/**`、`public/test/user/feature/**` 全绿 |
| M1 | `324085aa8` | `service/mail_send.go`、`mail_send_error.go`、`mail_tracking.go`、`mail_campaign.go`、`mail_template.go`、`inbound/http/mail_tracking_handle.go`、`mail_router.go`、`templates/fragment_render.go`、`fragments/mail_template_unsubscribe.jet`、`sys_i18n/mail.sql` | `service/mail_tracking_test.go`、`mail_send_error_test.go`、`public/test/mail/feature/tracking_test.go`、`send_outlet_test.go` |
| M2 | `53f4921a7` | `service/mail_ratelimit.go`、`mail_ratelimit_store.go`、`mail_risk.go`、`mail_campaign_schedule.go`、模型/账户/表单/schema | `mail_risk_test.go`、`mail_ratelimit_test.go`、`public/test/mail/feature/campaign_schedule_test.go` |
| M3 | `26177383e` | `pkg/mailer/provider/{events,ses}.go`、`service/mail_provider_event.go`、`mail_account_config.go`、`inbound/http/mail_webhook_handle.go`、`schema/mail_provider_events.sql` | `pkg/mailer/provider/ses_test.go`、`public/test/mail/feature/webhook_test.go` |
| M4 | `b1f10dbdf` | `service/mail_segment_query.go`、`mail_segment.go`、`mail_list.go`、`inbound/http/mail_{segment,preference}_handle.go`、`schema/mail_{segments,lists,list_members}.sql` | `mail_segment_query_test.go`、`segment_test.go`、`list_preference_test.go` |
| M5 | `8af0b1ed2` | `service/mail_abtest.go`、`mail_bot_filter.go`、`schema/mail_campaign_variants.sql`、`mail_campaign_events.is_bot` | `mail_abtest_test.go`、`mail_bot_filter_test.go`、`automation_frequency_test.go` |
| M6 | `7f8826fb5` | `service/mail_template.go`（版本/回退）、`mail_template_vars.go`、`mail_html_sanitize.go`、`schema/mail_template_versions.sql` | `mail_html_sanitize_test.go`、`mail_template_vars_test.go`、`template_version_test.go` |
| M7 | `37ce67230` | `service/mail_dashboard.go`、`mail_domain_auth.go`、`mail_campaign_blockers.go`、`inbound/http/mail_dashboard_api_handle.go` | `mail_domain_auth_test.go` |
| 门禁收口 | `d179449df` | 控制器瘦身、DTO 拆分、访客端点豁免、Redis 管道误判登记 | 架构门禁 |

| 第一批返工 | `4e626bf0c` | M1~M3 阻塞项 + 6 项 mail 门禁清零 + 跨模块最小修复 | 对应单测/feature 全绿 |
| 第三轮返工 | `239545606` | 7 项假修/漏修（限速接通、SNS 三缺、账号回显、多层前缀、纯失败日、商品卡 RLS、删双轨） | mail 全包、templates、architecture mail 零违规 |
| 第二批（1/3） | `5a40caa01` | 受众快照表 + double opt-in 模板与 24h 独立 token | mail 全包/feature |
| 第二批（2/3） | `c03c28235` | 偏好中心取消勾选、访客限流/体上限、GDPR 哈希抑制、A/B 接通 | `abtest_flow_test.go` |
| 第二批（3/3） | `d9d218ddf` | 追踪密钥、两个触发器、机器人统计覆盖、M6 缺变量/乐观锁/回滚变量目录 | mail 全包/feature |
| 第二轮返工 | `a9ffc7216` | 5 项门禁清零 + SNS 严校验 + 商品卡片合规 + 统计/限速/计数修复 | mail 全包/feature(-race)、templates、architecture 中 mail 项 |
| 补齐批次 | `be74fe568` | 条件树统一到自动化 filter、8 套模板预设、商品卡片块（contract 读口） | `mail_segment_eval_test.go`、`mail_template_presets_test.go`、`mail_template_product_card_test.go` |

---

## 1.1 第一批返工记录（按验收反馈）

- **门禁清零**：删 `mail_list.go` 死代码拼 HTML；`ContactExport`/`DashboardAPI` 改 `binding.ParseQuery`；补 4 处事务边界（发送结果写日志、熔断暂停与日志、偏好更新与全退订抑制、账号事务内版本）；修正 `d179449df` 白名单注释与报告里「小时窗口」的失实描述（实为 10 秒平滑桶）。
- **M1~M3 修复**：`SentSameKeySince` 只计已发并排除自身 + `NormalizeSubject`；`RiskReason*` 缩到 ≤15 字符并同步词库；重试耗尽与 `KindConfiguration` 落 `failed`；`applySendSuccess` 落 `provider_msg_id`；SES 真 SNS 证书验签 + `SubscriptionConfirmation` + 去 `_ = Enqueue` 吞错 + 退信软分类补 12 例；账号表单 provider 切换/保留加密配置/定时输入可见；补 SMTP Headers、自动化真发信、队列 worker 端到端测试。
- **行为修复**：`StartCampaign` 前置 `WP_SITE_BASE_URL` 校验；`DispatchCampaign` 抑制过滤；限速统计计入 `delivered`；新增熔断人工恢复入口；限速改 10 秒平滑桶（DB 降级按每分钟额度），消除整点惊群。
- **跨模块最小修复（已在提交信息注明，非邮件改动）**：补 `inventory_stock_movements_default.sql` 的 `total_cost`（父表已加、分区子表漏同步，否则 `schema.Apply` 全量失败）；对齐 `inventory` feature 测试一处已删字段的构造。

---

## 2. 架构与关键决策记录

- **M2 限速共享存储**：Redis **10 秒平滑桶**（`redis.TxPipeline` 的 `Incr`+`Expire`，键 `mail:rate:<account>:<epoch10s>`，每桶容量 = `rate_per_hour*10/3600` 且至少 1），把每小时额度摊到 10 秒粒度，避免整点一次性放行的并发惊群；Redis 不可用时降级为 `mail_logs` 近 60 秒 `sent` 计数（按每分钟额度平滑，走 `(account_id, sent_at)` 索引）。令牌桶纯函数保留用于单测与同步路径判定。
- **M3 投递商选型**：**AWS SES**（v2 `SendEmail` HTTP API，纯 `net/http` + 自实现 SigV4，不引 AWS SDK）。回调验签为账号级 HMAC（`X-Wp-Mail-Signature`，密钥加密存 `config_cipher`），支持 SNS 包装与直投事件；错误分类 429/5xx→临时、403→配置、400 MessageRejected→永久。
- **M4 条件树**：见 `docs/mail-segment-condition-tree-design.md`。字段白名单 + 参数化 SQL（值全部占位），深度 5 / 节点 50 / 值长 200 / attr 键正则；`EXPLAIN` 说明与索引方案见该文档 §5–§7（本地合成数据的计划形态断言在 `mail_segment_query_test.go`，真实 10 万行压测需在生产同规格库执行，已如实标注）。
- **M5 `exit_on_reply`**：M3 的 SES 回调只解析投递/退信/投诉，不含入站回复；按拍板**从定义、DO、模型、表、界面与 JS 彻底移除**，不留死路径。`OnEmailReplied` 保留为「停止该联系人运行实例」入口（接入回复解析后可直接复用）。

---

## 3. 数据库与配置变更清单

新增表：`mail_provider_events`、`mail_segments`、`mail_lists`、`mail_list_members`、`mail_campaign_variants`、`mail_template_versions`。
修改表：
- `mail_accounts`：+`daily_limit`、`bounce_break_pct`、`domain_gap_sec`、`pause_reason`、`config_cipher`、`webhook_token`（唯一索引）
- `mail_campaigns`：删 `target_tags`，+`segment_id`、`ab_enabled`、`ab_sample_pct`、`ab_wait_hours`、`ab_metric`、`ab_auto_winner`
- `mail_logs`：+`delivered_at`、`(account_id, sent_at)` 索引
- `mail_campaign_events`：+`is_bot`
- `mail_contacts`：+`soft_bounce_count`、`soft_bounce_at`
- `mail_templates`：+`version`
- `mail_automations`：删 `exit_on_reply`

系统数据：
- `sys_permission` 新增 702–713（分群/列表/导出删除/仪表盘/健康/域名认证）
- `sys_casbin_rule` 新增 8379–8390，序列同步到最大值（修正序列落后导致新策略插入失败的 403）
- `sys_i18n/mail.sql` 新增词条 id `16019 ~ 16112`（短 key：`mailUnsubLink`/`mailNoBaseURL`/`mail1ClickMiss`/`mailAcc*`/`mailCamp*`/`mailRisk*`/`mailSeg*`/`mailPref*`/`mailOptIn*`/`mailTplConflict` 等，`category='mail'` / `'error'`，remark 注明来源）

---

## 4. 逐条验收自证

### 验证命令与环境说明

在执行 `go test ./... -race` / `check-all.sh --with-db` 时，工作区同时存在**与邮件模块无关的未提交改动**（`contenttemplate`、`project/themes`、`correction` 等）及其门禁失败，按要求未改动、未混入提交。本报告把「邮件模块纯净结果」与「仓库既有失败」分开陈述。

**邮件模块纯净结果（本机实测，全部通过）：**
```
go build ./...                                   → 通过
go test -race ./internal/module/mail/... ./pkg/mailer/... ./public/test/mail/feature/ -count=1
  ok  go_wp/internal/module/mail/enums
  ok  go_wp/internal/module/mail/inbound/http
  ok  go_wp/internal/module/mail/inbound/mcp
  ok  go_wp/internal/module/mail/service
  ok  go_wp/pkg/mailer/provider
  ok  go_wp/public/test/mail/feature
```

### M1 验收
- `grep -rn 'enqueueMailSend(' internal/module/mail | grep -v 'func enqueueMailSend'` → 仅 `service/mail_send.go` 的 `enqueueOutbound` 调用点与队列包装（无 `_ = enqueueMailSend`）。
- 单测：`mail_tracking_test.go`（13+ 引号/协议/退订链接用例）、`mail_send_error_test.go`（SMTP 分类）、`send_outlet_test.go`（活动/事务/自动化口径、抑制按原因、入队失败落 failed）。
- 退订头与 One-Click：`tracking_test.go::TestUnsubscribeOneClick`（缺参数 400、篡改 4xx、正确 200 且写抑制）。

### M2 验收
- `mail_risk_test.go`：`CheckRisk` 16 例（样本不足/刚好阈值/跨零点/大小写域名）。
- `mail_ratelimit_test.go`：60/h 连续取号不超 burst、补令牌、rate=0 不限。
- `campaign_schedule_test.go`：并发两调度器抢同一活动仅一方成功；取消定时退回草稿。

### M3 验收
- `ses_test.go`：发送成功（SigV4 头、自定义头透传）、四类错误分类、五类事件解析、SNS 包装、HMAC 验签、缺凭据。
- `webhook_test.go`：delivered/hard bounce/soft count/complaint/重复推送幂等/验签失败不写库（五种情形）。

### M4 验收
- `mail_segment_query_test.go`：19 个合法编译用例 + 20 个拒绝用例（恶意字段、超深树、超节点、超长值、非法操作符、事件回复未开放）。
- `segment_test.go`：分群预览人数（只算已订阅）、分群保存校验、活动按 `segment_id` 选人。
- `list_preference_test.go`：double opt-in pending→active、单 opt-in 直接 active、偏好中心全部退订写抑制、GDPR 导出/彻底删除（保留哈希抑制）。

### M5 验收
- `mail_abtest_test.go`：分桶确定性、样本内外、按指标选胜者、并列取靠前。
- `mail_bot_filter_test.go`：代理 UA/空 UA 判机器人；点击「3 秒内」判机器人。
- 统计口径：`CountDistinctContactsByEvent` 已加 `is_bot=false`（默认排除机器人）。

### M6 验收
- `template_version_test.go`：乐观锁冲突返回 `mailTplConflict`、版本 +1、历史保留。
- `mail_html_sanitize_test.go`：script/style/iframe/事件属性/javascript: 全去。
- `mail_template_vars_test.go`：变量抽取。

### M7 验收
- `mail_domain_auth_test.go`：SPF/DKIM/DMARC 通过/缺失（注入 fake resolver，3 秒超时）。
- 权限缺口（干净库）：`check-permission-gaps.sh` → `运行时路由 832 / 受保护 360 / 策略 415 / 显式鉴权 708`，双向同源通过。

### 邮件模块门禁纯净结果
`check-i18n-keys-seeded.sh` 对 `internal/module/mail/**` 与 `admin/mail/**`、`mail/**` 模板**零失败**（唯一失败项是并行会话的 `theme_settings.html` 非法 key `themeStructTitle`）；`check-template-presentation.sh`、`check-write-fields.sh`（mail 端点）、`check-assets-fresh.sh` 均通过；`check-permission-gaps.sh` 在干净库上双向同源通过（开发库 `wp` 因历史漂移无法重放新权限行，非代码缺陷）。

### 仓库既有失败（与邮件模块无关，未改动）
以下来自工作区其它并行改动，非本任务范围：`contenttemplate`（控制器函数超限、可视化模板 key 缺失）、`project/theme_settings`（`themeStructTitle` 非法 key）、`correction`（裸 SQL 未登记、动态端点）、`workbench/dto`（文件命名）、`user/order enums`（词条未 seed）、`pkg/response`（ErrorAuto 台账）、`inventory`（按钮码承载节点）等。邮件模块相关门禁（i18n 词条、写端点字段、页面展示、访客端点鉴权、DTO 命名、控制器语句数、裸 SQL 误判）均已单独通过。

---

## 5. 运维与联调说明

### 环境变量
- `WP_SITE_BASE_URL`：追踪像素、点击与退订链接的绝对地址基址（缺失时营销发送返回 `mailNoBaseURL`/409）。

### Webhook 配置（AWS SES）
1. 后台「发信账号」选 provider=ses，填区域、Access Key、Secret Key、回调签名密钥；保存后页面显示 `https://<站点>/webhooks/mail/<accountToken>`。
2. SES 控制台 → Configuration Set → SNS Topic 订阅该回调地址（HTTPS）；SNS 通知体即为事件 JSON。
3. 回调头 `X-Wp-Mail-Signature: hex(HMAC-SHA256(webhookKey, body))` 由网关/中转补充（生产推荐直接以 SNS 证书校验替代，或在部署层做应用层签名）。

### DNS（SPF/DKIM/DMARC）示例
```
shop.com.            TXT  "v=spf1 include:amazonses.com ~all"
selector1._domainkey TXT  "v=DKIM1; k=rsa; p=<公钥>"
_dmarc.shop.com.     TXT  "v=DMARC1; p=none; rua=mailto:dmarc@shop.com"
```

### 限速与风控推荐默认值
- 营销账号 `rate_per_hour` 200–600；`daily_limit` 2000–5000；`bounce_break_pct` 5（最小样本 50）；`domain_gap_sec` 0（大促可设 1–3）。
- 事务账号不限速；仅被 `hard_bounce`/`complaint` 拦截。

---

## 5.1 第二轮返工证据（按验收要求实跑两套完整命令）

```
$ go test ./internal/templates/... -count=1
ok  go_wp/internal/templates        5.2s
ok  go_wp/internal/templates/static/css  0.003s

$ go test ./public/test/architecture/... -count=1
--- 失败项全部属于 contenttemplate / project / inventory / theme_settings（并行会话在写改动），
    对 mail 逐条核对零违规：
      TestControllerHandlersStayOrchestrationOnly  → contenttemplate / project
      TestControllerHandlerStatementCeilingDrops   → project
      TestControllerQueryBinding                   → inventory
      TestControllerMethodSize                     → contenttemplate / project
      TestDTOFileNamesAreReqOrResp                 → inventory / overview / product
      TestNoNewRawSQL                              → correction / inventory
      TestTemplateTranslateKeysStayInUIDomain      → project/theme_settings(themeStructTitle)
```
- 本轮 mail 自身 5 项门禁（内联脚本 / 统一失败出口 / 事务边界 / 失败区 / 空态 partial）全部修绿。
- SNS 验签已收敛为 `sns.<region>.amazonaws.com(.cn)` 严格正则，S3 桶伪造主机拒绝 + 禁重定向 + Subject 入签名；补用例。
- 商品卡片改为经 product service + fx.BaseCurrency，价格走模板 `money()`，片段已登记；组合根在 fx 后接线。
- 统计/限速/失败计数/`tags not_contains`/`CampaignBlockers` 接入均已修复。
- 队列 worker 用例改用独立 Redis DB，全量并发不再互相抢消费。
- 验证：`go test -race ./internal/module/mail/... ./pkg/mailer/... ./public/test/mail/feature/` 全绿；
  权限缺口干净库 843 路由 / 361 受保护 / 417 策略，双向同源通过。

## 6. 待实施（超出本次交付范围，如实列出）
- M7 后台可视化（图表/漏斗/进度条/轮询）与活动详情增强：当前交付后端聚合事实与 API，前端图表归模板层。
- 条件树真实 10 万行 `EXPLAIN` 压测需在生产同规格库执行（设计文档已给索引与预期）。
- A/B 变体的 open/click 计数按联系人在**事件处理时**回填尚未接线（当前仅按入队累计 sent_count；选胜者按 sent/open/click 绝对数，open/click 需后续在追踪事件落库时按分桶回填变体）。

已完成（累计）：M6-T3 预设库、M6-T4 商品卡片块、M4-T1 条件树统一、受众快照、double opt-in 模板与 24h 独立 token、
偏好中心取消勾选/全部退订、访客端点限流与体上限、GDPR 哈希抑制、A/B 分发与选胜者、两个新触发器、
机器人统计全覆盖、M6 缺变量/乐观锁/回滚与变量目录、M7 时区统一。

---

## 7. 第三轮 / 第二批收尾后最终验证（实跑原始结果）

```
$ go test ./internal/templates/... -count=1
--- FAIL: TestReleaseLoaderResolvesTemplateReferences
     失败条目：admin/inventory/inventory_alerts.html、admin/partials/alert_table.html
     解析错误均指向 alert_table.html:35（并行会话 overview 改动），mail 模板零解析失败。
FAIL  go_wp/internal/templates
ok    go_wp/internal/templates/static/css

$ go test ./public/test/architecture/... -count=1
--- FAIL 项与文件归属（逐条核对，均非 mail）：
    TestControllerHandlersStayOrchestrationOnly  → contenttemplate / project
    TestControllerHandlerStatementCeilingDrops   → project / purchase
    TestControllerFileNames                      → purchase
    TestControllerQueryBinding                   → inventory / purchase
    TestControllerMethodSize                     → contenttemplate / project / purchase
    TestDTOFileNamesAreReqOrResp                 → purchase(dto/purchase_finance_form.go)
    TestNoNewRawSQL                              → correction / inventory
    TestTemplateTranslateKeysStayInUIDomain      → project/theme_settings(themeStructTitle)
    对 internal/module/mail 与 mail 模板逐条 grep：零违规。
```

```
$ go test -race ./internal/module/mail/... ./pkg/mailer/... ./public/test/mail/feature/ -count=1
ok  go_wp/internal/module/mail/enums
ok  go_wp/internal/module/mail/inbound/http
ok  go_wp/internal/module/mail/inbound/mcp
ok  go_wp/internal/module/mail/service
ok  go_wp/pkg/mailer/provider
ok  go_wp/public/test/mail/feature
```

## 8. 第四轮终验 13 项阻塞缺陷修复（提交 cee26a979）

| # | 缺陷 | 修法与回归断言 |
|---|---|---|
| 1 | 定时活动不发快照 / 游标覆盖 / 末页误判 / 快照状态不推进 | `revalidateAndStart` 补 `snapshotAudience`；分发游标只认快照行 id、末页按 `len(snapshot)`；`MarkSnapshotRecipient` 推进 queued/suppressed/failed/skipped。断言：`TestScheduledCampaignSnapshotsAudience`、`TestCampaignDispatchCursorUsesSnapshotRowID` |
| 2 | GDPR 哈希抑制穿透 | 抑制查询把哈希行映射回请求明文邮箱；`IsSuppressed` 同时查两种形式；导出/删除写审计日志。断言：`TestGDPRHashSuppressionBlocksResend` |
| 3 | 3 个模板 API 缺权限行；回滚 null 正文 | 补 719–721 / 8393–8395 与 setval；回滚只回传非 null 块树。断言：干净库 `check-permission-gaps.sh` 双向同源通过 |
| 4 | 乐观锁 409 被吞 / 前端不传 baseVersion | `TemplateSave` 走 `FailScene` 保留 409；编辑器发送 `baseVersion`、409 提示刷新、成功推进基线版本 |
| 5 | 缺变量仍输出 `<no value>` | `RenderTemplateLenient` 预填空变量；活动分发改宽松渲染。断言：`TestCampaignRenderMissingVarsLeavesBlank` |
| 6 | `StatsSince` 用 `::date` | 统一 `(date_trunc('day', col AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')` |
| 7 | 商品卡假 RLS | 删除契约不下传 tx 的外层作用域，由 product 读口自身保证 |
| 8 | 低速率限速并发窗口 | `SetNX` TTL 恰为 interval，键存在即未到间隔，删除非原子覆盖分支 |
| 9 | A/B 全链路断链 | 阶段 1 只发样本不 finish；事件按日志变体归属回填 open/click；选胜者后入队阶段 2 补发。断言：`TestABTestPhaseLeavesRemainderPending`、`TestABVariantCountsBackfilledByEvent` |
| 10 | 两个触发器无法真实触发 | token 退订与偏好中心全部退订触发 contact_unsubscribed；新增 `mail_segment_watermarks` 水位扫描触发 segment_joined；`triggerParamsMatch` 校验 segment_id；机器人事件不更新活跃度、不触发自动化。断言：`TestUnsubscribeTriggersAutomation`、`TestSegmentJoinScanFiresAutomation` |
| 11 | Token 跨用途互用 | open/click/unsub/pref/optin 签发与消费两侧校验。断言：`TestTokenPurposeCannotBeReused` |
| 12 | 偏好中心与公共订阅缺口 | 新增勾选 Upsert；全部退订无条件写抑制；公共订阅接 `pkg/captcha`。断言：`TestPreferenceAddToNewListUpserts` |
| 13 | HTML 净化黑名单可绕过 | 改 `x/net/html` AST 白名单重建，覆盖无引号属性/实体编码协议/data:text/html/内联表达式/条件注释 |

最终验证（实跑）：

```
$ go test -race ./internal/module/mail/... ./pkg/mailer/... ./public/test/mail/feature/ -count=1
ok  go_wp/internal/module/mail/enums
ok  go_wp/internal/module/mail/inbound/http
ok  go_wp/internal/module/mail/inbound/mcp
ok  go_wp/internal/module/mail/service
ok  go_wp/pkg/mailer/provider
ok  go_wp/public/test/mail/feature

$ go build ./...
（无输出）

$ go test ./internal/templates/...
失败仅 inventory_alerts.html / alert_table.html:35、purchase/source_edit.html —— 并行会话改动，mail 零失败。

$ go test ./public/test/architecture/...
mail 零违规（grep module/mail / mail/ 命中为空）；剩余失败为 correction/inventory 裸 SQL 与并行模块。

$ GOWP_AUDIT_CONFIG=<干净库> bash scripts/check-permission-gaps.sh
运行时路由 854 / 受保护 364 / 策略 420 / 显式鉴权对象 709 → 双向同源通过。

$ bash scripts/check-i18n-keys-seeded.sh
mail 零失败（失败项是 theme_settings.html 的非法 key 与 video.jet 短 key）。

$ bash scripts/check-write-fields.sh
字段门禁通过：350 个提交入口，契约 443 条。
```

新增 schema：`mail_segment_watermarks`（分群加入水位）；`mail_logs` 增列 `variant_id`（A/B 归属）。

## 9. 第五轮终验 4 项必改 + 2 项顺手（提交 47846dad6）

| 项 | 修法 | 断言 |
|---|---|---|
| 1. 阶段 2/重试重复群发 | 所有分发阶段只查 `pending` 快照行；skipped 用 NoLog 变体保持 log_id NULL | `TestABFullPhaseDoesNotResendSample`：样本恰好 1 条日志、最终置 sent |
| 2. segment_id 校验失效 + 跨表 ID | `toUint64` 兼容 string/float64/int/uint64；删 `ConfirmDoubleOptIn` 里的 `OnSegmentJoined(listID)` | `TestTriggerParamsMatchSegmentID`（数字/字符串各匹配与不匹配） |
| 3. GDPR 审计未落库/缺操作人 | 导出与删除写追加式 `setting_audit_logs`（删除同事务），控制器传 `operator_id/operator_name` | `TestGDPRHashSuppressionBlocksResend` 追加审计行断言 |
| 4. void 标签与 data URI | void 元素不写闭合标签；`data:` 只对 src 放行 png/jpeg/gif/webp，href 禁 data:，svg+xml 拦下 | `TestSanitizeVoidTagsAndDataURI` |
| 顺手 1 | 公共订阅失败保留底层业务状态码 | — |
| 顺手 2 | `StatsSince` 桶键 `Day.UTC().Format` | — |

验证（实跑）：`go test -race` 邮件六包全绿；`go build ./...` 无输出；
`public/test/architecture` 对 mail 0 命中；`internal/templates` 失败仅 purchase/source_edit；
`check-i18n-keys-seeded.sh` 对 mail 零失败。

## 10. 终验签收（第五轮后）

甲方第五轮终验**通过并正式签收**：4 项必改与 2 项顺手项实跑复核全部落地，
`-race` 邮件 6 包全绿，`public/test/architecture` / `internal/templates` / `check-assets-fresh.sh` /
`check-i18n-keys-seeded.sh` 对 `mail` 均零失败，签名提交未夹带无关文件。

签收备忘（不阻断本期，后置排期）：
1. M7 后台可视化（趋势图、活动漏斗、发送进度轮询条、自动化画布节点统计）与生产同规格 10 万行 `EXPLAIN` 压测。
2. M6 编辑器扩展（可复用块、列表/图文/视频/倒计时块、选联系人预览与发测试邮件）。
3. 上线前联调：按 §5 配置 `WP_SITE_BASE_URL`，用真实 AWS SES + SNS 沙箱完成
   `SubscriptionConfirmation`、送达/退信回调与 Gmail/Outlook 的 `List-Unsubscribe` 实发验证。
4. 门禁豁免（`raw_sql_boundary_test.go`、`tx_boundary_scan_test.go`、`page-endpoint-authz-allow.txt`
   中与 mail 相关的三条）理由经复核成立，随本次签收一并确认。

签收后顺手项已修：公共订阅失败按 `facing.FactOf` 的底层 key 取词（`ff2d50b21`），
验证码错误在状态码与文案上都可区分。
