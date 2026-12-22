# 二开快速上手（Quickstart）

> 下面三个高频配方直接对应当前仓库的自动化脚手架与门禁；详细规则见 [`AGENTS.md`](../AGENTS.md) 与 [`docs/framework-contracts.md`](framework-contracts.md)。
>
> 按主题查完整开发手册见 [`docs/guide/README.md`](guide/README.md)（模块装配 / 数据库与 RLS / 写端点 / 鉴权与访客面 / 可视化与发布 / 测试与门禁）。

## 配方 1：新增一个可视化组件

1. 运行脚手架生成组件目录（选项写在组件名之前；加 `-interactive` 可带交互 JS）：
   ```bash
   go run ./cmd/make-component -interactive mycard
   ```
2. 编辑 `pkg/builder/components/mycard/` 下的 `.go` / `.jet` / `.css` 与测试，并在 `public/lang/{zh-CN,en-US}/<module>.json` 补齐词条。
3. 重新生成组件注册表与前端资产并验证：
   ```bash
   go generate ./pkg/builder/... ./internal/builder/...
   go run ./cmd/assetbuild
   go test ./pkg/builder/components/mycard/... ./pkg/builder/...
   ```

## 配方 2：给模块新增一个跨模块依赖

1. 在**消费方**（例如 `product` 或 `order`）定义一个只包含所需方法的窄接口（或复用提供方 `contract/` 里的 `ProjectLister` / `ProjectIDs` 等窄接口）。
2. 在消费方 `inbound/http/<mod>_router.go` 的 `<Mod>Deps` 结构体加 1 个字段，并传给 `service`。
3. 在 `internal/routers/install_*.go`（或 `install_wiring.go` 的 `linkModules`）把上游服务赋值传入。
4. 运行编译与架构审计确认无环边/越界：
   ```bash
   go test ./internal/routers/... ./public/test/architecture/...
   ```

## 配方 3：新增一个后台管理页面（照 `masterdata` 模式）

> 新模块可先用 `go run ./cmd/make-module <name>` 生成标准六件套、后台模板桩与 schema/词条分片；再按下面步骤接组合根与权限。

1. 在 `internal/module/<mod>/dto/` 定义强类型 `Query` 与 `*PageResp`，在 `internal/templates/admin/<mod>/` 新增 Jet 模板（文案直接用 `t("key", "中文兜底")`）。
2. 在 `internal/module/<mod>/inbound/http/` 建页面 handler，使用 `binding.ParseQuery[T]` + `projectcontract.PickSelected` 选工程，调 `pageview.RenderPage(c, Tpl, data)`。
3. 在 `<mod>_router.go` 的 `Setup` 挂 `adminPages.GET("/...", mw.PageAuthz("/api/..."), h.Page)`，并在 `public/schema/tables/sys_permission.sql` / `sys_casbin_rule.sql` / `sys_menus.sql` 补权限与菜单行。
4. 验证页面渲染与权限对账：
   ```bash
   go test ./internal/module/<mod>/... ./public/test/<mod>/...
   ```

> 页面里的列表壳、表单壳、字段、抽屉、空态、分页与徽标一律按部件手册写：
> [后台 UI 部件手册](ui-components.md)。黄金样板是 `masterdata`（列表）与
> `inventory` 变动原因 / 仓库抽屉（表单与抽屉）。

## 配方 4：已有库受控升级（不重放终态 DDL）

`public/schema/` 是一表一文件的终态唯一结构源，已有库摘要不匹配时启动与 `-migrate-only` 都会拒绝重放 DDL。新增字段/索引/回填按四步执行：

1. **离线预检**：先在目标库只读跑 `bash scripts/schema-adopt.sh --db <DB>`，确认差异与多余表清单，并在隔离副本演练。
2. **受控变更 SQL**：在 `BEGIN; ... COMMIT;` 内先取会话咨询锁 `SELECT pg_advisory_xact_lock(hashtextextended(current_database() || ':go_wp_schema', 0));`，再执行幂等 DDL（如 `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS`）与数据回填，保留业务记录与运营配置。
3. **对账并刷新水位**：`bash scripts/schema-adopt.sh --db <DB> --refresh --apply`（核验与空库重放结构一致、必需系统键齐备后更新 `sys_baseline`）。注意：PostgreSQL `ALTER TABLE ... ADD COLUMN` 恒追加到表尾，因此终态表文件里新增列**也应追加到表尾**；若插在表中间，`schema-adopt.sh` 的 `pg_dump` 逐行 diff 会因列顺序不同拒接（语义等价但文本不同）。
4. **幂等复核**：应用在 `database.run_migrations=false` 下重启时会只读校验 `sys_baseline.manifest_sha256` 是否等于当前 `schema.Digest()`，旧水位/缺表/不可读都会拒绝接流量；再执行一次 `-migrate-only` 应无损幂等通过。

> **能力边界说明**：
> - `go run ./cmd/wp make:event` 生成的 `pkg/event` 监听骨架当前**未在应用组合根全局装配 Bus**；如需持久异步投递，请优先使用 `make:job`（PG 队列支持 `queue.EnqueueTx` 与业务写入同事务提交）。
> - **知识库向量空间异步重建前置条件**（`knowledge:space:build`）：默认配置 `queue.enabled=false`、`queue.provider=asynq` 不支持事务型入队，调用 `POST /knowledge/spaces/build` 会返回 `503` 并提示所需配置；需显式设置 `queue.enabled: true`、`queue.provider: postgres`，并在消费实例（单实例即为本实例）设置 `queue.run_worker: true`。可用 `wp doctor -config <cfg>` 核对 `queue` 检查项。
> - **取消语义边界**：持久队列任务当前**没有任务级取消接口**。入队返回 `202` 后，客户端断开 HTTP 请求不会取消已落库的 `sys_jobs` 任务；服务层 `BuildSpace` 对单次执行 `context` 的取消/超时收尾仅作用于当次执行，不能等同为持久任务取消能力。
