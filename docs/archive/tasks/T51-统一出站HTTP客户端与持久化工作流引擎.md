# T51：统一安全出站 HTTP 客户端（`pkg/httpclient`）与持久化工作流引擎（`pkg/workflow`）

- **优先级**：P2（**51A 与 51B 分阶段独立验收、独立提交**）
- **状态**：待执行（契约已审核修订）
- **实物前置条件**（开跑前必须按实物验收，缺项立即报告停止，禁止临时另造实现）：
  - `51A`：依赖 `pkg/ssrf`（已有）、`pkg/clock`（已有）；
  - `51B`：依赖 `T48` 已落盘且验收通过——必须存在 `pkg/queue/provider/postgres.go`、`queue.EnqueueTx(ctx, tx, ...)`、`sys_jobs` 表及 `go test ./pkg/queue/...` 通过；同时依赖 `T47` 的 `pkg/database.WithTx` 与 `pkg/task`。
- **层归属与首期排除项**：
  - `pkg/httpclient` / `pkg/workflow`：纯基础设施，严禁 `import internal/**`；
  - `public/schema`：仅存放 `sys_workflows.sql` / `sys_workflow_steps.sql` 结构定义；
  - **首期排除项**：不做分布式跨进程编排 UI、不做可视化流程编排器、不做任意外部接口的“自动零副作用重放保证”。

---

## 一、铁律与红线

1. **零新增第三方依赖**：`go.mod` / `go.sum` 零改动。
2. **诚实的幂等与副作用边界**：工作流引擎只能保证**已成功记账的步骤（`sys_workflow_steps.status = 'completed'`）在重放时直接返回缓存输出**；若在「外部副作用已成功、步骤完成记录尚未落库」的窗口内进程崩溃，重放时会再次调用该步骤——因此凡涉及外部副作用的步骤**必须在契约上要求调用方提供幂等键（`IdempotencyKey`）、结果回查函数或显式未知结果处置策略**，严禁虚称“引擎自动保证外部不重复扣款”。
3. **安全拨号防 DNS Rebinding**：`pkg/httpclient` 必须在自定义 `DialContext` 中先解析 IP、逐一经 `pkg/ssrf` 校验通过后再**直接拨号已校验的具体 IP**（而非只校验 URL 主机名再重新解析）；同时约束 `CheckRedirect`（每跳重新走安全校验并限最大跳数）与代理配置（默认忽略不可信环境变量代理 `Proxy: nil`）。
4. **数据库接入（空库 vs 已有库）**：
   - 空库：经 `public/schema` 全量 `schema.Apply` 建表并通过 `go test ./public/schema/...`；
   - 已有库：先运行 `scripts/schema-adopt.sh`（默认只核验）确认仅新增 `sys_workflows` / `sys_workflow_steps` 两张表，执行实际建表 DDL 后再按规程登记 `sys_baseline` 水位（严禁把刷新摘要当成建表）。
5. **严禁 `git add -A`**。

---

## 二、分阶段实施清单

### 阶段 51A：统一安全出站 HTTP 客户端（`pkg/httpclient/`）
1. **核心能力**（`pkg/httpclient/client.go`、`dial.go`、`retry.go`、`fake.go`）：
   - 默认安全基线：单次超时 15s、最大响应体 10MB（`io.LimitReader` 硬截断并报 `ErrBodyTooLarge`）、默认 `Proxy: nil`、最大重定向 5 跳且每跳重验 SSRF、默认启用已校验 IP 直拨（仅显式 `AllowPrivateNet()` 可关闭）；
   - 自动透传 `X-Request-ID` / TraceID（从 `ctx` 读取）；
   - `GetJSON[R](ctx, url)` / `PostJSON[Req, R](ctx, url, body)`；
   - 重试策略：默认仅对幂等方法（`GET`/`HEAD`/`OPTIONS`）或显式带 `WithRetryable()` 的请求在网络错/429/5xx 下指数退避重试，遵守 `Retry-After`；
   - 按 Host 轻量熔断器（`clock.Now()` 驱动，支持确定性单测）；
   - 测试替身 `NewFakeClient(handler)`：按 Method/URL 匹配桩响应并记录所有出站请求供断言。
2. **必测故障与安全场景（`pkg/httpclient/client_test.go`）**：
   - 拦截环回/私网/云元数据 IP；拦截 302 重定向跳转到内网地址；校验直拨已验证 IP 防 DNS 重绑定；
   - 响应体超限截断报错；429 `Retry-After` 与 5xx 退避重试；非幂等 POST 默认不重试；熔断打开与半开恢复；`Fake` 桩断言；`-race` 全绿。

### 阶段 51B：持久化长周期工作流引擎（`pkg/workflow/`）
1. **表结构**：
   - `public/schema/tables/sys_workflows.sql`（`id`、`name`、`status`：`running`/`waiting`/`completed`/`failed`/`timed_out`、`lease_owner`、`lease_epoch bigint`、`lease_until timestamptz`、`input jsonb`、`output jsonb`、`wait_event`、`wait_until timestamptz`、`last_error`、`create_time`、`update_time`）；
   - `public/schema/tables/sys_workflow_steps.sql`（`workflow_id`、`step_key`、`status`、`output jsonb`、`attempts`、`last_error`、`create_time`、`update_time`，唯一键 `(workflow_id, step_key)`）；
   - `public/schema/tables/sys_workflow_signals.sql`（`workflow_id`、`event_key`、`dedupe_key`、`payload jsonb`、`consumed_at timestamptz`、`create_time`，用于承载先到信号与防重复信号）。
2. **首期核心原语**（`pkg/workflow/engine.go`）：
   - `Step[R any](w *Run, key string, fn func(context.Context, StepMeta) (R, error)) (R, error)`：`StepMeta` 显式提供确定性 `IdempotencyKey`（`workflowID + ":" + stepKey`）；已记账 `completed` 步骤直接返回缓存结果，未记账步骤重放时由业务方凭 `IdempotencyKey` 幂等执行或回查；
   - `AwaitEvent[E any](w *Run, eventKey string, timeout time.Duration) (E, error)`：优先消费 `sys_workflow_signals` 中已先到的未消费信号；无信号则以绝对时刻 `wait_until = clock.Now().Add(timeout)` 挂起并经 T48 `EnqueueTx` 投递超时唤醒任务；
   - `Engine.Signal(ctx, workflowID, eventKey, dedupeKey, payload)`：按 `dedupe_key` 幂等落表并在同事务经 T48 `EnqueueTx` 唤醒工作流；
   - `Sleep(w *Run, key string, d time.Duration)`：首次进入时持久化绝对到期时刻 `wake_at` 到步骤记录，重启/重放时保持原 `wake_at` 不变；
   - 租约代次保护（`lease_owner` + `lease_epoch`）：所有状态写回必须校验 `lease_epoch`，防止多 worker 抢占或旧 worker 迟到覆盖。
3. **必测故障与竞争场景（`pkg/workflow/engine_test.go`）**：
   - **崩溃窗口注入测试**：在「外部副作用已成功、步骤完成记录尚未落库」处注入崩溃，验证重启重放时收到相同的确定性 `IdempotencyKey` 并按业务幂等/回查正确收口；
   - **Signal 先到**：`Signal` 在工作流执行到 `AwaitEvent` 之前到达，工作流进入 `AwaitEvent` 时直接命中消费；
   - **重复 Signal**：相同 `dedupe_key` 投递两次只生效一次；
   - **Signal 与超时竞争**：同一时刻到达的信号与超时检查互斥裁决，仅一方胜出；
   - **多 worker 抢占**：并发领取同一 workflow 仅单方获得新 `lease_epoch`，旧 worker 写回被拒绝；
   - **重启后 Sleep 到期时刻不变**：基于 `pkg/clock` 验证重启重放不重新顺延 `wake_at`。

---

## 三、定向验收命令

```bash
# 51A 定向验收
go test -race -count=1 -v ./pkg/httpclient/...
# 51B 定向验收
go test -race -count=1 -v ./pkg/workflow/... ./public/schema/...
# 收尾编译与架构门禁
go build ./... && go vet ./... && go test -count=1 ./public/test/architecture/...
```

## 四、提交规范
- `51A`：`feat(httpclient): 新增默认 SSRF 校验直拨与 Fake 桩的统一出站客户端（T51-A）`
- `51B`：`feat(workflow): 新增带租约代次与确定性幂等键的持久化工作流引擎（T51-B）`
