# 获客与消息恢复能力落地

架构判据引用 [AGENTS.md](../../../AGENTS.md)，第三方资料只提取产品规则，不执行 PHP。既有改动快照位于 `/tmp/gowp-plugin-evolution-baselines/acquisition/`，不提交、不迁现有业务库。

## 层归属与范围

| 位置 | 层与责任 |
| --- | --- |
| presentation/service/site_form* | 收件事务、通知意图、发送资格、尝试与人工恢复；服务只交业务事实 |
| presentation/model/site_form* | 收件与通知状态的原子 Tx 原语、锁与条件更新 |
| mail/contract、mail/service | 一次通知发送的窄契约，复用现有账号、抑制与 mailer；返回 accepted / rejected / unknown / blocked 事实 |
| mail/render、邮件 Jet 片段 | 邮件主题/正文排版与取词；收件字段值是业务数据 |
| presentation/inbound/http 与 admin/page/form_inbox.html | DTO 绑定、Action 出口；列表显示实际通知状态、尝试与安全恢复动作 |
| public/schema/tables/site_form_notifications.sql、site_form_notification_attempts.sql | `site_form_notifications` 与 `site_form_notification_attempts` 分表保存同工程同站意图及尝试，带唯一约束与 RLS |
| pkg/queue 当前 provider | 复用当前实际 provider 的至少一次执行；通知意图统一由模块 lifecycle 有界派发，不再造通用队列或在访客成功路径直发 |
| public/test/presentation/feature | 真实 schema/outbox事务、投递失败、重放、并发与隔离验收 |

## 第一能力：持久表单通知

收件成功与待通知 outbox 意图共用一次事务。lifecycle 每轮有界领取派发租约，将意图投到当前配置队列；失败和队列丢失都保留意图再次派发，稳定任务 ID 包含通知与轮次。保存的是收件 ID、来源站点、收件人及必要通知事实，不保存已取词界面句。工程/站点通知配置只由任务读取，缺收件人或读取失败保留可见 blocked/failed，不使已收线索丢失。

任务先在行锁下登记 attempt 身份并将状态改为 sending，提交后才调用既有 mail sender。accepted 仅表示提供商接收，不声称最终投递成功。明确未发送/协议拒绝可进入 failed 并允许重试；发出后断线、超时或进程中断属于 unknown，重放不能自动再发。unknown 的人工恢复必须先核对后显式确认再次发送可能重复；accepted 不可重试。每次恢复只新增发送尝试，绝不再写收件或访客确认。

旧的 `notifySiteFormContact` 直发与 Go 拼中文正文路径删除。后台读状态不改变收件处理状态。所有人工动作核验工程权限与记录真实站点，跨工程或同工程跨站传错均拒绝。派发未完成时仍保留 queued 意图，不因 asynq 不支持事务入队而拒绝收件；派发失败在后台可见。

## 第二能力：多封弃购跟进

与 commerce 编辑代理已确认分工：它不改 `cart_abandoned`、recovery 模型/设置/任务，本代理可负责这些文件；不触碰它正在改的购物车行形状、结算或定价。现有 automation 缺少 snapshot/site/邮箱修订事实，因此由 cart 持久业务运行及步骤承载，复用既有生命周期与当前队列。营销资格、模板、退订、限速和 sender 沿原 mail 能力执行，不新增通用调度器。

## 完整验收条件

- 收件与通知意图任一持久写入失败均全部回滚；队列入队失败保留意图可恢复，原访客成功片段仅在收件事务完成后返回。
- 重复任务、并发 worker、过期 sending 接管、迟到结果与手工重复点击不会重复自动发送；旧尝试不可覆盖新尝试。
- accepted、明确拒绝、配置/抑制、unknown、人工核对和重试均在后台有真实状态；不回显提供商内部错误或敏感配置。
- 人工恢复不增加收件数、不改变原收件字段和处理状态；工程/站点隔离分别验证。
- 邮件通过既有渲染与 mailer 端口，相关 Jet 真实渲染、权限、Action、词库与定向真实 PG/失败注入通过。
- 弃购序列覆盖按时逐封、成交终止、退订/抑制、重放与未知结果；不能只做未接入纯算法。

## 本机执行入口

当前配置 `queue.provider=asynq`、`queue.run_worker=false` 保持不变。启动现有应用会运行通知意图派发器；实际发送需要运营在既有队列配置中启用 `queue.run_worker` 并重启应用，或部署使用相同 Redis/数据库和任务注册的现有 worker。worker 关闭时后台显示 queued 等待执行，不能显示投递成功。派发失败不丢失通知意图，不自动切换队列 provider 或迁移已有任务。

## 第二能力实施口径

现有 mail automation 的真实运行只有 automation/contact/version，没有购物车、站点与邮箱修订事实，因此不能直接作为弃购业务运行。新增 cart_recovery_runs/steps/attempts 保存专用业务事实，复用 cart 现有生命周期及当前队列；没有新通用调度器。三步的稳定 key 为 reminder/followup/final，每步 UUID 及运行 revision 固化，任务以 step UUID + round 为身份。首封从进入弃购后的等待及最近一次 accepted + 24 小时取较晚值，并冻结 start_after；后续步骤从上一封实际 accepted 起等待自己的分钟数，积压不压缩间距。

每次任务重新读取配置并核对 project/site/snapshot、邮箱、商品快照、币种金额及最后活跃时点；配置变化只调整未尝试步骤；同一弃购指纹跨配置只存在一个运行，已发送、发送中和 unknown 尝试保留原身份。指纹变化、恢复活跃、完成/挽回终止旧运行；同一收件人的未知尝试未核对时不得用新运行绕过。发送使用现有 mail 字段上的 SendRecoveryEmailOnce，一次营销模板发送复用营销账号、退订块、抑制、限速与 sender，临发送前再次检查抑制。SMTP 结果未知保留 unknown，不进入自动重发。后台同一邮件操作入口可启动序列、核对未知结果或人工重试，不把 queued 当作已发送。


## 2026-12-27 复核修复及验收

ACQ-01 已接真实组合根 FormNoticeSender 与现有任务注册、lifecycle 派发。通知恢复同时要求收件GET读取与独立POST写权限，人工动作记录操作者及核对依据；收件和通知意图原子保存，asynq/worker关闭不拒绝收件。通知界面与6组PG故障/重放/隔离用例通过；队列类型及当前配置保持原样。

ACQ-02 的两个审查反例已固化到正常自动扫描与队列消费：unknown首封后只改第三步仍为同一run、同一首封尝试、一次mailer调用；旧配置45天历史购物车扫描多轮不生成运行，随后显式启用也不补发启用前历史。自动序列必须显式启用，服务端持久启用时点；首次保存默认仅启用首封。全局关闭会同步取消既有待发运行，重新启用不复活旧运行。恢复需当前营销资格、工程/站点归属、可信操作者与核对依据；历史unknown可以只确认接收而不重启后续。后台展示每封实际状态和尝试记录，区分等待前步、计划待发、待派发与已交队列。邮件日志unknown与业务unknown一致。

- `go test ./public/test/cart/feature -run '^TestRecoverySequence' -count=1`：正常包7组通过（6.250s），包含配置修订、历史隔离、关闭重开、积压间距及改配置保留冷却。
- `go test ./public/test/mail/feature -run '^TestRecoveryMail' -count=1`：fake SMTP营销头/退订及DATA后断线unknown日志两组通过（1.400s），没有发送真实客户邮件。
- `go test ./public/test/presentation/feature -run '^TestFormNotification' -count=1`：定向通过（5.589s）；收件Jet含未知恢复表单定向通过。
- 相关manifest、事务、分层、下游契约门禁通过。期间遇到其他会话AI编译和词库中间态均保留原始阻塞事实，恢复后使用真实工作区复测，无放行overlay。

界面模拟截图：`/home/sky/.codex/visualizations/2026/12/27/01a2b726-3ffb-70d3-a7ec-29df5db7396a/recovery.png`。本轮没有迁现有业务库、改队列配置、部署或真实群发。挽回归因报表尚未实施。
