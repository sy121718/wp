# 二开快速上手（Quickstart）

[AGENTS.md](../AGENTS.md) 维护架构通则、工作流程和任务技能索引。下文按任务给出起点，相关实现可从 [框架入口索引](framework-contracts.md) 和 [专题手册](guide/README.md) 继续查找。

## 接入普通后台模块

1. 运行 `go run ./cmd/wp make:module -display 公告 notice`。
2. 在[主路由](../internal/routers/modules.go)导入 `noticehttp "go_wp/internal/module/notice/http"`，向 `ModuleManifests()` 加入 `noticehttp.Manifest(),`。
3. 用 `go run ./cmd/wp serve` 生成接线并启动。已用 `bash scripts/dev.sh` 启动 Air 时，保存文件即可触发重建。
4. 直接运行 `go build`、`go test` 或 IDE 的 Go 配置前，先运行 `go run ./cmd/wp wire`。提交前用 `go run ./cmd/wp check` 核验并提交[生成的接线](../internal/routers/wiring_gen.go)。

路由、清单和可选任务共用这项登记。给已有模块增加路由时直接改模块内 `http/`。数据表、授权与验收步骤见[模块指南](guide/modules.md)。

## 配方 1：新增一个可视化组件

1. 运行脚手架生成组件目录（选项写在组件名之前；加 `-interactive` 生成 `enhance.ts` 与初始交互产物）：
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
2. 在消费方 `http/<mod>_router.go` 的 `<Mod>Deps` 结构体加 1 个字段，并传给 `service`。
3. 运行 `go run ./cmd/wp wire`。对照[积分模块示例](guide/modules.md#需要额外依赖时)确认字段来源。多个服务都满足接口时显式指定来源。无需调整主路由次序或手写构造调用。特殊适配和晚接见[装配指南](guide/modules.md#特殊依赖与初始化)。
4. 运行 `go run ./cmd/wp check`，编译受影响模块并验证真实调用链。按变更选取 `public/test/architecture/` 中的依赖方向、装配或契约用例。

## 配方 3：新增后台管理页面

从所属模块的路由与主 Handle 追到服务读口。先明确页面需要哪些原始事实，区分工程数据和站点范围。通过 `binding.Query[T]` 绑定查询，使用现有契约取得业务结果。固定页面的控制器用 `(any, error)` 返回服务结果，在模板头声明 `@route` 或在路由上绑定 `.Page(...)`，例如[知识库控制器](../internal/module/knowledge/http/knowledge_handle.go)与[对应模板](../internal/templates/admin/knowledge/index.html)。固定局部用 `.Fragment(...)` 或模板声明的块。需要按请求选择视图时，才用 `(web.Result, error)` 返回 `c.View`、`c.Fragment` 或 `c.Block`。详见 [请求绑定与响应](guide/http-and-writes.md)。

在 `internal/templates/admin/` 下参照 [后台部件手册](ui-components.md) 组织模板。回到模块的实际挂载点核对协议、Guard 和授权目标，按需同步数据库策略、权限目录与菜单。用目标角色验证真实 HTML、无权请求及写入后的结果。

## 配方 4：已有库受控升级（不重放终态 DDL）

结构终态见 [public/schema](../public/schema/)。已有库水位与当前摘要不符时，启动和 `-migrate-only` 都拒绝重放结构。先备份并在隔离副本演练受控 SQL，核对业务数据、运营配置和系统键，再按[脚本手册](../scripts/README.md#结构与现有库接入)核验目标库。

[接入脚本](../scripts/schema-adopt.sh)默认不写目标库。已有唯一水位时核验需带 `--refresh`，多行水位需先人工核对。核验通过后，新接入用 `--apply` 建立水位，已有水位用 `--refresh --apply` 刷新。普通核验和刷新遇到额外表即使为空也会拒绝。不要把 `--drop-extra` 加进升级流程，它与 `--apply` 同用会在完整核验前对额外表执行 `DROP TABLE ... CASCADE`，即使表内有数据。

## 异步任务与知识库向量重建

- `go run ./cmd/wp make:event` 生成的 `pkg/event` 监听骨架当前**未在应用组合根全局装配 Bus**；如需持久异步投递，请优先使用 `make:job`（PG 队列支持 `queue.EnqueueTx` 与业务写入同事务提交）。
- [向量重建](../internal/module/knowledge/service/knowledge_service.go)需可用的 AI 服务、向量存储和支持事务入队的持久队列。启用 `queue.enabled=true`、`queue.provider=postgres`，消费实例开启 `queue.run_worker=true`。服务检查到队列未初始化或不支持事务入队时返回 503。
- [后台路由](../internal/module/knowledge/http/knowledge_router.go)接收 `POST /admin/knowledge/spaces/build`，表单字段为 `project` 和 `space_id`。成功返回 HTTP 200 的 Action 回执，构建结果另用 `GET /admin/knowledge/spaces/build/status` 携同名查询参数读取 JSON。客户端断开不会取消已提交的持久任务，单次执行的超时或取消也只影响本次执行。
