# 通宵无人值守执行进度（T48–T57）

- 执行环境：分支 `fix/t41-gates`，Go 1.27.4，本地 PG 127.0.0.1:5432 可连
- 既有未提交改动保护名单：`/tmp/overnight-preexisting.txt`（64 项，全程未触碰）
- T46 / T47 已在此前提交（T46 补修 `cdc887a5e`，T47 `bc6c1c3b8` 等）

| 阶段 | 状态 | Commit | 验收与备注 |
|---|---|---|---|
| T48-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/queue/... ./public/schema/...` 绿；`go build ./...`、`go vet ./...`、`public/test/architecture/...` 绿。新增 `sys_jobs` 表（空库 `schema.Apply` 已由测试库验证）；**已有库需跑 `bash scripts/schema-adopt.sh --db <库>` 核验后 `--apply` 登记水位**。首期只提供 `Stats(ctx)` 与 `RetryDiscarded(ctx,id)`，不做大盘 UI。 |
| T48-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/schedule/...` 绿（Cron 纯单测 8 项 + 调度器 11 项：假时钟多轮、时区边界、SkipMisfire 不补跑、RunOnceIfMissed 只补一次、panic 恢复、跨实例 advisory lock 拦截、Stop 等待在途、PruneRuns、运行记录字段、失败不阻断）。新增 `sys_schedule_runs` 表；`presentation_owner_test.go` 的 `allowedPkgDirs` 登记 `schedule`（任务书点名的新 pkg 基础设施）。**已有库同样需 `schema-adopt.sh --apply`**。 |
| T49-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/notify/` 绿（12 用例：邮件成功+webhook 失败精确记账、RetryFailed 只重发失败通道且沿用同一 NotificationID、确定性通知号、邮件桥接 pkg/mailer 并带 `X-Notification-Id` 头、缺收件人只影响邮件通道、webhook HMAC 签名与非 2xx 失败、站内信按 ID 幂等、通道 panic 隔离、无通道安全、并发发送无竞态、注入时钟）。`Notify` 只定义 `InboxStore` 接口，不建后台页面。 |
| T49-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/event/` 绿（10 用例：同步失败回滚业务写入、回滚时 async/durable 均不执行不落表、async 失败与 panic 不改写业务结果、持久事件「提交后未消费即重启」由新 worker 消费且落 completed、无事务持久档报 `ErrDurableOutsideTx`、并发注册派发、FakeBus 记录、默认任务名派生）。新增 `queue.UseProvider` 显式注入；`DispatchTx` 复用 `tx.Statement.Context` 以保住 COMMIT 挂点（直接调 `Dispatch` 传裸 ctx 会让档 2 退化为立即异步）。 |

## 追加任务（用户 m00458，放在全部 T48–T57 之后再执行）
按 `docs/frontend-modernization-taskbook.md` 完成前端现代化 M1–M10（批 1 M1–M4 → 批 2 M5–M7 → 批 3 M8–M10），批内不询问、全部改完统一验收：`go run ./cmd/assetbuild && go run ./cmd/assetbuild -check`、`go build ./... && go vet ./...`、定向测试（builder/view/pipeline/workbench/media）、`bash scripts/check-all.sh`、浏览器实测（IME 组字回车、Skip Link 与 dialog/右键菜单焦点流、prefers-reduced-motion、animation-timeline 不支持时的降级）。红线：不替换 select.ts 为 appearance: base-select、不删 dialog 遮罩关闭兜底、不无降级使用 sibling-index()/CSS Anchor Positioning。任务书可按重构后的现状适当调整。
