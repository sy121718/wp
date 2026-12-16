# `go_wp` Open API v1 与独立 AI 助手实施规格书（一次性切换版）

> **执行定位**：本文档是基于已拍板决策形成的**可直接编码实施规格书**：
> 1. **开发阶段零兼容、一次性切净**：不做过渡双轨，直接落地 Open API v1 与新版 AI 助手。
> 2. **彻底删除旧 MCP 栈**：一次性删除 15 个模块共 47 个 `inbound/mcp/*.go`、`pkg/mcp/`、`/mcp` 端点、`Platform.{Tools,Idem}` 与 MCP 开关；后续有外部接入需求时，再基于 Open API v1 外挂薄代理或 `gowp` CLI。
> 3. **同仓独立边界，保留并升级原 AI 运行链路**：保留现有深受认可的会话投影、Prompt 缓存前缀稳定（`stablePrefix`）、多轮 Tool Loop、SSE 流式推送（`/admin/ai/ask/stream`）、结果剪枝（`PruneToolResult`）与审计流水（`ai_tool_call_log`），仅将后端工具执行从「52 个硬编码 MCP 专线」替换成「**3 个元工具 + 短期 Acting-As Token + 进程内 `router.ServeHTTP` 直通 Open API v1**」。

---

## 一、决策定案与架构铁律

### 1.1 四条架构铁律

1. **业务零感知**：37 个业务模块只负责自身领域规则、HTTP 页面/JSON 入口与 Service，完全不知道 AI 助手、Agent、Prompt 或 MCP 的存在。
2. **权限唯一事实**：AI 助手与任意外部 Open API 调用方走**同一扇 HTTP 大门**，进程内 `router.ServeHTTP` 与公网 HTTP 共同经过 `Bearer Token → Scope ∩ Casbin → RLS 工程隔离 → pkg/binding 校验 → HTTP Idempotency-Key → 审计` 链路。
3. **底座与助手分家**：主系统仅保留极轻底层 LLM/Embedding 客户端（Provider 密钥管理、`Chat`、`Embed`、`ListProviders`），供 [translator.go](../internal/module/ai/outbound/l10ntranslator/translator.go)（`l10n`）与 [knowledge_service.go](../internal/module/knowledge/service/knowledge_service.go)（`knowledge`）单向调用；AI 助手层绝对禁止 `import` 任何业务模块包。
4. **运行链路保留、执行壳重构**：完整保留 [ai_session_chat.go](../internal/module/ai/service/ai_session_chat.go) 的优雅执行流（历史投影 → `maxToolRounds = 10` → SSE `chatWithEmit` → `appendToolEvent` → `ToolCallRecorder`），仅把 `ToolProvider` 切换为 Open API v1 元工具运行时，并补齐「`dryRun` 预演 + 人工确认卡片 + 预览卡片」安全闭环。

### 1.2 终态系统架构图

```mermaid
flowchart TB
    subgraph Clients["入口与消费者"]
        Browser["后台浏览器 (HTMX 4 + Jet HTML)"]
        AIFab["AI 悬浮窗 / 会话页 (ai-fab.ts + SSE)"]
        ExtAPI["外部系统 / 脚本 (Bearer PAT)"]
    end

    subgraph AssistantLayer["独立边界 AI 助手 (零业务模块 import)"]
        SessionLoop["会话主循环 (stablePrefix + Tool Loop + 剪枝 + 审计)"]
        MetaTools["3 个元工具运行时 (discover / call_api / guide)"]
        PendingStore["ai_pending_action (写拦截 + 确认状态机)"]
        InProcClient["进程内 HTTP 执行器 (router.ServeHTTP + Acting-As Token)"]
    end

    subgraph OpenAPIGate["go_wp 统一 Open API v1 网关 (/api/v1/**)"]
        AuthN["OpenAPIAuthMiddleware (PAT / 15m Acting-As Token)"]
        AuthZ["Scope ∩ Casbin + RLS 工程上下文"]
        IdemMW["HTTPIdempotencyMiddleware (Idempotency-Key + 409/回放)"]
        DryRun["dryRun=true 预演支持"]
        Spec["/api/v1/capabilities.json & openapi/{domain}.json"]
    end

    subgraph CoreBiz["go_wp 核心业务域 (CMS + Builder + 电商)"]
        AdminHTML["现有后台 Fragment / Page 控制器"]
        V1JSON["Open API v1 JSON 控制器 (复用同一 Service)"]
        BizSvc["各业务域 Service (零 AI / 零 MCP 感知)"]
        LLMBase["轻量 LLM / Embedding 底座 (服务 l10n / knowledge)"]
    end

    Browser --> AdminHTML --> BizSvc
    AIFab -- "POST /admin/ai/ask/stream & confirm" --> SessionLoop
    SessionLoop --> MetaTools
    MetaTools --> PendingStore
    MetaTools --> InProcClient --> AuthN
    ExtAPI --> AuthN
    AuthN --> AuthZ --> IdemMW --> DryRun --> V1JSON --> BizSvc
    MetaTools -. "按用户权限裁剪 Schema" .-> Spec
    BizSvc -. "l10n / knowledge 单向调用" .-> LLMBase
```

---

## 二、AI 助手完整运行链路与状态机（可直接编码契约）

### 2.1 运行链路对照：保留什么、升级什么

| 环节 | 现状保留与继承（来自 `ai_session_chat.go` 等） | 本次重构升级点 |
|---|---|---|
| **入口与上下文感知** | [ai_fab.html](../internal/templates/partials/ai_fab.html)、[ai-fab.ts](../pkg/view/ui/src/js/ui/ai-fab.ts) 携带 `CtxPath` / `CtxQuery` / `CtxTitle` 请求 `/admin/ai/ask/stream` | 延续既有入口与 `composeFabInput`，额外随请求读取当前用户与 `project` 上下文。 |
| **会话投影与缓存前缀** | `s.project` → `buildChatInput` → `stablePrefix(history, roundImages)` + `rounds`（保障 Prompt Cache 命中） | 100% 原样保留。 |
| **多轮推理主循环** | `for round := 0; round < maxToolRounds; round++`，最后一轮 `roundSpecs = nil` 强制收敛文字答复 | 100% 原样保留；遇到需人工拍板的写动作时提前挂起本轮并推确认卡片，待用户确认后无缝续跑下一轮。 |
| **工具列表 (`ToolProvider`)** | 原本是全站 52 个 `pkg/mcp` 工具一次性喂给模型 | 精简为 **3 个固定元工具**：`discover_capabilities`、`call_api`、`get_domain_guide`（大幅降低上下文占用）。 |
| **工具鉴权与执行** | 原先通过 `mcp.Registry` + `RouteAuthorizer` 调各模块 `inbound/mcp` | 改为签发 **15 分钟短期 Acting-As Token**，通过 `router.ServeHTTP` 直接请求 `/api/v1/**`，走完整 HTTP 中间件链。 |
| **写操作风控与幂等** | 原先靠模型自己传 `confirm=true` + `idempotencyKey`（模型可能幻觉自填 `confirm=true`） | **真实人机确认闭环**：运行时拦截所有写请求 → 自动先跑 `dryRun=true` → 落表 `ai_pending_action` → SSE 推送确认卡片 → 只有人类在前端点「确认」才带唯一 `Idempotency-Key` 提交。 |
| **事件持久化与审计** | `appendToolEvent`、`PruneToolResult`、`ai_tool_call_log` | 100% 保留；在流水元数据补充记录 HTTP 状态码、`method path` 与 `action_id`。 |

### 2.2 三元工具契约

助手运行时对模型仅暴露以下 3 个函数（Schema 固定、Token 极小）：

1. **`discover_capabilities(domain?: string)`**
   - `domain` 为空：调用 `GET /api/v1/capabilities.json`（仅返回当前用户有至少 1 条有权限端点的域目录、一句话说明与接口数）。
   - `domain` 非空：调用 `GET /api/v1/openapi/{domain}.json`（返回该域内**当前用户权限 ∩ Acting-As Scope** 允许的端点 `method`、`path`、`summary`、`params`、`requestBody` schema、`supportsDryRun`）。
2. **`call_api(method, path, query?, body?, reason?)`**
   - **`GET` 只读请求**：直接构造 `*http.Request`，注入 `Authorization: Bearer <acting-as-token>`，经 `router.ServeHTTP` 拿到响应 JSON → 经 `PruneToolResult` 剪枝返回给模型。
   - **`POST` / `PATCH` / `PUT` / `DELETE` 写请求**：
     - 助手运行时**强制拦截真实写入**（无论模型如何声明）；
     - 落库 `ai_pending_action`（状态 `pending`，生成系统级 `idempotency_key = uuid.NewString()`，绑定 `session_id` / `user_id` / 15 分钟过期）；
     - 若目标端点在 OpenAPI 元信息中标记 `supportsDryRun=true`，先自动调用带 `?dryRun=true` 的同一端点拿到影响面摘要、警告列表与 `previewUrl`；
     - 向模型返回挂起回执（告知模型“该操作已生成待确认卡片，等待用户点击确认，请简要向用户说明改了什么并停止猜测结果”），同时通过 SSE 流推送 **`action_confirm`**（与可选 **`preview`**）事件给前端。
3. **`get_domain_guide(topic: string)`**
   - 只读读取内置业务规则与操作手册（由原 `internal/module/ai/prompt` 迁移整理：`sales`、`customers`、`traffic`、`builder_nodes`、`theme_tokens`、`seo_checklist`）。

### 2.3 端到端运行与人工确认时序图

```mermaid
sequenceDiagram
    actor U as 后台用户
    participant UI as 前端交互 (ai-fab.ts / 会话页)
    participant Loop as 会话主循环 (ai_session_chat)
    participant Store as ai_pending_action
    participant Gate as Open API v1 网关 (ServeHTTP)
    participant Biz as go_wp 业务端点

    U->>UI: 将首页主标语改为「春季新品」并发布预览
    UI->>Loop: POST /admin/ai/ask/stream
    Loop->>Gate: 自动签发 15m Acting-As Token (userID, projectID, sessionID)
    Loop->>Gate: MetaTool discover_capabilities("pages")
    Gate-->>Loop: 返回当前用户有权的 pages OpenAPI 片段
    Loop->>Gate: MetaTool call_api(GET /api/v1/pages?keyword=/)
    Gate->>Biz: OpenAPIAuth + Casbin + RLS
    Biz-->>Loop: 返回 pageId 与 draftVersion=12
    Loop->>Gate: MetaTool call_api(PATCH /api/v1/pages/{id}/nodes/{nodeId}, body)
    Note over Loop,Store: 运行时拦截写动作 -> 落盘 pending_action -> 自动触发 dryRun=true
    Loop->>Gate: PATCH /api/v1/pages/{id}/nodes/{nodeId}?dryRun=true
    Gate->>Biz: 校验 + 预演计算 diff + CompileNodePreview
    Biz-->>Loop: dryRun 摘要 + warnings + previewUrl
    Loop->>Store: 保存 actionId, bodyJSON, idemKey=uuid-1, status=pending
    Loop-->>UI: SSE event: action_confirm + event: preview + 模型说明
    U->>UI: 查看预览卡片后点击「确认执行」
    UI->>Loop: POST /admin/ai/actions/{actionId}/confirm
    Note over Loop,Store: 校验 user_id == action.user_id && status == pending -> 锁定 executing
    Loop->>Gate: PATCH /api/v1/pages/{id}/nodes/{nodeId} (Header Idempotency-Key: uuid-1)
    Gate->>Biz: Auth + Casbin + IdemMW + 乐观锁写库
    Biz-->>Loop: 200 OK (draftVersion=13)
    Loop->>Store: 更新 status=executed, result_summary
    Loop-->>UI: 返回卡片已执行结果 (可选触发对话续跑确认已发布)
```

---

## 三、Open API v1 统一契约与底层基础设施规格

### 3.1 数据库结构一次性改造（`public/schema/tables/`）

严格遵守 `AGENTS.md`「`public/schema` 是唯一结构来源」规则：

1. **升级 [ai_access_token.sql](../public/schema/tables/ai_access_token.sql)**（升级为通用开放 API 令牌表，更名或原表扩展列以保持最小破坏；开发阶段可直接原地补列或重命名为 `api_access_token`）：
   - 新增字段：
     - `kind character varying(16) NOT NULL DEFAULT 'pat'`（`'pat'` 长期外部令牌 ｜ `'acting_as'` 会话级短期代调令牌）
     - `project_id character varying(64) NOT NULL DEFAULT ''`（可选绑定工程范围；空表示按用户实时权限跨已授权工程）
     - `session_id bigint NOT NULL DEFAULT 0`（`kind='acting_as'` 时关联 `ai_session.id`）
2. **替换 `ai_tool_idempotency.sql` → `public/schema/tables/api_idempotency.sql`**：
   - 删去旧 `ai_tool_idempotency.sql`（随 `pkg/mcp` 一起清理）。
   - 新建 `api_idempotency`：`id`、`actor bigint`、`method varchar(12)`、`route_pattern text`、`idem_key text`、`request_hash char(64)`、`status_code int`、`response_body jsonb`、`create_time timestamptz`；唯一索引 `uq_api_idempotency_key ON (actor, method, route_pattern, idem_key)`；保留 24h 清理窗口。
3. **新增 `public/schema/tables/ai_pending_action.sql`**：
   - 字段：`id bigint`、`action_uid varchar(36)`（公开唯一 ID）、`session_id bigint`、`user_id bigint`、`method varchar(12)`、`path text`、`query_json jsonb`、`body_json jsonb`、`dry_run_summary jsonb`、`idempotency_key varchar(64)`、`status varchar(16)`（`pending`/`executing`/`executed`/`cancelled`/`expired`/`failed`）、`result_json jsonb`、`expires_at timestamptz`、`create_time`/`update_time`。
   - 索引：`uq_ai_pending_action_uid(action_uid)`、`idx_ai_pending_action_session(session_id, id DESC)`。
4. **更新系统数据**：
   - [sys_config.sql](../public/schema/tables/sys_config.sql) 删除 `mcp_enabled` 初始项（保留 `ai` 配置组供后续开放开关按需扩展）。
   - [sys_menus.sql](../public/schema/tables/sys_menus.sql) 第 148 行菜单 `ai:token_list` 标题从「MCP 与外部访问」更新为「开放 API 令牌」（路径可迁 `/admin/ai/tokens` 或保留 `/admin/ai/mcp` 并改文案，词条同步更新）。

### 3.2 通用 HTTP 中间件与 OpenAPI 3.1 元数据底座

1. **`OpenAPIAuthMiddleware`**（`pkg/middleware`）：
   - 从 `Authorization: Bearer <token>` 解析 SHA-256 哈希，查令牌表核验：未撤销、未过期、所属后台账号启用。
   - **关键权限判定**：请求进入后由标准 `CasbinMiddleware()` 校验账号实时路由权限，同时叠加校验 `token.scopes` 必须包含该路由所需权限点（取交集）；对于 `acting_as` 令牌默认具备「与所属用户一致的当前 `/api/v1` 权限子集」，受 `maxScope` 白名单封顶。
   - 注入标准 `builtin.CurrentUserID` 与工程作用域上下文（与后台用户完全一致）。
2. **`HTTPIdempotencyMiddleware`**（`pkg/middleware`）：
   - 对 `/api/v1/**` 的写请求检查请求头 `Idempotency-Key`（关键写端点设为必填，缺省返回 `400`）。
   - 读取原始请求体算 `sha256`：命中同 key 同摘要直接回放缓存 JSON 与状态码并加头 `Idempotency-Replayed: true`；同 key 异摘要直接返回 `409 Conflict`。
3. **标准化机器错误体与 `DryRunResult`**：
   - 沿用 [pkg/response/response.go](../pkg/response/response.go) 的 `{code, message, data}` 结构；为绑定校验失败与冲突补充结构化 `data`: `{errorKey, details: [{field, code, message}], hint}`。
   - `DryRunResult`：`{DryRun: true, Summary, WouldAffectCount, Warnings, DiffPreview, PreviewURL}`。
4. **OpenAPI 3.1 自动生成器**：
   - 在 [named_route.go](../pkg/web/named_route.go) 扩展 `.OpenAPI(web.APIMeta{Domain, Summary, Req, Resp, SupportsDryRun, RequiresIdem})`（利用 `reflect.TypeOf` 从真实 `dto` 解析 `json`/`form`/`binding` 标签生成 JSON Schema）。
   - 对外暴露两个只读发现端点（经 `OpenAPIAuthMiddleware` 按调用者当前权限实时过滤）：
     - `GET /api/v1/capabilities.json`
     - `GET /api/v1/openapi/{domain}.json`

---

## 四、首批 7 个核心域 Open API v1 端点蓝图（一次性上线）

| 域 (`domain`) | 仓库复用基础 | 第一批 `/api/v1` 端点清单 | 特别说明 |
|---|---|---|---|
| **1. `projects`** | `/api/project/*`、`/api/theme/*` 全部已是 `.JSON()` | `GET /api/v1/projects`<br>`GET /api/v1/projects/{id}`<br>`GET /api/v1/themes/active`<br>`POST /api/v1/themes/preset` / `update` / `activate` / `import`<br>`GET /api/v1/themes/export` | 基本直接挂接新路径与 `APIMeta`；`update`/`preset` 带回 `ThemeContrastWarnings` 与 `dryRun` 影响页数。 |
| **2. `pages`** | `/api/page/*` 大部分已是 `.JSON()`；`/workbench/preview/node` 支持单节点编译 | `GET /api/v1/pages`, `GET /api/v1/pages/{id}`<br>`POST /api/v1/pages`, `DELETE /api/v1/pages/{id}`<br>`POST /api/v1/pages/{id}/build`, `publish`, `rollback`<br>`GET /api/v1/pages/seo/patrol`<br>**画布高层原子节点 API（新增）**：`POST /api/v1/pages/{id}/nodes/insert`、`PATCH /api/v1/pages/{id}/nodes/{nodeId}`、`POST /api/v1/pages/{id}/nodes/{nodeId}/move`、`DELETE /api/v1/pages/{id}/nodes/{nodeId}` | 禁止 AI 覆盖整棵文档树；4 个原子节点 API 强制 `expectedVersion` 乐观锁，且可调 `CompileNodePreview` 在 `dryRun` 返回 `previewUrl` / 片段检查结果。 |
| **3. `products`** | `list`/`get`/`variant/*` 已是 `.JSON()`；CRUD 目前为 `.Fragment()` | `GET /api/v1/products`, `GET /api/v1/products/{id}`<br>`POST /api/v1/products`, `PATCH /api/v1/products/{id}`, `DELETE /api/v1/products/{id}`<br>`POST /api/v1/products/variants/bulk-price` (`dryRun`+强制幂等)<br>`GET/POST /api/v1/products/{categories,brands,tags}` | 写接口复用 `productservice` 补薄 JSON 控制器。 |
| **4. `orders`** | 列表/详情/券/运单查询已是 `.JSON()`；写操作目前为 `.Fragment()` | `GET /api/v1/orders`, `GET /api/v1/orders/{id}`<br>`POST /api/v1/orders/{id}/ship`<br>`POST /api/v1/orders/{id}/cancel` (`dryRun`+幂等)<br>`POST /api/v1/orders/{id}/refund` (`dryRun`+幂等)<br>`GET /api/v1/aftersales`, `POST /api/v1/aftersales/{id}/resolve` | 全部直调已有 `orderservice`，不复制任何状态机校验逻辑。 |
| **5. `content`** | `/api/content/*`、`/api/media/*` 读/写接口已较完备 | `GET/POST/PATCH/DELETE /api/v1/articles`<br>`GET /api/v1/article-categories`<br>`GET /api/v1/media`, `POST /api/v1/media/upload`, `PATCH /api/v1/media/{id}`, `DELETE /api/v1/media/{id}` (`dryRun`), `GET /api/v1/media/{id}/references` | 对齐标准错误体与 `APIMeta` 描述；删媒体时 `dryRun` 返回真实引用列表。 |
| **6. `analytics`** | `/api/analytics/summary` 已有基础口；`seo` 已有概览/巡检服务 | `GET /api/v1/analytics/summary`<br>`GET /api/v1/analytics/top-products`<br>`GET /api/v1/analytics/orders-daily`<br>`GET /api/v1/seo/audit`, `POST /api/v1/seo/sitemap/sync` | 销售汇总口径直接对齐仪表盘与经营手册。 |
| **7. `blocks`** | `navigation` 读是 `.JSON()`；`block` 写是 `.Fragment()` | `GET /api/v1/blocks`, `GET /api/v1/blocks/{id}` (`ComponentInterface` Schema)<br>`PATCH /api/v1/blocks/{id}`<br>`GET /api/v1/navigations`, `POST /api/v1/navigations` | 模型向页面插全局块（`globalref`）前先查询变体与插槽契约。 |

---

## 五、一次性清理清单（彻底删除旧 MCP 栈）

编码落地时，**一次性同步执行**以下删除与清理动作，不保留任何旧 MCP 残余：

### 5.1 删除文件与目录
1. 删除 15 个模块下的全部 `inbound/mcp/` 目录（共 47 个 Go 文件）：
   `ai`、`analytics`、`block`、`comment`、`content`、`inventory`、`mail`、`media`、`membership`、`navigation`、`order`、`page`、`product`、`project`、`user`。
2. 保留并迁移领域手册内容：将 [ai_tools.go](../internal/module/ai/inbound/mcp/ai_tools.go) 的 `guide` 能力与 [prompt.go](../internal/module/ai/prompt/prompt.go) 整合为助手内置 `get_domain_guide`；删除原 `ai/inbound/mcp/` 与 `uiRenderTool` 旧代码（新 UI 预览卡片直接走结构化 SSE 事件 + 真实后台/预览渲染，不再由 MCP 工具拼规范）。
3. 删除整个 `pkg/mcp/` 包（13 个文件）。
4. 删除旧 MCP HTTP 端点与页面测试：
   - [ai_mcp_endpoint_handle.go](../internal/module/ai/inbound/http/ai_mcp_endpoint_handle.go)
   - [ai_mcp_handle.go](../internal/module/ai/inbound/http/ai_mcp_handle.go)（保留或改名为纯 `ai_tokens_page_handle.go` 用于后台开放 API 令牌管理）
   - [ai_perm_index_handle.go](../internal/module/ai/inbound/http/ai_perm_index_handle.go)（仅保留若 `openapi` 需要复用的 `PermIndex` 索引思路，移除 `mcp.Runner` / `NewToolProvider`）
   - `internal/module/ai/inbound/http/ai_mcp_page_test.go`（按开放 API 令牌页重写）与 `dual_entry_authorization_test.go`（按 Open API v1 与 Acting-As Token 双入口一致性重写）
   - [mcp_switch_result.html](../internal/templates/admin/ai/components/mcp_switch_result.html)，并简化 [mcp.html](../internal/templates/admin/ai/mcp.html) 去掉 MCP 启用开关区域，同步清理 [template_field_cases_test.go](../internal/templates/template_field_cases_test.go) 与 i18n 词条。

### 5.2 清理装配层与业务路由器耦合
1. [pkg/platform/platform.go](../pkg/platform/platform.go)：删除 `Tools *mcp.Registry`、`Idem mcp.IdempotencyStore` 与 `pkg/mcp` import。
2. [internal/routers/assembly.go](../internal/routers/assembly.go)、`install_wiring.go`、`install_insight.go`、[routes.go](../internal/routers/routes.go)（第 67 行 `w.platform.Idem = w.ai.Idem`）、[platform.go](../internal/routers/platform.go)（第 161 行 `"/mcp"` 绕过条目）、`cross_origin_test.go`：全部移除 `toolReg`、`Idem` 倒灌与 `/mcp`。
3. 14 个业务模块的 `*_router.go`：移除各自 `RegisterTools(...)`、`import ".../inbound/mcp"` 与 `import "go_wp/pkg/mcp"`。
4. [scripts/page-endpoint-authz-allow.txt](../scripts/page-endpoint-authz-allow.txt) 第 18 行：移除 `/mcp` 豁免项；确保所有 `/api/v1/**` 受 `check-permission-gaps.sh` 与 `check-page-endpoint-authz.py` 正常守护。
5. [w5_architecture_gates_test.go](../public/test/architecture/w5_architecture_gates_test.go)：将 `TestMCPInboundMustNotImportModelOrGorm` 升级为 **`TestNoMCPOrAIAssistantBusinessCoupling`**：
   - 断言全仓不得再出现任何 `internal/module/*/inbound/mcp` 目录或 `go_wp/pkg/mcp` 引用；
   - 断言 AI 助手包绝对禁止 `import` 任何非白名单业务模块（仅允许引用底层配置/鉴权或 `openapi` 基础门面）。

---

## 六、一次性落地执行顺序（6 个连续工作包 `OA-01` ～ `OA-06`）

> 全部工作包在单轮改造内连续交付，无兼容期、无新旧双轨共存：

| 工作包 | 核心范围与产出 | 依赖 | 核验标准 |
|---|---|---|---|
| **`OA-01` 拆旧立新底座** | 1. 一次性删净全部 47 个 `inbound/mcp`、`pkg/mcp`、`Platform.{Tools,Idem}`、`/mcp` 及 14 处 `RegisterTools`<br>2. 改造 Schema：`ai_access_token.sql`（支持 `pat`/`acting_as`）、`api_idempotency.sql`、`ai_pending_action.sql`、清理 `sys_config`/`sys_menus`<br>3. 落地 `OpenAPIAuthMiddleware`、`HTTPIdempotencyMiddleware`、`pkg/web` `.OpenAPI(...)` 元数据与 `/api/v1/capabilities.json`、`openapi/{domain}.json` | 无 | `go build ./...` 编译通过；令牌与幂等中间件单测全绿（含同 key 409 与重放）。 |
| **`OA-02` 首批 Open API v1（基础与内容域）** | 挂载 `projects/themes`、`content/media`、`blocks/navigation`、`analytics/seo` 共 4 域的 `/api/v1/**` 控制器，补齐 `sys_permission`/`sys_casbin_rule` 策略与标准化字段校验错误 | `OA-01` | 4 域 HTTP 集成测试 + `check-permission-gaps.sh` 全绿。 |
| **`OA-03` 首批 Open API v1（电商与建站核心域）** | 挂载 `products`（含 `dryRun` 批量改价）、`orders/aftersales`、`pages/builder/publish`（含 `nodes/{insert,patch,move,delete}` 与 `dryRun` 预演复用 `CompileNodePreview`） | `OA-01` | 4 个画布原子 API 与并发 `expectedVersion` 409 单测/集成测试全绿；`dryRun` 事务零副作用。 |
| **`OA-04` LLM 底座分离 + 新 AI 助手运行时** | 1. 抽离轻量 `llm` 底座保持 `l10n` / `knowledge` 原样可用<br>2. 重写会话循环 `ToolProvider` 为「Acting-As Token + 3 元工具 + 进程内 `ServeHTTP` + 写拦截落表 `ai_pending_action` + `POST /admin/ai/actions/{actionId}/{confirm,cancel}`」<br>3. 更新 SSE 流推 `action_confirm` 与 `preview` 事件 | `OA-02`, `OA-03` | `l10n`、`knowledge`、`ai/service` `-race` 测试全绿；真实写动作在确认前不落库、确认后带同一 `Idempotency-Key` 落库且二次确认不重放写。 |
| **`OA-05` 前端确认卡片与预览卡片 + 令牌页收口** | 1. 升级 [ai_fab.html](../internal/templates/partials/ai_fab.html)、[ai-fab.ts](../pkg/view/ui/src/js/ui/ai-fab.ts) 与会话详情页渲染 `action_confirm` / `preview` 卡片（遵守 Jet 模板与 HTMX/UI 规范，跑通 `assetbuild` + `tsgo`）<br>2. 令牌管理页去除 MCP 开关，收口为开放 API 令牌与调用审计说明 | `OA-04` | `assetbuild -check`、`check-ts-typecheck.sh`、`jetcheck` 与模板 render 测试全绿。 |
| **`OA-06` 门禁锁死与全仓终验** | 1. 升级 `TestNoMCPOrAIAssistantBusinessCoupling` 零容忍架构门禁<br>2. 同步 `public/lang/` 词条与后台菜单/权限对账<br>3. 执行全量回归与门禁 | `OA-05` | `go test -race ./...`（受影响全集）与 `bash scripts/check-all.sh --with-db` 全部 46+ 脚本通过。 |

---

## 七、关键约束与防回退检查表

1. **禁止助手包接触业务数据库与内部契约**：任何时候都不得为图省事在 `internal/module/ai` 内部直查商品/订单/页面表或引用业务 `contract`/`service`，全部走 `router.ServeHTTP` → `/api/v1/**`。
2. **禁止画布整树覆盖写**：AI 修改页面必须通过 `nodes/{insert,patch,move,delete}` + `expectedVersion` 乐观锁；遇 `409` 时由模型重读最新节点后重试或提示用户，绝不允许盲写整页 JSON 覆盖他人画布编辑。
3. **写确认权限强绑定**：`POST /admin/ai/actions/{actionId}/confirm` 必须核验当前登录用户 ID 与 `ai_pending_action.user_id` 一致，禁止代确认别人的待执行写操作。
4. **前端不拼死 HTML**：所有 AI 助手卡片样式、按钮文案（`t(...)`）与交互控件遵循仓库 Jet/TS 规范，通过 `cmd/assetbuild` 与 `check-ts-typecheck.sh` 验证。
