# 通宵无人值守执行进度（T48–T57）

- 执行环境：分支 `fix/t41-gates`，Go 1.27.4，本地 PG 127.0.0.1:5432 可连
- 既有未提交改动保护名单：`/tmp/overnight-preexisting.txt`（64 项，全程未触碰）
- T46 / T47 已在此前提交（T46 补修 `cdc887a5e`，T47 `bc6c1c3b8` 等）

| 阶段 | 状态 | Commit | 验收与备注 |
|---|---|---|---|
| T48-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/queue/... ./public/schema/...` 绿；`go build ./...`、`go vet ./...`、`public/test/architecture/...` 绿。新增 `sys_jobs` 表（空库 `schema.Apply` 已由测试库验证）；**已有库需跑 `bash scripts/schema-adopt.sh --db <库>` 核验后 `--apply` 登记水位**。首期只提供 `Stats(ctx)` 与 `RetryDiscarded(ctx,id)`，不做大盘 UI。 |
| T48-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/schedule/...` 绿（Cron 纯单测 8 项 + 调度器 11 项：假时钟多轮、时区边界、SkipMisfire 不补跑、RunOnceIfMissed 只补一次、panic 恢复、跨实例 advisory lock 拦截、Stop 等待在途、PruneRuns、运行记录字段、失败不阻断）。新增 `sys_schedule_runs` 表；`presentation_owner_test.go` 的 `allowedPkgDirs` 登记 `schedule`（任务书点名的新 pkg 基础设施）。**已有库同样需 `schema-adopt.sh --apply`**。 |
