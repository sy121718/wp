# T53：一键全栈测试套件（`pkg/testkit`）、统一框架 CLI（`cmd/wp`）与内置诊断面板

- **优先级**：P2（**53A 测试套件、53B 统一 CLI、53C 诊断与链路追踪分阶段验收、独立提交**）
- **状态**：待执行（契约已审核修订）
- **实物前置条件**（开跑前按实物核验）：
  - `T46`（`cache.UseMemory`、`LocalCache.Stats`）、`T47`（`task.Runner.InFlight`）已落地；
  - 若 `T48`/`T51`/`T52` 某项尚未落地，诊断面板与测试替身对未启用组件必须优雅降级为 `"not_enabled"`，不强阻塞。
- **层归属与首期排除项（严守包边界）**：
  - **`pkg/testkit`**：仅放通用 HTTP 测试客户端、响应断言、`testing/synctest` 助手与依赖注入接口，**严禁 `import internal/**`**；
  - **真实应用装配测试夹具**：放在 `public/test/support/`（或由调用方传入应用工厂函数 `WithAppFactory(...)`），彻底隔离 `pkg` 与 `internal`；
  - **首期排除项**：诊断页仅提供只读指标视图（不做在线改配置/杀任务操作）。

---

## 一、铁律与红线

1. **零新增第三方依赖**：`go.mod` / `go.sum` 零改动。
2. **测试隔离与性能红线**：
   - **默认实例级测试依赖**：`testkit.New(t)` 默认构造**实例级**独立的内存缓存、队列、时钟与存储，确保两个并行 `Harness`（`t.Parallel()`）互不串态；若某项底层暂为包级替身（如 `cache.UseMemory(t)`），必须在文档和实现中显式标记不可并行（串行边界），防止隐藏数据竞争；
   - **PG 复用模板库克隆**：`WithPostgres()` 必须复用 `public/test/support` 既有的模板库克隆机制，**严禁逐用例重放全量 `schema.Apply`**（防测试耗时爆炸）。
3. **请求 ID 复用现有中间件**：先核查仓库现有请求 ID / TraceID 中间件，**复用现有实现不重复造轮子**，只补齐到 `task.Runner` 异步任务、SQL 慢查询日志与 `pkg/httpclient` 出站请求的透传链路。
4. **禁止生产代码 import `pkg/testkit`**：同步新增架构门禁守死边界。
5. **严禁 `git add -A`**。

---

## 二、分阶段实施清单

### 阶段 53A：一键全栈测试套件（`pkg/testkit/` + `public/test/support/` 夹具对接）
- `pkg/testkit/`：通用 `Harness`（独立实例级假时钟/内存依赖注入接口、HTTP 请求与状态/内容断言、`testing/synctest` 并发助手）；
- `public/test/support/`：提供复用 PG 模板库克隆的全栈应用工厂接入；
- 新增架构门禁：`TestProdDoesNotImportTestkit`；
- **必测场景**：两个并行 `Harness` 互不串态（缓存、队列、时钟完全隔离）；PG 夹具验证走模板库克隆而非逐用例重放 schema；`-race` 全绿。

### 阶段 53B：统一框架 CLI（`cmd/wp/`）
- 收口 `serve` / `make:module` / `make:component` / `make:job` / `make:event` / `build:assets` / `build:contracts` / `module:info` / `doctor`；
- 保留原有 `cmd/*` 薄壳委托，不破坏任何现有 `scripts/check-*.sh` 脚本；
- 必测：`cmd/wp` 子命令单测与 `go run ./cmd/wp doctor` 实跑通过。

### 阶段 53C：TraceID 全链路透传与内置只读诊断页
- 复用现有请求 ID 中间件，补齐异步 `task.Runner`、SQL 日志与 `httpclient` 出站透传；
- 新增后台只读诊断页 `/admin/system/diagnostics`（登记 Casbin 权限策略）：展示 Go Runtime、`sql.DBStats`、`LocalCache.Stats()`、`task.Runner.InFlight()`、队列积压；
- **必测场景**：未登录 401、无权限 403、授权管理员 200；某个可选组件（如队列/缓存）未启用时页面优雅降级展示而不报 500。

---

## 三、定向验收命令

```bash
go test -race -count=1 -v ./pkg/testkit/... ./cmd/wp/...
go run ./cmd/wp doctor
go build ./... && go vet ./... && go test -count=1 ./public/test/architecture/...
```

## 四、提交规范
- `53A`：`feat(testkit): 新增实例级隔离测试套件与防生产引入门禁（T53-A）`
- `53B`：`feat(cli): 统一框架入口 cmd/wp 与环境体检 doctor 命令（T53-B）`
- `53C`：`feat(diagnostics): 补齐 TraceID 异步出站透传与受权诊断页（T53-C）`
