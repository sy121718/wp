# 框架现行契约摘要

> 完整架构判据以根目录 [`AGENTS.md`](../AGENTS.md) 为唯一规则源；本文提炼自已归档的 [`docs/archive/TASK-framework-foundation.md`](archive/TASK-framework-foundation.md) 中当前仍生效的框架契约，方便二开速查。

## 1. 包与资产归属

- **渲染与公共 UI**：`pkg/view`（视图结果与成功/失败出口）、`pkg/view/jet`（Jet 引擎与 `t`/`tf`/`tn` 请求作用域）、`pkg/view/ui`（唯一公共 UI 控件与 `/static` 资产源）、`pkg/view/ui/icons`（唯一 SVG 图标源）。
- **构建与发布**：`pkg/builder`（可视化建站内核与 73 个内置组件）、`internal/builder/extensions`（13 个业务扩展组件）、`pkg/publish`（不可变 Artifact / PublicationStore / 回执收敛调度器）、`internal/builder/publish`（编译与发布适配层）。
- **横切基础设施**：`pkg/middleware`、`pkg/mcp`、`pkg/seo`、`pkg/uispec`、`pkg/lifecycle`、`pkg/binding`、`pkg/facing`、`pkg/response`、`pkg/captcha`、`pkg/web/safepath`。`pkg/*` 严禁 import `internal/*`。

## 2. 数据库与结构唯一来源

- **唯一 DDL 来源**：`public/schema/`（一表一文件，按 `-- @phase pre|ddl|constr|idx|fk|comment|data` 分段）。`schema.Apply` 幂等装载并写 `sys_baseline` 水位；已无逐版本迁移链。
- **表归属**：一表一模块读写；跨模块读走 `contract`。所有表接入 `pkg/rls.InProjectScope` 工程作用域隔离。

## 3. 请求绑定与响应协议

- **三大显式入口**（`pkg/binding`，禁止直接调 `ShouldBind*`）：
  - `binding.ParseForm[T]`：只读 body（支持 `urlencoded` 与 `multipart`）。
  - `binding.ParseJSON[T]`：只读 JSON body。
  - `binding.ParseQuery[T]`：只读 URL query。
  - 文件上传显式使用 `ginbinding.FormMultipart`。
- **响应协议**：后台页面 GET 与局部 HTMX 更新返回真实 Jet 模板 + 业务事实；数据消费者（API/MCP/编辑器 JSON）返回 `{code, message, data}` + 真实 HTTP 状态码。

## 4. 模块装配与后台任务

- **显式组合根**：`internal/routers/` 按域拆分为 `install_foundation.go`、`install_content.go`、`install_commerce.go`、`install_wiring.go` 与 `routes.go`。
- **模块入口**：每个模块在 `inbound/http/<mod>_router.go` 暴露 `New<Mod>Module`、`Setup` 与可选 `Link`/`Tasks`。后台任务统一返回 `[]lifecycle.BackgroundTask`，由 `registerTasks` 接入并受 `BackgroundTasksWired` 门禁守卫。
- **前端生成资产**：`public/static/` 下的 `.min.js` / `.css` / `.gz` 与 `generated-contracts.js` 不入 git；克隆或修改 TS/CSS 后先运行 `go run ./cmd/assetbuild`。
