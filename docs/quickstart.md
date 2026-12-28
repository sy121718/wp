# 二开快速上手（Quickstart）

[AGENTS.md](../AGENTS.md) 维护架构通则、工作流程和任务技能索引。下文按任务给出起点，相关实现可从 [框架入口索引](framework-contracts.md) 和 [专题手册](guide/README.md) 继续查找。

## 配方 1：新增一个可视化组件

1. 运行脚手架生成组件目录（选项写在组件名之前；加 `-interactive` 可带交互 JS）：
   ```bash
   go run ./cmd/make-component -interactive mycard
   ```
2. 编辑 `pkg/builder/components/mycard/` 下的 `.go` / `.html` / `.css` 与测试，并在 `public/lang/{zh-CN,en-US}/<module>.json` 补齐词条。
3. 脚手架会刷新注册表。根据改动更新编辑器契约及前端资产，检查生成差异并验证目标组件。

   ```bash
   go run ./cmd/workbench-contracts
   go run ./cmd/assetbuild
   go test ./pkg/builder/components/mycard
   ```

## 配方 2：给模块新增一个跨模块依赖

1. 在**消费方**（例如 `product` 或 `order`）定义一个只包含所需方法的窄接口（或复用提供方 `contract/` 里的 `ProjectLister` / `ProjectIDs` 等窄接口）。
2. 在消费方 `inbound/http/<mod>_router.go` 的 `<Mod>Deps` 结构体加 1 个字段，并传给 `service`。
3. 在 `internal/routers/install_*.go`（或 `install_wiring.go` 的 `linkModules`）把上游服务赋值传入。
4. 编译受影响模块并验证真实调用链。按变更选取 `public/test/architecture/` 中的依赖方向、装配或契约用例。

## 配方 3：新增后台管理页面

从所属模块的路由与主 Handle 追到服务读口。先明确页面需要哪些原始事实，区分工程数据和站点范围。通过 `binding.Query[T]` 绑定查询，使用现有契约取得业务结果。页面结果形如 `return c.View(tpl, data), nil`，局部更新用 `c.Fragment` 或 `c.Block` 复用同一区域。详见 [请求绑定与响应](guide/http-and-writes.md)。

在 `internal/templates/admin/` 下参照 [后台部件手册](ui-components.md) 组织模板。回到模块的实际挂载点核对协议、Guard 和授权目标，按需同步数据库策略、权限目录与菜单。用目标角色验证真实 HTML、无权请求及写入后的结果。

## 配方 4：已有库受控升级（不重放终态 DDL）

`public/schema/` 是一表一文件的终态唯一结构源，已有库摘要不匹配时启动与 `-migrate-only` 都会拒绝重放 DDL。新增字段/索引/回填按四步执行：

1. **离线预检**：先阅读 [核验脚本](../scripts/schema-adopt.sh) 对临时库和权限的要求。确认目标后，不带 `--apply` 核验（已有水位加 `--refresh`），确认差异与多余表清单，并在隔离副本演练。
2. **受控变更 SQL**：在 `BEGIN; ... COMMIT;` 内先取会话咨询锁 `SELECT pg_advisory_xact_lock(hashtextextended(current_database() || ':go_wp_schema', 0));`，再执行幂等 DDL（如 `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS`）与数据回填，保留业务记录与运营配置。
3. **对账并刷新水位**：`bash scripts/schema-adopt.sh --db <DB> --refresh --apply`（核验与空库重放结构一致、必需系统键齐备后更新 `sys_baseline`）。注意：PostgreSQL `ALTER TABLE ... ADD COLUMN` 恒追加到表尾，因此终态表文件里新增列**也应追加到表尾**；若插在表中间，`schema-adopt.sh` 的 `pg_dump` 逐行 diff 会因列顺序不同拒接（语义等价但文本不同）。
4. **幂等复核**：应用在 `database.run_migrations=false` 下重启时会只读校验 `sys_baseline.manifest_sha256` 是否等于当前 `schema.Digest()`，旧水位/缺表/不可读都会拒绝接流量；再执行一次 `-migrate-only` 应无损幂等通过。

> **能力边界说明**：
> - `go run ./cmd/wp make:event` 生成的 `pkg/event` 监听骨架当前**未在应用组合根全局装配 Bus**；如需持久异步投递，请优先使用 `make:job`（PG 队列支持 `queue.EnqueueTx` 与业务写入同事务提交）。
> - **知识库向量空间异步重建前置条件**（`knowledge:space:build`）：默认配置 `queue.enabled=false`、`queue.provider=asynq` 不支持事务型入队，调用 `POST /knowledge/spaces/build` 会返回 `503` 并提示所需配置；需显式设置 `queue.enabled: true`、`queue.provider: postgres`，并在消费实例（单实例即为本实例）设置 `queue.run_worker: true`。可用 `wp doctor -config <cfg>` 核对 `queue` 检查项。
> - **取消语义边界**：持久队列任务当前**没有任务级取消接口**。入队返回 `202` 后，客户端断开 HTTP 请求不会取消已落库的 `sys_jobs` 任务；服务层 `BuildSpace` 对单次执行 `context` 的取消/超时收尾仅作用于当次执行，不能等同为持久任务取消能力。
