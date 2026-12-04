# 通宵无人值守执行进度（T48–T57）

- 执行环境：分支 `fix/t41-gates`，Go 1.27.4，本地 PG 127.0.0.1:5432 可连
- 既有未提交改动保护名单：`/tmp/overnight-preexisting.txt`（64 项，全程未触碰）
- T46 / T47 已在此前提交（T46 补修 `cdc887a5e`，T47 `bc6c1c3b8` 等）

| 阶段 | 状态 | Commit | 验收与备注 |
|---|---|---|---|
| T48-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/queue/... ./public/schema/...` 绿；`go build ./...`、`go vet ./...`、`public/test/architecture/...` 绿。新增 `sys_jobs` 表（空库 `schema.Apply` 已由测试库验证）；**已有库需跑 `bash scripts/schema-adopt.sh --db <库>` 核验后 `--apply` 登记水位**。首期只提供 `Stats(ctx)` 与 `RetryDiscarded(ctx,id)`，不做大盘 UI。 |
| T48-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/schedule/...` 绿（Cron 纯单测 8 项 + 调度器 11 项：假时钟多轮、时区边界、SkipMisfire 不补跑、RunOnceIfMissed 只补一次、panic 恢复、跨实例 advisory lock 拦截、Stop 等待在途、PruneRuns、运行记录字段、失败不阻断）。新增 `sys_schedule_runs` 表；`presentation_owner_test.go` 的 `allowedPkgDirs` 登记 `schedule`（任务书点名的新 pkg 基础设施）。**已有库同样需 `schema-adopt.sh --apply`**。 |
| T51-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/workflow/ ./public/schema/` 绿（10 用例：completed 步骤重放不重复执行、**崩溃窗口注入**（crashHook panic 于副作用成功/记录未落库之间）重放拿到同一 IdempotencyKey 且副作用仅 1 次、Signal 先到直接消费、重复 dedupe_key 只生效一次、Signal 与超时竞争仅一方胜出（双向验证）、并发领取仅一方执行、旧 epoch 写回被拒（`ErrLeaseLost`）、失败步骤记 attempts+last_error 并置 failed、Sleep 重启不顺延 wake_at 且 Tick 到期完成、未注册定义拒绝、Tick 判超时）。表：`sys_workflows` / `sys_workflow_steps`（uq workflow_id+step_key，FK CASCADE）/ `sys_workflow_signals`（uq workflow_id+dedupe_key）。`scripts/schema-adopt.sh --db wp_test` 核验结论：**wp_test 混入其他项目 8 张表，不是本仓结构产物库，不能接入**（测试走独立模板库，schema.Digest 变化后自动重建，已绿）。 |
| T51-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/httpclient/` 绿（14 用例：环回/私网/云元数据拦截、DNS 重绑定（替换 `ssrf.LookupIP` 返回私网）直拨拒绝、重定向逐跳校验与跳数上限、响应体超限 `ErrBodyTooLarge`、429 遵守 `Retry-After`、5xx 指数退避、非幂等 POST 默认不重试、`WithRetryable` 后可重试、熔断 open/half-open/恢复、Fake 桩路由与请求记录、`X-Request-ID` 透传、并发无竞态）。`Proxy: nil`、`DialContext` 先解析后直拨已校验 IP。 |
| T50 | DONE | 见本次提交 | `go test -race -count=1 ./pkg/realtime/...` 绿（22 用例：跨工程隔离、HTML 片段帧、缓冲溢出 resync/断连、KickUser 与 RevokeChannel 精确踢线、鉴权闸门与私密频道默认拒绝、Presence 成员去重、MemoryBroker 与 **miniredis 真实 Pub/Sub** 防回环互通、Close 无 goroutine 残留、非法身份/频道拒绝、SSE 头/heartbeat/断连退订/401/403、WS 订阅推送/跨源握手拒绝/白名单放行/kick 断连/订阅上限/退订/401）。新增依赖 `github.com/coder/websocket v1.8.15`（任务书按需许可，go.mod 其余零变动）。**浏览器实测（HTMX 4 SSE）留到晨间手动确认**：Go 层已用真实 HTTP/WS 客户端验证帧格式。 |
| T49-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/notify/` 绿（12 用例：邮件成功+webhook 失败精确记账、RetryFailed 只重发失败通道且沿用同一 NotificationID、确定性通知号、邮件桥接 pkg/mailer 并带 `X-Notification-Id` 头、缺收件人只影响邮件通道、webhook HMAC 签名与非 2xx 失败、站内信按 ID 幂等、通道 panic 隔离、无通道安全、并发发送无竞态、注入时钟）。`Notify` 只定义 `InboxStore` 接口，不建后台页面。 |
| T49-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/event/` 绿（10 用例：同步失败回滚业务写入、回滚时 async/durable 均不执行不落表、async 失败与 panic 不改写业务结果、持久事件「提交后未消费即重启」由新 worker 消费且落 completed、无事务持久档报 `ErrDurableOutsideTx`、并发注册派发、FakeBus 记录、默认任务名派生）。新增 `queue.UseProvider` 显式注入；`DispatchTx` 复用 `tx.Statement.Context` 以保住 COMMIT 挂点（直接调 `Dispatch` 传裸 ctx 会让档 2 退化为立即异步）。 |

## 追加任务（用户 m00458，放在全部 T48–T57 之后再执行）
按 `docs/frontend-modernization-taskbook.md` 完成前端现代化 M1–M10（批 1 M1–M4 → 批 2 M5–M7 → 批 3 M8–M10），批内不询问、全部改完统一验收：`go run ./cmd/assetbuild && go run ./cmd/assetbuild -check`、`go build ./... && go vet ./...`、定向测试（builder/view/pipeline/workbench/media）、`bash scripts/check-all.sh`、浏览器实测（IME 组字回车、Skip Link 与 dialog/右键菜单焦点流、prefers-reduced-motion、animation-timeline 不支持时的降级）。红线：不替换 select.ts 为 appearance: base-select、不删 dialog 遮罩关闭兜底、不无降级使用 sibling-index()/CSS Anchor Positioning。任务书可按重构后的现状适当调整。
