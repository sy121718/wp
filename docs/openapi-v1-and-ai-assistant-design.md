# `go_wp` Open API v1 与独立 AI 助手架构设计方案

> **文档定位**：本文档定义 `go_wp` 下一阶段「**开放 JSON API v1**」与「**完全独立 AI 助手**」的解耦架构、协议契约与演进路线。
> 它接续 5-Wave 架构治理收口之后的工作，目标是将当前分散缠绕在 15 个业务模块中的 47 个 `inbound/mcp/*.go`（52 个工具、146 个重复入参结构体）彻底剥离，让 `go_wp` 回归纯粹的 **CMS + Visual Website Builder + Static Publishing Engine**，而让 AI 助手与 MCP 回归**持有用户同等权限的外部协议消费者**。

---

## 一、背景、现状诊断与核心设计原则

### 1.1 现状缠绕点盘点

对仓库实测盘点显示，当前 AI 能力与核心业务之间存在三处结构性缠绕：

1. **平台句柄反向耦合**：[pkg/platform/platform.go](../pkg/platform/platform.go) 在全局共享结构 `Platform` 中挂入了 `Tools *mcp.Registry` 与 `Idem mcp.IdempotencyStore`；组合根 [internal/routers/routes.go](../internal/routers/routes.go) 又将 `w.ai.Idem` 倒灌回 `w.platform.Idem`。
2. **15 个业务模块被迫维护双轨入口**：除 AI 模块外，另有 14 个业务模块（`analytics`、`block`、`comment`、`content`、`inventory`、`mail`、`media`、`membership`、`navigation`、`order`、`page`、`product`、`project`、`user`）全部内建了 `inbound/mcp/*.go`（全仓共 **47 个文件**、**52 个注册工具**），并在各自 `*_router.go` 中引入 `pkg/mcp` 实现 `RegisterTools(...)`。
3. **大量重复校验与结构体漂移**：由于历史 MCP 工具直接包装 `Service`，未经过 HTTP 绑定层，MCP 层手抄了 **146 个重复入参结构体**，并与 `dto/` 长期存在字段与校验漂移风险（当前 W5 已通过 `TestMCPInboundMustNotImportModelOrGorm` 冻结红线，禁止新直连数据库）。

### 1.2 形成原因：后台页面协议分叉

检查现有路由实现（如 [product_router.go](../internal/module/product/inbound/http/product_router.go)、[order_router.go](../internal/module/order/inbound/http/order_router.go)、[block_router.go](../internal/module/block/inbound/http/block_router.go)）可见：
- 大部分查询类 `/api/*/list`、`/api/*/get` 已声明 `.JSON()`；
- 但大量业务写操作（如商品增删改、订单创建/发货/取消/退款、区块保存）为了配合后台 HTMX 局部更新，挂在了 `.Fragment()` 上直接返回 Jet HTML 片段。
- 早期为了不让 AI 去解析 HTML，才从每个模块内部另起了一套平行 `inbound/mcp` 通道，最终造成「一个业务功能两套入口、两份 DTO、一套全局幂等/工具注册表倒灌」。

### 1.3 四条架构铁律

1. **业务零感知**：业务模块只负责自身领域规则与 HTTP/Service 实现，完全不知道 AI 助手、Agent、Prompt 或 MCP 的存在。
2. **权限唯一事实**：AI 助手、外部 Agent（Claude Code / OpenClaw 等）、薄 MCP 代理与第三方 ERP，全部走**同一扇 HTTP 大门**，严格复用同一套 `Bearer Token → Scope ∩ Casbin → RLS 工程隔离 → pkg/binding 校验 → 审计日志` 链路。
3. **底座与助手分家**：`go_wp` 主系统内仅保留轻量的底层大模型客户端（Chat / Embedding），供 `l10n`（译文翻译）与 `knowledge`（文档向量化）单向调用；「完整 AI 助手」作为纯 Open API 消费者彻底独立。
4. **协议与业务解耦**：MCP 回归其本质——开放 API 的一种 RPC 协议壳，由独立的 **OpenAPI → MCP Proxy** 统一承接，同时辅以 **`gowp` CLI** 直接调用 Open API v1。

### 1.4 目标终态架构图

```mermaid
flowchart TB
    subgraph Clients["外部与前端消费者"]
        Browser["后台浏览器 (HTMX 4 + Jet HTML)"]
        AIUI["AI 助手交互面板 (独立前端/浮窗)"]
        ExtAgent["外部 Agent (Claude Code / OpenClaw)"]
        MCPClient["MCP 客户端 (IDE / 桌面端)"]
    end

    subgraph DecoupledAI["独立 AI 助手与协议适配层 (零业务依赖)"]
        Assistant["AI 助手核心 (LLM 路由 / 会话 / 元工具 / 确认卡片)"]
        CLI["gowp CLI (读取 OpenAPI + PAT)"]
        MCPProxy["薄 OpenAPI -> MCP Proxy (tools/list + tools/call 转发)"]
    end

    subgraph OpenAPIGate["go_wp 统一 Open API v1 网关层"]
        AuthN["Bearer PAT / Acting-As Token 认证"]
        AuthZ["Scope ∩ Casbin + RLS 工程作用域"]
        IdemMW["HTTP Idempotency-Key 中间件"]
        DryRunMW["dryRun=true 预演与影响面封装"]
        OpenAPISpec["/api/v1/capabilities.json & openapi/{domain}.json"]
    end

    subgraph CoreApp["go_wp 主业务核心 (CMS + Builder + 电商)"]
        AdminHTML["后台 HTML/Fragment 入口 (/admin/**, 现有 Fragment)"]
        JSONHandlers["Open API v1 JSON 控制器 (/api/v1/**)"]
        Services["各业务域 Service (零 AI / 零 MCP 感知)"]
        LLMBase["轻量 LLM/Embedding 底座 (仅服务 l10n / knowledge)"]
    end

    Browser --> AdminHTML --> Services
    AIUI --> Assistant
    Assistant -- "OpenAPI 发现 + Bearer Acting-As Token" --> AuthN
    ExtAgent --> CLI --> AuthN
    MCPClient --> MCPProxy --> AuthN
    AuthN --> AuthZ --> IdemMW --> DryRunMW --> JSONHandlers --> Services
    Assistant -. "进程内/直连只读 OpenAPI" .-> OpenAPISpec
    Services -. "l10n / knowledge 单向调用" .-> LLMBase
```

---

## 二、模块边界重组（留什么 / 迁什么 / 删什么）

| 现有资产 / 能力 | 现状位置 | 处置动作 | 目标归宿与原因 |
|---|---|---|---|
| **PAT 令牌签发与吊销** | [ai_provider.go](../internal/module/ai/service/ai_provider.go) (`AccessTokenService`)、`ai_access_token` 表 | **剥离并升级** | 迁出 `ai`，归入独立平台/鉴权能力（如 `internal/module/openapi` 或 `admin` 子域 `api_token`），支持「长期外部 PAT」与「短期 Acting-As Token」。 |
| **写操作幂等存储** | [ai_toolcall_audit.go](../internal/module/ai/service/ai_toolcall_audit.go) (`ToolIdempotencyStore`) | **下沉为 HTTP 中间件** | 升级为 `pkg/middleware` 的通用 `HTTP Idempotency-Key` 存储与中间件，所有 `/api/v1/**` 写接口与外部集成通用，不再从 `ai` 注入 `Platform`。 |
| **底层 LLM / Embedding 调用** | `ai/service` (`Chat`, `Embed`, `ListProviders`)、[translator.go](../internal/module/ai/outbound/l10ntranslator/translator.go)、[knowledge_service.go](../internal/module/knowledge/service/knowledge_service.go) | **精简保留** | 作为基础设施级 `llm` 能力保留（Provider 密钥托管、Chat、Embedding 协议适配），继续仅通过窄接口服务 `l10n` 与 `knowledge`，不包含会话与工具编排。 |
| **AI 会话 / 提示词 / 工具循环** | `ai/service/ai_session*.go`、`ai/prompt/`、`ai/inbound/http/ai_session_handle.go` | **迁移进独立助手** | 与所有业务域彻底断开，仅通过 HTTP Open API v1（或进程内 `ServeHTTP` 走同一条 HTTP 网关链）以当前用户身份工作。 |
| **15 模块 MCP 工具与注册底座** | `internal/module/*/inbound/mcp/*.go`（47 文件）、`pkg/mcp/`、`platform.Platform.{Tools,Idem}`、[routes.go](../internal/routers/routes.go) | **分阶段整体退役删除** | 仅保留 [ai_tools.go](../internal/module/ai/inbound/mcp/ai_tools.go) 中的领域手册作为助手内置 `Skills/Docs` 迁移出去，其余 47 个 Go 文件及 `pkg/mcp` 在 Phase 4 全量删除。 |

### 2.1 Acting-As Token（站内助手按用户权限代调设计）

当后台登录用户在界面打开独立 AI 助手时，AI 助手绝不使用超级管理员凭证或绕过路由直接调 Service，而是按如下机制获取授权：
1. **签发条件**：后台认证用户向令牌端点申请一张**短期 Acting-As Token**（TTL 默认 15 分钟，绑定 `user_id`、`project_id` 与本次 `assistant_session_id`）。
2. **权限不放大**：每次请求执行 `用户实时 Casbin 策略 ∩ Token Scope ∩ 允许开放的 Open API Scope`。即使 AI 模型提示词被注入，也绝不可能调用该登录用户本人无权的接口或跨工程读取数据（RLS 同步生效）。
3. **行为可追溯**：审计记录同时记下 `actor_user_id`（真实责任人）、`via_channel`（`assistant` / `cli` / `mcp_proxy` / `openapi`）与 `via_token_id`。

---

## 三、Open API v1 统一契约（AI-Friendly & 通用开放）

### 3.1 路由前缀与协议声明

- 所有开放端点统一挂载在 **`/api/v1/<domain>/...`**，全部使用 `pkg/web` 的 `.JSON()` 显式声明 `ProtocolJSON`，绑定统一经由 `pkg/binding`（`ParseJSON` / `ParseQuery` / `FormMultipart`）。
- 与现有后台接口的关系：
  - `/admin/**` 及既有 `.Fragment()` 写接口**原样服务人类浏览器与 HTMX**，互不干扰；
  - 凡同时被后台 HTMX（`Fragment()`）与 Open API v1（`JSON()`）消费的写动作，Controllers 分别做极薄的输入输出适配，**100% 复用同一个 `Service` 方法**（禁止在 `inbound/http` 复制第二段业务逻辑）。

### 3.2 统一响应与机器可读的字段级校验错误

沿用 [pkg/response/response.go](../pkg/response/response.go) 的 `{code, message, data}` 外壳，同时对 Open API v1 增加**面向机器/Agent 的结构化错误详情**：

```json
{
  "code": 400,
  "message": "请求参数校验失败",
  "data": {
    "errorKey": "errInvalidParam",
    "details": [
      { "field": "price", "code": "min", "message": "必须大于 0" },
      { "field": "expectedVersion", "code": "required", "message": "缺少乐观锁版本号" }
    ],
    "hint": "可先调用 GET /api/v1/products/{id} 获取最新 version 后重试"
  }
}
```

- LLM 和外部脚本拿到 `details[].field` 与 `hint` 后能够精确自我纠偏，而不需要去猜模糊的自然语言报错。
- 乐观锁冲突（如页面草稿、模板、商品变更）严格返回 HTTP `409 Conflict` 与当前服务端版本号，沿用 W3-03 建立的 `expectedVersion` 机制。

### 3.3 标准 HTTP `Idempotency-Key` 中间件

替代原来仅在 MCP 写工具里生效的 `ToolIdempotencyStore`：
- 适用范围：所有 Open API v1 非幂等写请求（`POST` / `PUT` / `PATCH` / `DELETE`），按端点元信息区分「可选」或「强制要求」。
- 去重键：`(actor_user_id, method, route_pattern, idempotency_key)` + 请求体 `body_sha256`，保留窗口 24 小时：
  - **首次请求**：执行业务 → 持久化响应状态码、JSON 响应体与 `body_sha256`。
  - **重复请求且请求体一致**：直接回放上次响应，并附带响应头 `Idempotency-Replayed: true`，绝不二次写库。
  - **重复请求但请求体不同**：直接拒绝 `409 Conflict`（同一幂等键不得被用于不同意图）。

### 3.4 高危写操作的 `dryRun=true` 预演契约

为配合独立 AI 助手的「操作前人工确认」与外部自动化脚本的灰度校对，批量/不可逆写端点统一支持 `?dryRun=true`（或请求体字段 `dryRun: true`）：
- 支持端点范围：批量改价、批量上下架、发布页面/站点、回滚版本、删除实体、修改站点主题。
- 执行机制：在同一鉴权、参数校验与（必要时）只读/回滚事务内估算真实影响范围，**不产生任何持久化副作用**。
- 标准返回结构：
  ```json
  {
    "code": 200,
    "message": "预演成功",
    "data": {
      "dryRun": true,
      "summary": "将更新 12 个 SKU 的销售价，预计平均降幅 10.0%",
      "wouldAffectCount": 12,
      "warnings": ["其中 2 个 SKU 将低于成本价"],
      "previewUrl": "/workbench/preview?pageId=..."
    }
  }
  ```

### 3.5 OpenAPI 3.1 自动化生成与渐进式能力发现

**关键原则：绝不将 50~100 个 Open API 端点一次性塞进大模型上下文**，而是在装配期自动生成轻量索引 + 按域切片 Schema：
1. **路由声明即文档**：在 `pkg/web` 的路由句柄上扩展轻量元数据声明（如 `.OpenAPI(Domain("products"), Summary(...), Req[T], Resp[R], DryRun(true))`），在启动或构建期工具（`cmd/openapi`）直接基于 Go 路由表与 `dto` Struct Tag（`json` / `form` / `binding`）生成 **OpenAPI 3.1 JSON**，保证文档与真实代码 0 漂移。
2. **两级按需发现端点**：
   - **`GET /api/v1/capabilities.json`**：仅返回按 `domain` 分组的能力目录（约 1~2KB，例如每个域的一句话说明 + 端点数量 + 所需最小权限提示），AI 助手首轮上下文只加载它（或加载摘要）。
   - **`GET /api/v1/openapi/{domain}.json`**：仅当模型确定需要操作某一域（如 `pages` 或 `orders`）时，才按需拉取该域的详细 OpenAPI Schema，且只返回**当前 Token 权限集合交集内**允许调用的端点（无权端点甚至不暴露给模型，节省 token 并避免无效试错）。

---

## 四、第一批 Open API v1 核心域端点蓝图（对照仓库现状）

不建议一次把全部 37 个模块全量开放。结合业务高频度与当前路由实测，第一批优先开放 **7 个核心域**：

| 核心域 | 仓库现状盘点 | 第一批 `/api/v1/<domain>` 重点端点 | 改造方式与治理要点 |
|---|---|---|---|
| **1. `projects` & `themes`** | `/api/project/*`、`/api/theme/{list,active,create,update,activate,preset,export,import,copy}` **全部已是 `.JSON()`** | `GET /projects`, `GET /projects/{id}`<br>`GET /themes/active`, `POST /themes/preset`, `POST /themes/update`, `POST /themes/import`, `POST /themes/activate` | 几乎零服务改造，挂接 `/api/v1` + OpenAPI 元数据；`theme/update` 与 `theme/preset` 附带 `ThemeContrastWarnings` 与 `dryRun` 影响页数预估。 |
| **2. `pages` & `builder` & `publish`** | `/api/page/*` 大部分已是 `.JSON()`；`/workbench/preview/node` 已支持单节点 JSON 预览 | **页面与发布**：`GET /pages`, `GET /pages/{id}`, `POST /pages`, `POST /pages/{id}/build`, `POST /pages/{id}/publish?dryRun=true`, `POST /pages/{id}/rollback`, `GET /pages/seo/patrol`<br>**画布高层原子节点 API（新增）**：`POST /pages/{id}/nodes/insert`, `PATCH /pages/{id}/nodes/{nodeId}`, `POST /pages/{id}/nodes/{nodeId}/move`, `DELETE /pages/{id}/nodes/{nodeId}` | **核心设计**：禁止让 AI 手搓整棵几千行节点树覆盖保存；通过 4 个原子节点接口 + `expectedVersion` 乐观锁精细改树，并自动返回 `/workbench/preview/node` 的局部片段校验结果与预览链接。 |
| **3. `products` & `catalog`** | `list`/`get`/`variant/*` 已是 `.JSON()`，但 `create`/`update`/`delete`/`bulk-price` 仍是 `.Fragment()` | `GET /products`, `GET /products/{id}`<br>`POST /products`, `PATCH /products/{id}`, `DELETE /products/{id}`<br>`POST /products/variants/bulk-price?dryRun=true`<br>`GET/POST /products/{categories,brands,tags}` | 写接口复用现有 `productservice` 补薄 JSON 控制器；`bulk-price` 强要求 `Idempotency-Key` 与 `dryRun=true` 预演护栏。 |
| **4. `orders` & `aftersales`** | 读端点与券/运单查询已是 `.JSON()`；订单建单/改态/取消/退款/售后写操作是 `.Fragment()` | `GET /orders`, `GET /orders/{id}`<br>`POST /orders/{id}/ship`, `POST /orders/{id}/cancel?dryRun=true`, `POST /orders/{id}/refund?dryRun=true`<br>`GET /aftersales`, `POST /aftersales/{id}/resolve` | 订单写动作复用意图明确的 `orderdto` 与已有 `orderservice`；取消/退款强制 `Idempotency-Key` + `dryRun`（或人工确认卡片）。 |
| **5. `content` & `media`** | `/api/content/*`、`/api/media/*` 读/上传/更新接口齐备 | `GET/POST/PATCH/DELETE /articles`, `GET /article-categories`<br>`GET /media`, `POST /media/upload`, `PATCH /media/{id}`, `GET /media/{id}/references` | 对接已有 `contentservice` / `mediaservice`，补齐 `Schema` 元数据与一致的 `{code, message, data}` 出口；`DELETE /media/{id}` 支持 `dryRun` 返回引用关系。 |
| **6. `analytics` & `seo`** | `/api/analytics/summary` 已有基础汇总；`seo` 已有概览与体检服务 | `GET /analytics/summary`, `GET /analytics/top-products`, `GET /analytics/orders-daily`<br>`GET /seo/audit`, `POST /seo/sitemap/sync` | 经营口径直接与后台仪表盘共用同一查询函数（如 W3-02/原 `guide` 中的电商订单与复购口径，同时固化进 OpenAPI 描述和助手知识文档）。 |
| **7. `blocks` & `navigation`** | `navigation` 读是 `.JSON()`；`block` 写是 `.Fragment()` | `GET /blocks`, `GET /blocks/{id}` (`ComponentInterface` Schema), `PATCH /blocks/{id}`<br>`GET /navigations`, `POST /navigations` | 让 AI 在向页面插全局块（`globalref`）前先通过 `GET /blocks/{id}` 读出 `Variants` 与类型化 `Props/Slots` 契约，避免幻觉传错属性。 |

---

## 五、独立「完整 AI 助手」架构设计

### 5.1 部署形态与隔离演进

- **演进原则**：逻辑边界从第一天起彻底物理隔离（通过架构门禁强制规定：**AI 助手包绝对禁止 `import` 任何 `internal/module/<business>`**）。
- **两步部署选择**：
  - **阶段 1（单二进制高效运行）**：以独立应用子系统或独立 `cmd/ai-assistant` 存在，与 `go_wp` 进程内通过 `http.Handler.ServeHTTP`（或环回 HTTP）通信，延迟微秒级、零额外运维组件，同时强制经过全部 HTTP 鉴权/RLS/审计/幂等中间件。
  - **阶段 2（需要独立扩缩容或对接多站点时）**：配置切换为指向公网/内网 `GOWP_BASE_URL` 即可直接拆分为独立进程或独立 Git 仓库，无需改一行核心业务代码。

### 5.2 AI 助手核心子系统与元工具设计

AI 助手不再静态绑定 50 多个业务 MCP 工具，而是只向模型暴露 **3 个高度内聚的元工具（Meta-Tools）** + 领域设计手册：

1. **`discover_capabilities(domain?)`**：拉取 `/api/v1/capabilities.json`（不传参数时）或 `/api/v1/openapi/{domain}.json`（指定域时），自动按当前用户 Token 权限裁剪可见端点。
2. **`call_api(method, path, query?, body?, dryRun?, idempotencyKey?)`**：以当前用户身份发起真实 Open API v1 调用：
   - **只读 GET**：直接执行、剪枝返回字段、记录流水。
   - **副作用写请求（POST/PATCH/DELETE）**：
     - 如果端点支持 `dryRun` 且模型尚未经用户确认，助手运行时**自动拦截真实写入**，强制先带 `dryRun=true` 执行预演；
     - 向前端流式输出**「操作确认卡片」（Action Confirmation Card）**，展示受影响对象、关键 Diff、风险警告与唯一 `pendingActionId`；
     - **只有人类用户在 UI 点击「确认执行」后**，才带着用户确认态与唯一 `Idempotency-Key` 真正提交写请求。
3. **`get_domain_guide(topic)`**：只读查阅独立助手自带的领域规范手册（整合原 `internal/module/ai/prompt` 的电商口径、站点页面 AST/ComponentInterface 建站规范、主题 Design Tokens 规范与 SEO 巡检清单）。

### 5.3 带预演确认与可视化预览的交互时序

```mermaid
sequenceDiagram
    actor U as 后台用户
    participant UI as AI 助手浮窗 UI
    participant Asst as 独立 AI 助手核心
    participant Gate as Open API v1 网关 (Auth / Casbin / RLS / Idem)
    participant Biz as go_wp 业务 API

    U->>UI: 把首页主标语改成「春季新品」，并帮我预览效果
    UI->>Asst: SSE 对话请求 (附带用户 Session -> 申请短期 Acting-As Token)
    Asst->>Gate: GET /api/v1/openapi/pages.json (Bearer Acting-As Token)
    Gate-->>Asst: 返回有权限的 pages 域 Schema (含 nodes/patch 契约)
    Asst->>Gate: GET /api/v1/pages?keyword=/
    Gate->>Biz: 走 Casbin + RLS 查询首页节点结构
    Biz-->>Asst: 返回首页 ID、节点 ID 与当前 draftVersion=12
    Asst->>Gate: PATCH /api/v1/pages/{id}/nodes/{nodeId}?dryRun=true (expectedVersion=12)
    Gate->>Biz: 预演变更 + 局部预览校验
    Biz-->>Asst: 返回 dryRun=true 差异摘要 + previewUrl
    Asst-->>UI: SSE 推送「修改确认卡片 + 预览卡片」
    U->>UI: 检查预览后点击「确认应用」
    UI->>Asst: POST /assistant/actions/{actionId}/confirm
    Asst->>Gate: PATCH /api/v1/pages/{id}/nodes/{nodeId} (Idempotency-Key=uuid-xxx)
    Gate->>Biz: Casbin + Idem 检查 + 乐观锁写库
    Biz-->>Asst: 200 OK (draftVersion=13)
    Asst-->>UI: 推送完成状态 + 刷新页面工作台视图提示
```

---

## 六、外部 Agent 双通道生态：`gowp` CLI 与薄 OpenAPI → MCP Proxy

把开放面彻底转成干净的 Open API v1 之后，外部生态无需在 `go_wp` 业务模块里写任何定制代码，即可天然获得两种更现代的接入方式：

### 6.1 `gowp` CLI（面向 Claude Code / OpenClaw / 运维自动化）

- **定位**：一个零业务耦合的命令行客户端（可随同仓 `cmd/gowp` 发布），通过环境变量 `GOWP_BASE_URL` 与 `GOWP_TOKEN`（PAT）直连 Open API v1。
- **核心指令**：
  - `gowp catalog domains` / `gowp catalog describe <domain>`：打印对应域的精简端点与必填参数说明。
  - `gowp call <METHOD> <PATH> [--dry-run] [--idem-key <uuid>] [-d @payload.json]`：直接请求并输出结构化 JSON，天然契合 Shell 管道与 Coding Agent 的按需调用习惯（上下文消耗仅为 52 个预装 MCP 工具 Schema 的 5%~10%）。
  - 按高频场景提供可读子命令糖（如 `gowp pages publish --id ... --dry-run`），底层依然全部翻译为 `/api/v1/**` 调用。

### 6.2 薄 OpenAPI → MCP Proxy（兼容原生 MCP 客户端）

- **定位**：给必须走 MCP 协议（`JSON-RPC 2.0 / tools/list / tools/call`）的桌面客户端或第三方 IDE 提供的通用协议适配器（代码量约 300~500 行，独立包 `cmd/mcp-proxy` 或网关入口）。
- **工作机制**：
  1. 启动或会话初始化时，使用调用方提供的 `PAT` 拉取 `/api/v1/capabilities.json` 与授权域的 `/api/v1/openapi/{domain}.json`。
  2. 支持两种模式暴露工具（配置开关）：
     - **精简元工具模式（默认推荐）**：暴露 `discover_capabilities` + `call_api` + `get_domain_guide`，彻底规避 50+ 工具塞爆 MCP 客户端上下文问题；
     - **域筛选平铺模式（兼容旧习惯）**：仅把用户配置启用的一到两个域（如 `products`、`orders`）的 OpenAPI 端点自动映射成扁平 MCP Tools，写工具自动注入 `confirm` 与 `idempotencyKey` -> 转发成 HTTP `Idempotency-Key`。
  3. 无论哪种模式，Proxy **不碰 DB、不引 `internal/module/**`、不做自建权限判定**，原封不动透传 `PAT` 给 Open API v1 鉴权。

---

## 七、分阶段实施路线图、架构门禁与风险控制

### 7.1 实施路线图（Phase 0 ～ Phase 4）

| 阶段 | 名称 | 核心产出物 | 前置依赖 | 退出验收门禁 |
|---|---|---|---|---|
| **Phase 0** | **开放底座剥离与防呆中间件** | 1. 剥离并升级 `AccessTokenService`（支持长期 PAT + 短期 Acting-As Token）<br>2. 在 `pkg/middleware` 实现通用 `HTTP Idempotency-Key` 中间件并移除 `Platform.Idem` 倒灌<br>3. 统一 `/api/v1` 机器可读字段错误格式与审计日志字段 | 无（基于当前 W5 收口基线） | 令牌单测、同 key 异体 409/同体重放测试全绿；`go_wp` 组合根不再把 `ai.Idem` 赋给 `Platform`。 |
| **Phase 1** | **OpenAPI 3.1 底座与第一批 7 域 API** | 1. `pkg/web` 路由 OpenAPI 元信息与 `/api/v1/capabilities.json` + `/api/v1/openapi/{domain}.json` 生成器<br>2. 上线第 4 章 7 个核心域 `/api/v1/**`（含 4 个画布高层原子节点 API 与高频 `dryRun=true` 预演） | Phase 0 | 所有新增 `/api/v1` 路由有完整 Casbin 策略登记、RLS 隔离验证与 HTTP 集成测试，OpenAPI JSON 通过规范校验。 |
| **Phase 2** | **独立完整 AI 助手与交互卡片** | 1. 抽出轻量 `llm` 底座专供 `l10n`/`knowledge`<br>2. AI 助手重构为仅依赖 Open API v1 的独立层（3 个元工具 + `dryRun` 拦截 + 操作确认卡片 + 预览卡片 + 领域手册 Skills）<br>3. 新增架构门禁：**禁止 AI 助手包 import 任何业务模块** | Phase 1 | E2E 测试验证助手仅凭登录用户 Acting-As Token 完成「查数 + 改页预演 + 人工确认提交」全链；越权调用被 HTTP 层拦截并返回清晰拒绝。 |
| **Phase 3** | **`gowp` CLI 与薄 MCP Proxy** | 1. 发布 `cmd/gowp` CLI 工具<br>2. 发布无业务依赖的通用 OpenAPI → MCP Proxy 替代旧 `/mcp` 端点内部实现 | Phase 1 | `gowp` 与 MCP 客户端通过同一 PAT 对 `/api/v1/**` 完成端到端验证，权限与网页端一致。 |
| **Phase 4** | **全面退役存量双轨 MCP** | 1. 删除全部 15 个模块共 47 个 `inbound/mcp/*.go`、`pkg/mcp`、`platform.Platform.Tools` 与所有 `RegisterTools`<br>2. 升级架构门禁：`TestMCPInboundMustNotImportModelOrGorm` 升级为 **全面禁止任何业务模块存在 `inbound/mcp` 目录或引用 `pkg/mcp`** | Phase 2、Phase 3 稳定切换 | `grep -rn 'inbound/mcp\|pkg/mcp' internal/` 结果为 0；全仓 `go test -race ./...` 与 `scripts/check-all.sh --with-db` 全绿。 |

### 7.2 关键风险与缓解措施

1. **风险：Acting-As Token 权限放大或会话越权**
   - *缓解*：签发绑定 `user_id` + `project_id` + `maxScope` + 短过期（15m），每次网关校验时仍实时查用户当前 Casbin 角色，管理员一旦被降权/禁用，已签发的短期 Token 立即失效。
2. **风险：后台 HTML（`Fragment`）与 Open API v1（`JSON`）双控制器逻辑漂移**
   - *缓解*：严格执行 `AGENTS.md` 分层规则——两个 HTTP 控制器只做 `binding.*` 绑定并调用**完全同一个 `Service` 方法**；Controller 中严禁出现第二段业务校验，由静态扫描门禁守住边界。
3. **风险：LLM 并发改页面树导致草稿覆盖**
   - *缓解*：高频原子节点 API 强制携带 `expectedVersion`（复用 W3-03 乐观锁，冲突一律返回 `409` + 最新版本号，禁止模型盲覆盖整棵文档树）。
4. **风险：大模型幻觉误删或批量改价失控**
   - *缓解*：高危接口强制启用 `dryRun=true` 两段式流程 + 助手层写拦截门禁 + 前端人工确认卡片 + `Idempotency-Key` 唯一提交，任何自动重试都不会造成多次扣减或重复改写。
