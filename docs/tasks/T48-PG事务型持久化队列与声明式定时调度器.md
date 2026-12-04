# T48：PostgreSQL 事务型持久化队列与声明式定时调度器（`pkg/queue/provider/postgres` + `pkg/schedule`）

- **优先级**：P1（**48A 队列与 48B 调度器可分阶段验收、独立提交**）
- **状态**：待执行（契约已审核修订）
- **实物前置条件**（开跑前按实物核验，缺项立即报告停止）：
  - `T47` 已落地：`pkg/database.ActiveTx` / `WithTx`、`pkg/task` 可编译且 `go test ./pkg/database/... ./pkg/task/...` 通过；
  - `pkg/queue/provider/provider.go` 现有 `Provider` 接口与工厂注册点已核查；
  - `pkg/clock`（含 `NewFake`）已就绪。
- **层归属与首期排除项**：
  - `pkg/queue/provider/postgres.go` 与 `pkg/schedule`：纯基础设施，严禁 `import internal/**`；
  - `public/schema`：新增 `sys_jobs.sql` / `sys_schedule_runs.sql`；
  - **首期排除项**：不做跨队列优先级抢占、不做后台复杂运维大盘 UI（首期只提供只读 `Stats(ctx)` 与按 ID 重试接口）。

---

## 一、铁律与红线

1. **零新增第三方依赖**：`go.mod` / `go.sum` 零改动。
2. **明确的投递保证语义**：本队列严格保证 **“至少一次投递（At-least-once），消费者负责业务幂等”**，不虚称“恰好一次”。
3. **确定的 `EnqueueTx` 与 provider 注入契约**：
   - PG provider 通过显式 `NewPostgresProvider(db *gorm.DB, opts ...PostgresOption)` 注入 DB 并在 `pkg/queue` 工厂登记 `"postgres"`；
   - `queue.EnqueueTx(ctx, tx, taskType, payload, opts...)` 明确行为：
     - 若 `tx == nil` 则尝试从 `database.ActiveTx(ctx)` 获取；若仍无活跃事务，**返回确定错误 `ErrTxRequired`**（绝不静默退化成非事务写入）；
     - 若当前启用的不是 PG provider（且不是测试 `memory` 替身），**返回确定错误 `ErrTxEnqueueUnsupported`**。
4. **短事务原子领取 + 租约代次保护（防旧 worker 迟到覆盖）**：
   - 领取任务用**极短事务**：`SELECT ... FOR UPDATE SKIP LOCKED` 取出任务 → 立即更新 `state = 'running'`, `lease_owner = $workerID`, `lease_epoch = lease_epoch + 1`, `lease_until = $now + $leaseTTL`, `attempt = attempt + 1` → 立即提交释放行锁；
   - 执行任务期间由独立心跳定期续租（`WHERE id = $id AND state = 'running' AND lease_owner = $owner AND lease_epoch = $epoch`）；
   - **完成 / 重试 / 死信写回均必须带上 `AND lease_owner = $owner AND lease_epoch = $epoch`**：若受影响行数为 0，说明租约已被回收且新 worker 已接手，旧 worker 必须放弃写回并记 warn 日志，**绝不覆盖新租约**！
5. **数据库接入（空库 vs 已有库）**：
   - 空库：经 `public/schema` 全量 `schema.Apply` 验证；
   - 已有库：先运行 `scripts/schema-adopt.sh` 核验仅新增 `sys_jobs` / `sys_schedule_runs`，执行实际建表 DDL 后再登记水位。
6. **严禁 `git add -A`**。

---

## 二、分阶段实施清单

### 阶段 48A：PG 事务型持久化队列（`pkg/queue/provider/postgres.go`）
1. **表结构**（`public/schema/tables/sys_jobs.sql`）：
   - 列：`id bigserial PK`、`queue varchar(64)`、`kind varchar(128)`、`payload jsonb`、`state varchar(24)`（`available` / `running` / `completed` / `retryable` / `discarded`）、`priority smallint`、`attempt int`、`max_attempts int`、`unique_key varchar(191)`、`run_at timestamptz`、`lease_owner varchar(128)`、`lease_epoch bigint DEFAULT 0`、`lease_until timestamptz`、`last_error text`、`create_time timestamptz`、`update_time timestamptz`。
   - 索引：`(queue, state, run_at, priority DESC, id)`；`(state, lease_until)`（僵死回收用）；部分唯一索引 `UNIQUE (unique_key) WHERE unique_key <> '' AND state IN ('available', 'running', 'retryable')`。
2. **核心实现**：短事务领取、租约代次校验、长任务自动续租、指数退避重试、超限转 `discarded`、僵死任务超时回收、优雅停机等待在途 job 完成、只读 `Stats(ctx)` 与 `RetryDiscarded(ctx, id)`。
3. **必测故障与并发场景（`pkg/queue/provider/postgres_test.go`）**：
   - **事务回滚后无 job；提交后 job 立即可见**；
   - **无活跃事务调 `EnqueueTx` 返回 `ErrTxRequired`；非 PG provider 返回 `ErrTxEnqueueUnsupported`**；
   - **worker 崩溃模拟**：租约到期后新 worker 成功回收并递增 `lease_epoch`；
   - **旧 worker 迟到完成**：旧 worker 携带过期 `lease_epoch` 尝试标完成/重试时被拒绝，不覆盖新租约状态；
   - **长任务续租**：执行时间超过单次租约时长时续租生效，不被误回收；
   - **`SKIP LOCKED` 多 worker 并发消费不重复** + `unique_key` 幂等去重 + `-race` 全绿。

### 阶段 48B：声明式定时调度器（`pkg/schedule/`）
1. **明确锁与运行契约**（`pkg/schedule/scheduler.go`、`run_log.go`）：
   - **锁方案选定**：多实例防重统一采用 **PostgreSQL Transaction/Session Advisory Lock（`pg_try_advisory_lock`）**（零 Redis 依赖，进程崩溃连接断开自动释放），单机测试可切内存锁；
   - **时区明确**：每个任务可显式指定 `Location`（默认 `time.UTC` 或配置站时区，禁止隐式依赖宿主机本地时区）；
   - **错过触发（Misfire）策略**：默认 `SkipMisfire`（停机期间错过的历史点不雪崩补跑），可选 `RunOnceIfMissed`；
   - **停止契约**：`Stop(ctx)` 停止新触发并等待当前正在运行的任务完成直到 `ctx` 超时；
   - **运行记录保留**：`sys_schedule_runs` 记录每次执行（任务名、开始/结束时刻、耗时、状态、错误），并提供 `PruneRuns(ctx, keepDays)` 清理过期记录（默认保留 30 天）；
   - **可驱动假时钟**：调度器接收时钟接口（不仅读 `Now()`，还通过可驱动 `After/Tick` 或 `Advance` 通道触发），确保 `FakeClock.Advance(...)` 可确定性驱动调度触发而无需 `time.Sleep`。
2. **必测场景（`pkg/schedule/scheduler_test.go`）**：
   - `FakeClock` 推进精确触发多轮 Cron；时区切换边界；`WithoutOverlapping` 并发重叠拦截；错过触发不补跑风暴；任务 panic 恢复；`Stop(ctx)` 等待在途完成；运行记录落库与清理；`-race` 全绿。

---

## 三、定向验收命令

```bash
go test -race -count=1 -v ./pkg/queue/... ./pkg/schedule/... ./public/schema/...
go build ./... && go vet ./... && go test -count=1 ./public/test/architecture/...
```

## 四、提交规范
- `48A`：`feat(queue): 新增带租约代次校验的 PG 事务型持久化队列（T48-A）`
- `48B`：`feat(schedule): 新增可驱动时钟与 PG 防重锁的声明式定时调度器（T48-B）`
