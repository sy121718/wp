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

### 3.1 路由匹配优先级（`pkg/web`）

`pkg/web` 的索引分两部分：纯静态路径走 O(1) 哈希表，含参数的路径走段级前缀树。前缀树按段逐级下降，每一步依次尝试三条优先级（实现：`pkg/web/route_tree.go` 的 `matchTree`，规则注释在 `pkg/web/router.go` 的 `ServeHTTP`）：

| 优先级 | 段类型 | 例 |
|---|---|---|
| 1 | 静态子节点 | `/files/special` 的 `special` |
| 2 | 单段参数 `{id}` | 只匹配非空段 |
| 3 | 末尾通配 `{path...}` | 吞掉剩余整串，允许匹配空剩余段（`/files` 命中 `/files/{path...}`，参数为空串） |

- **与「先注册先匹配」的差异**：注册顺序不再决定优先级。先注册 `/files/{path...}`、后注册 `/files/special`，请求 `/files/special` 仍命中静态处理器。注册顺序唯一还起作用的地方是**同层同方法重复注册**：注册期不报错，前者保留、后者被遮蔽。
- **高优先级不是一路到底**：高优先级分支下降后若整条路径都拿不到当前方法的处理器，会回退到下一优先级继续尝试；它只决定同一层里先试哪一支。
- **静态表与动态树之间也有回退**：静态路径存在但方法不匹配（如只注册 `POST /users/new`，请求 `GET /users/new`）时不直接判 405，而是继续在前缀树里找当前方法（如 `GET /users/{id}`）；两侧都没有才汇总 `Allow` 头返回 405。
- **同层多个参数名不共享**：一层只对应一个参数子节点，参数名归各路由自己（`rt.paramNames`）。所以 `GET /x/{a}` 与 `POST /x/{b}` 各自可达、各自捕获自己的名字；`GET /x/{a}` 与 `GET /x/{b}` 属同方法重复注册，后者被遮蔽。
- **HEAD 与 GET**：没有显式注册 HEAD 时，HEAD 复用同一路径的 GET 处理器（状态码与响应头由 GET 处理器决定），显式注册的 HEAD 优先；`net/http` 在真机上仍按 HEAD 语义丢弃正文，路由层不额外处理正文。
- 回归测试：`pkg/web/router_priority_test.go`（`go test ./pkg/web/ -run 'TestRoutePriority'`）。

## 4. 模块装配与后台任务

- **显式组合根**：`internal/routers/` 按域拆分为 `install_foundation.go`、`install_content.go`、`install_commerce.go`、`install_wiring.go` 与 `routes.go`。
- **模块入口**：每个模块在 `inbound/http/<mod>_router.go` 暴露 `New<Mod>Module`、`Setup` 与可选 `Link`/`Tasks`。后台任务统一返回 `[]lifecycle.BackgroundTask`，由 `registerTasks` 接入并受 `BackgroundTasksWired` 门禁守卫。
- **前端生成资产**：`public/static/` 下的 `.min.js` / `.css` / `.gz` 与 `generated-contracts.js` 不入 git；克隆或修改 TS/CSS 后先运行 `go run ./cmd/assetbuild`。
