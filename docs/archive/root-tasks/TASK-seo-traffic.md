# docs/archive/root-tasks/TASK-seo-traffic.md — 「流量」SEO 与流量数据工作计划

> 状态：计划稿（2026-11-23），未开始实施。本文是这一域的唯一实施清单；
> 架构判据仍以 [AGENTS.md](AGENTS.md) 为准，本文只写本任务的范围、分层、数据与验收。
> 参考实现：[go_seo](../go_seo/)（MyGo SEO 工作台，下称“参考项目”）。
> 参考项目的能力证据见其文档目录下的 `01-product-spec.md`、`02-capability-matrix.md`、
> `03-implementation-plan.md`、`reference/report-*.json`；其中 GSC/GA4 真实登录读取
> 已于 2026-11-19 验证，DataForSEO 凭据已配置但未联网验证，付费接口与写入仍为
> `live_pending`。本文不把参考项目的 planned/live_pending 状态说成已完成。

## 1. 目标与边界

### 1.1 目标

把参考项目的 SEO 数据与任务能力，按 go_wp 的模块化、项目隔离和响应协议重建：

1. **接入**：Google OAuth 连接 GSC/GA4；DataForSEO 凭据与调用；凭据只在
   `管理 → 系统配置` 维护，按工程绑定具体属性。
2. **数据**：GSC 搜索表现、GA4 流量、索引与收录、Sitemap、站点抓取与规则证据；
   缺失值保持缺失，不把 null/partial 当 0。
3. **分析**：参考项目的报告族与主报告 sections，按固定证据与阈值重写为 Go 服务；
   先交付一组高价值报告，再扩全。
4. **研究**：DataForSEO 的关键词、SERP、竞品、内容机会等付费动作；任务可恢复、
   费用可追溯、预算可拦截。
5. **任务**：参考项目 Coordinator/Planner/Worker/Reviewer、审批、证据、预算、
   事件游标的 AI 工作流，落成 go_wp 的 AI 任务中心（管理 → 大模型 → 任务）；
   模型走 go_wp 现有 AI 供应商，
   工具走统一 MCP 注册表。
6. **界面**：`流量` 一级分组承载数据与分析页；`管理 → 系统配置` 承载全局连接；
   `站点设置` 承载每工程的属性绑定。
7. **知识库**：参考项目的 SEO 专用知识库升级为 go_wp 全项目可用的工程级知识库，
   文档、版本、分块、向量、检索、引用与任务结论都能被 SEO、内容、商品、客服等模块
   通过 contract 复用；不是 SEO 模块内部的私有表。管理页挂在 `内容 → 知识库`，
   与媒体管理并列；标准档用 PostgreSQL 自带的 `pg_trgm` + 生成 tsv + GIN。
   初始化管理可安装并验证 pgvector/zhparser/pg_jieba，有效果就启用；
   安装失败或基准不达标时自动回退标准档，不阻塞部署。
8. **Skills**：参考项目的原生 SEO Skills 升级为共享技能注册与原生工作流，
   技能只绑定内置工具/MCP，不执行旧脚本；先服务 SEO，再复用到其他模块。
9. **AI 能力目录**：模型供应商、AI 会话、AI 用量、MCP 与外部访问、工具调用审计、
   Skills、审核、任务统一挂在 `管理 → 大模型` 的三级菜单下，不散落到站点/流量。 

### 1.2 当前基线（已落地，不在本任务内重做）

- 一级菜单 `流量`（238）已建，包含：访问统计、SEO 控制台、重定向管理。
- `管理 → 系统配置`（239）已建，现有 `系统设置`（119，`/admin/system`）是其三级页面。
- 现有能力：`internal/module/analytics`（一方访问统计、现有 SEO 体检）、
  `internal/module/ai`（模型供应商、会话、工具调用审计、MCP 入口）、
  `pkg/mcp`（工具注册）、`pkg/lifecycle`（后台任务）、`pkg/crypto`（AES 加解密）、
  `projects.settings` 与项目级 RLS。
- 现有 SEO 体检页 `/admin/seo` 仍归 analytics；本任务不立即搬迁，先复用其权限与页面。

### 1.3 本轮不做

- 不移植 MyGo 桌面壳、兼容 CLI（59 命令/128 帮助入口）、Skills 市场/第三方脚本执行、
  建站与部署、IndexNow/IndexMySite 等写入动作（后续单独立项）。
- 不移植 Bing/Clicky/Simple Analytics/Ahrefs/Index My Site；第一版只做 Google +
  DataForSEO，provider 协议预留。
- 不把知识库做成 SEO 私有表：它归共享模块，SEO 只是第一个消费者。
- 不执行参考项目旧工作区的 Python/Node/shell 脚本；Skills 必须绑定原生 Go 工具。
- 不复制 ARTEX 代码（AGPL）；参考项目自身上游为 Apache-2.0，复制算法/夹具时
  按参考项目 `THIRD_PARTY_NOTICES.md` 记录归属与修改。
- 不做多租户 SaaS、计费门户、公开发行包。

## 2. 参考项目取舍

| 参考模块 | 处理 | 落点 |
|---|---|---|
| `internal/oauth`（loopback + PKCE + 刷新） | 重写为 Web OAuth 回调 | `internal/module/seo/outbound/google` |
| `internal/providers/google`（GSC/GA4/属性列表） | 移植接口语义与分页/时区/缺失规则 | `internal/module/seo/outbound/google` |
| `internal/providers/dataforseo`（客户端/13 动作） | 先移植 5 个只读动作 | `internal/module/seo/outbound/dataforseo` |
| `internal/dashboard`（GSC+GA4 首页聚合） | 重写为流量总览服务 | `internal/module/seo/service` |
| `internal/reports`（28 报告/15 sections） | 先移植 6–8 个高价值报告，阈值与夹具跟随 | `internal/module/seo/service/report` |
| `internal/research`（任务、计量、预算） | 移植任务持久化/续取/费用账本 | `internal/module/seo/service/research` |
| `internal/agent` + T02 任务内核（jobs/nodes/events/approvals/budgets） | 参考结构重写为 SEO 任务内核 | `internal/module/seo/service/job` + `public/schema/seo_job_*.sql` |
| `internal/knowledge`（documents/versions/chunks/spaces/retrieval/memories） | **升级为全项目共享模块**，按工程隔离 | `internal/module/knowledge` + `public/schema/kb_*.sql` |
| `internal/skills`（loader/snapshot/bindings/native） | **升级为共享技能注册**，先绑定原生 SEO/内容工作流 | `internal/module/skill` + `public/schema/skill_*.sql` |
| 桌面/CLI/MCP 兼容表面 | 不移植；SEO 能力以 go_wp 页面 + MCP 工具暴露 | `inbound/http`、`inbound/mcp` |
| SQLite/本地 JSON/loopback 回调 | 不使用；PG + 服务端 Web 回调 | `public/schema`、`internal/module/seo` |

**迁移判据**：只搬接口语义、算法、阈值、测试夹具和数据契约；不搬桌面运行时、
本地文件和上游 CLI 依赖。参考项目的 28 报告/13 动作/15 MCP 工具是能力上限，
不是第一版同时交付的清单。

## 3. 层归属

新增业务模块 `internal/module/seo/`，按 go_wp 六件套组织：

| 目录 | 职责 | 禁止 |
|---|---|---|
| `contract` | 给 routers/其他模块的接口与不可变 DTO | import 本模块 service/model |
| `dto` | 请求绑定与页面/JSON 响应对象 | 取词、业务规则 |
| `enums` | SEO 错误 key + 状态码、提供方/任务状态常量 | 中文文案、界面 key |
| `model` | `seo_*` 表访问、聚合查询、分页 | 跨模块表、业务规则 |
| `service` | 同步编排、报告算法、研究任务、预算、任务状态机 | 取词、拼 HTML、直接持有 `*gorm.DB` |
| `outbound/google` | OAuth、GSC、GA4、属性列表 | 读本模块 model/service |
| `outbound/dataforseo` | 付费研究 HTTP 客户端与动作映射 | 记录凭据、直接写业务表 |
| `inbound/http` | 后台页面与写端点 | 第二段业务逻辑、拼界面文案 |
| `inbound/mcp` | SEO 工具（后续阶段） | 重抄 dto 字段表、直连 model |
| `inbound/tasks` | 每日同步、报告重算、任务租约 | 业务规则 |

一方访问统计继续留在 `internal/module/analytics`；本模块通过 contract 读它，
或由页面并列展示。现有 `/admin/seo` 与 `/admin/page-redirects` 暂留原模块，
后续以路由迁移单独处理，不在本任务里顺手搬。

数据范围统一用 go_wp 的 `project_id`（uuid）：所有 `seo_*` 表带
`project_id` 外键与 `pkg/rls.InProjectScope` 作用域；不使用参考项目的
workspace/site 双 ID。跨工程读取一律为零结果，不把零值解释成“全部工程”。

### 3.1 共享模块（不是 SEO 私有）

| 模块 | 职责 | 依赖方向 |
|---|---|---|
| `internal/module/knowledge` | 文档、版本、分块、向量空间、检索、引用、任务结论记忆；工程级知识库 | `seo/content/product/... → knowledge.contract`；`knowledge → ai.contract`（embedding）；knowledge 不 import 业务模块 |
| `internal/module/skill` | 技能包/版本/启用范围/运行快照；只绑定内置 Go 工具与 MCP | `seo/content/... → skill.contract`；`skill → pkg/mcp`；skill 不 import 业务模块 |

- 知识库默认按工程隔离；跨工程/全局共享需显式命名空间（见开放问题），
  不允许相同 `doc_key` 在不同工程之间静默命中。
- 技能定义可以是全局的，启用与运行绑定到工程；运行快照记录版本、参数 hash、
  工具调用与证据，任务完成后可回溯。
- 两个模块都由 go_wp 的组合根装配，SEO 只是第一个消费者，不能把表建在 seo 模块内。

### 3.2 接口拆分原则（页面 ≠ 接口）

**一条接口只回答一个问题；页面是多个独立接口的组合。** 禁止为了“一屏能显示”
造一个把所有数据算完的 mega endpoint，也禁止把 Google、DataForSEO、绑定、同步
塞进同一个保存接口。

1. **页面壳**只做 GET HTML：选模板、带工程与权限事实；各区块由独立 HTMX
   接口渲染片段，可并行、可单独重试、可单独分页。
2. **读接口按维度/指标拆**：KPI、趋势、查询排行、页面排行、收录摘要、GA4 摘要
   各自一条；范围、维度、分页都是显式参数，不在服务端隐式合并。
3. **写接口按动作拆**：授权开始/回调/断开、保存凭据/测试连接、触发同步、
   发起研究、报价、轮询、取消、审批，各是一条；不提供“一把梭”的集成保存。
4. **长任务异步化**：报告运行、数据同步、付费研究、AI 任务都先落任务行，
   接口只返回任务事实；进度、事件、结果、取消分别查询。
5. **权限按接口声明**：同一页面里的敏感区块（同步、预算、凭据）不共用页面权限。
6. **协议各归其位**：页面与局部用 Jet HTML；MCP/外部数据消费者用 JSON
   `{code,message,data}`；不按 `HX-Request`/`Accept` 猜协议，不做 JSON→DOM 解释器。
7. **缓存按区块**：KPI/趋势等重查询可按 `project + range + 维度` 缓存；
   缓存命中不改变接口形状，也不把多个接口合并成一个。

接口清单（建议，最终以路由注册为准）：

| 领域 | 接口 | 作用 |
|---|---|---|
| Google 授权 | `POST /admin/system/google/connect` | 生成授权 URL + state/PKCE |
| | `GET /admin/system/google/callback` | 校验 state，换 token，落连接 |
| | `GET /admin/system/google/status` | 授权账号、scope、token 状态 |
| | `GET /admin/system/google/properties` | GSC 属性 + GA4 属性列表 |
| | `POST /admin/system/google/disconnect` | 撤销/删除连接 |
| DataForSEO | `POST /admin/system/dataforseo/save` | 保存凭据（加密） |
| | `POST /admin/system/dataforseo/test` | 非收费账号/连接测试 |
| | `GET /admin/system/dataforseo/status` | 验证状态与用量入口 |
| 数据库扩展 | `GET /admin/system/extensions/status` | pg_trgm/pgvector/分词扩展的可用与已装状态 |
| | `POST /admin/system/extensions/check` | 重新探测并刷新能力缓存（只读，不装包） |
| 工程绑定 | `GET/POST /admin/settings/traffic/binding` | 工程 GSC/GA4 属性绑定 |
| 同步 | `POST /admin/traffic/sync` | 触发一次采集（按工程/数据源） |
| | `GET /admin/traffic/sync/status` | 最近批次、配额、错误 |
| 流量总览 | `GET /admin/traffic/kpis` | GSC/GA4 KPI 与环比 |
| | `GET /admin/traffic/trend` | 日期趋势序列 |
| | `GET /admin/traffic/top-queries` | 查询排行 |
| | `GET /admin/traffic/top-pages` | 页面排行 |
| | `GET /admin/traffic/index-summary` | 收录摘要 |
| | `GET /admin/traffic/ga4-summary` | GA4 会话/用户/来源 |
| 搜索表现 | `GET /admin/traffic/search/summary` | 搜索合计 |
| | `GET /admin/traffic/search/rows` | 查询/页面/国家/设备明细 |
| 索引收录 | `GET /admin/traffic/index/summary` | indexed/not_indexed/total |
| | `GET /admin/traffic/index/reasons` | 未收录原因分布 |
| | `GET /admin/traffic/index/urls` | 原因下钻 URL |
| 报告 | `GET /admin/traffic/reports` | 报告目录 |
| | `GET /admin/traffic/reports/{id}` | 报告参数 schema |
| | `POST /admin/traffic/reports/{id}/run` | 发起运行（异步） |
| | `GET /admin/traffic/report-runs/{runID}` | 状态/结果/证据 |
| | `POST /admin/traffic/report-runs/{runID}/cancel` | 取消 |
| 研究 | `POST /admin/traffic/research/quote` | 报价/预估 |
| | `POST /admin/traffic/research/run` | 发起付费动作（预算预留） |
| | `GET /admin/traffic/research/tasks/{id}` | 轮询/结果/费用 |
| | `POST /admin/traffic/research/tasks/{id}/cancel` | 取消 |
| 知识库 | `GET/POST /admin/knowledge/documents` | 列表/导入 |
| | `GET/DELETE /admin/knowledge/documents/{id}` | 详情/删除 |
| | `POST /admin/knowledge/documents/{id}/versions` | 新版本 |
| | `GET /admin/knowledge/search` | 检索 + 引用 |
| | `GET /admin/knowledge/spaces` | 向量空间与重建状态 |
| 技能 | `GET /admin/ai/skills` | 技能目录 |
| | `POST /admin/ai/skills/{id}/enable` | 工程启用/停用 |
| | `POST /admin/ai/skills/{id}/run` | 运行（异步） |
| | `GET /admin/ai/skill-runs/{runID}` | 运行状态/证据 |
| 任务 | `GET /admin/ai/tasks` | 任务列表 |
| | `GET /admin/ai/tasks/{id}` | 任务详情 |
| | `GET /admin/ai/tasks/{id}/events` | 事件游标 |
| | `POST /admin/ai/tasks/{id}/approve` | 审批 |
| | `POST /admin/ai/tasks/{id}/cancel` | 取消 |
| 审核 | `GET /admin/ai/review` | 待复核结论 |
| | `POST /admin/ai/review/{id}/verdict` | 通过/打回（绑定证据与版本） |

示例：`/admin/traffic` 总览页的页面 handler 只渲染壳与各区块的加载占位；
KPI、趋势、查询排行、页面排行、收录摘要、GA4 摘要分别请求自己的接口，
各自带模板、权限、缓存与错误区。某个区块失败只影响该区块，不拖垮整页；
切换日期范围时只重取受影响的区块，不整页重算。

## 4. 数据模型（public/schema 一表一文件）

### 4.1 连接与绑定

- `seo_provider_connections`：id、provider（google/dataforseo）、account_email、
  credential_ciphertext、scopes、status、token_expires_at、last_refreshed_at、
  version、create_time/update_time；Google 授权与 DataForSEO 凭据都在这里。
- `seo_project_bindings`：project_id、provider、property（GSC 站点 URL 或 GA4
  property ID）、enabled、last_sync_at、sync_status、sync_error；唯一
  (project_id, provider)。
- 全局凭据的**界面**在 `管理 → 系统配置 → Google 授权 / DataForSEO`；
  每工程属性绑定在 `站点设置` 的「流量连接」区，避免跨站混用。

### 4.2 原始数据与证据

- `seo_collections`：project_id、provider、kind、source、status、range_start/end、
  dimensions、observed_at、warnings、row_count；一次抓取一行。
- `seo_raw_artifacts`：collection_id、sha256、body（jsonb）、observed_at；
  原始响应只追加，不覆盖。
- `seo_gsc_rows`：collection_id、search_type、data_state、query/page/country/device/
  appearance、clicks/impressions/ctr/position（可空 numeric）、dimensions/keys。
- `seo_ga4_rows`：collection_id、property_id、dimensions/metrics（jsonb）、metadata。
- `seo_index_snapshots`：project_id、observed_at、report_date、indexed、
  not_indexed、total、reasons（jsonb）、source、evidence。
- `seo_sitemap_urls`：project_id、url、lastmod、source、observed_at。
- `seo_crawl_runs` / `seo_crawl_pages` / `seo_crawl_links` / `seo_rule_findings`：
  抓取批次、页面证据、链接与规则命中（P3 再加）。

硬口径：`clicks/impressions/ctr/position` 可空；`indexed + not_indexed = total`
并与 reasons 守恒；GSC 的 `data_state`、`observed_at` 与报表 `range` 分开；
GA4 缺失键不写 0；Sitemap/Inspection 不能回填 Page Indexing 的“已收录”。

### 4.3 报告、研究与预算

- `seo_report_runs`：project_id、report_id、params、status、
  range_start/end、result（jsonb）、evidence、warning、started_at/finished_at。
- `seo_research_tasks`：project_id、provider、action、params、provider_task_id、
  status、cost、currency、requested_by、created_at/updated_at。
- `seo_usage_ledger`：project_id、provider、action、provider_task_id、cost、
  currency、occurred_at；只追加，幂等键防重复记账。
- `seo_budgets`：project_id、currency、limit_amount、reserved_amount、spent_amount；
  付费动作先预留、后结算，超额拒绝。

### 4.4 知识库（共享模块，`kb_*`）

参考项目 `0003_knowledge.sql` 的形状，按 `project_id` 重写：

- `kb_documents`：project_id、doc_key、doc_type、title、source_uri、license、
  visibility（project/restricted/private 等）、owner_module、deleted_at、
  create_time/update_time；软删除后检索立即不可见。
- `kb_document_versions`：document_id、version_no、content、content_sha256、
  source_uri、observed_at、is_current；修订生成新版本，不覆盖历史，
  每文档最多一个 current。
- `kb_chunks`：document_version_id、chunk_no、content、start_offset/end_offset、
  生成列 tsv（`simple` 配置 + GIN）；标准档中文子串用 `pg_trgm` GIN。
  初始化安装并通过效果验证后，可增加 zhparser/pg_jieba 的文本检索配置
  （列仍保留 simple/trgm 兜底，不把分词扩展设成唯一检索路径）。
- `kb_embedding_spaces`（可选档）：provider/model/revision/dimensions/distance/
  normalization、status（active/inactive/building）；换模型建新空间，旧空间保留回滚。
- `kb_chunk_embeddings`（可选档）：space_id、chunk_id、dim、`embedding vector(N)`；
  每个 space 固定维度，按维度建表/索引（首版可先固定默认模型维度 + HNSW）；
  不同空间/维度绝不混算。未启用 pgvector 时不建这两张表对应的语义检索路径，
  知识库按 keyword/trgm 正常工作。
- `kb_retrieval_runs` / `kb_retrieval_hits`：query、mode（keyword_only/hybrid）、
  space_id、rank、document_version_id/chunk_id、score、source、引用位置。
- `kb_conclusions` / `kb_memories`：任务终态沉淀与长期记忆；同工程去重，
  embedding 异步补算，失败不丢结论。

规则：知识库按工程隔离；`owner_module` 只标记来源，不限制其他模块检索；
跨工程/全局共享必须显式建模，不能让相同 `doc_key` 静默串站；模型/密钥不出现在
文档、向量、日志或普通业务 JSON 中。

### 4.5 技能（共享模块，`skill_*`）

参考项目 `skills/{loader,snapshot,bindings,native}` 的语义，表结构重写：

- `skill_packages`：skill_key、name、source、license、manifest（jsonb）、status；
  全局定义，不绑定工程。
- `skill_versions`：package_id、version、content_sha256、manifest、created_at；
  版本快照可回滚。
- `skill_bindings`：project_id、skill_id、enabled、config（jsonb）、updated_at；
  一个工程可选择启用哪些技能。
- `skill_run_snapshots`：run_id、skill_version_id、params_hash、manifest、
  result（jsonb）、evidence；运行必须可追溯。

规则：技能只绑定内置 Go 工具与 MCP，不执行旧脚本、不下载任意可执行包；
路径/符号链接越界、版本 hash 变化、越权工具调用直接失败；写动作仍走审批。

### 4.6 AI 任务内核（P7 再加）

参考项目 `0001_core.sql` 的 jobs/nodes/events/approvals/budgets/tool_calls，
按 project_id 重写为 `seo_jobs`、`seo_job_nodes`、`seo_job_events`、
`seo_approvals`、`seo_tool_calls`；事件序号单调、CAS 状态转换、租约与暂停/取消。
模型走 `internal/module/ai` 的供应商；工具走 `pkg/mcp` 统一注册表；
不复用参考项目的桌面执行壳。

### 4.7 PostgreSQL 利用与扩展策略

原则：**能装、有效果就装，统一交给系统初始化**；应用只探测能力，不在运行时
下载或编译。标准档保证零额外依赖也能跑，增强档由初始化脚本安装并验证。

- **标准档（默认兜底）**：`pg_trgm`（contrib）+ 生成 tsv（`simple`）+ GIN；
  中文子串/模糊检索、URL/查询匹配；JSONB GIN、分区/BRIN、批量 UPSERT、
  advisory lock、rollup、RLS 都只用核心或 contrib。
- **增强档（初始化安装）**：
  - `pgvector` + HNSW（按 space 固定维度）；
  - `zhparser`（依赖 SCWS）与 `pg_jieba`（依赖 cppjieba）中文分词；
  - 由初始化脚本按部署形态选择包安装或源码编译，成功后 `CREATE EXTENSION`
    并创建文本检索配置；失败不阻塞标准档。
- **效果门槛**：中文分词/向量不是装上就默认启用。用固定中文查询集对比
  trgm 与 zhparser/pg_jieba 的召回/排序，用向量对比关键词检索的命中质量；
  有明确提升才把对应能力设为默认，否则保留安装但不启用。基准与结论写入文档。
- **初始化管理**：`scripts/init-db-extensions.sh`（root/运维执行，幂等，
  `--check` 只检测，`--apply --with-pgvector --with-zhparser --with-pg-jieba`
  显式安装）与 `系统配置 → 数据库扩展` 状态页。脚本负责检查 PG 主版本/
  发行版包/编译依赖、安装、`CREATE EXTENSION`、验证、输出能力清单；
  页面只读探测并显示状态与操作指令，**不在 Web 里执行 root 安装**。
- **base.sql**：只写标准档确定可用的扩展（`pg_trgm`）；增强档扩展由初始化
  脚本创建，不写成硬依赖，避免标准部署因缺包迁移失败。
- **应用启动**：探测 `pg_extension`/`pg_available_extensions` 并缓存能力；
  缺向量/分词时按 trgm/keyword 工作，不静默报错；能力状态可在状态页重测。
- **部署初始化顺序**：安装 PG/Redis → `scripts/init-db-extensions.sh --check`
  （需要时 `--apply` + 对应 `--with-*`）→ `go run ./cmd -migrate-only` →
  启动服务；应用只在启动时探测，不承担安装。
- **镜像预装**：后期再考虑，不进入首版。

其余 PG 能力（与扩展解耦）：

- **JSONB**：维度/指标/元数据用 JSONB，按查询建 GIN（`jsonb_path_ops`）；
  高频过滤字段仍落结构化列，不用 JSONB 代替关系模型。
- **大表**：`seo_gsc_rows`/`seo_ga4_rows`/`seo_raw_artifacts` 按时间分区
  （月）+ `BRIN(observed_at)`；保留期用 drop partition，不做大范围 DELETE；
  真实数据量下先 EXPLAIN/基准，再决定分区键与索引。
- **批量写入**：同步用批量 UPSERT（`ON CONFLICT` 幂等）与
  `CreateInBatches`；只有基准证明需要时才评估 COPY，并按
  `raw_sql_boundary_test.go` 登记边界，不绕过门禁。
- **并发与一致性**：同步单飞用 `pg_advisory_lock`；任务租约用
  `FOR UPDATE SKIP LOCKED` + CAS；预算用 `numeric` 与事务内预留/结算。
- **聚合**：`seo_daily_metrics` 按 project/provider/date 增量 UPSERT，
  供 KPI/趋势/环比；复杂排名/窗口函数下推 SQL；物化视图只在基准证明
  必要时使用，刷新用 `CONCURRENTLY`。
- **隔离**：所有表 `project_id` + 组合外键 + RLS；不在应用层做“先查全站再过滤”。
- **类型**：指标 `numeric` 可空；时刻 `timestamptz`；报表日期 `date`；
  金额/费用用 `numeric`，不用浮点累计。

## 5. 页面、路由与权限

### 5.1 流量分组（页面随阶段上线，不提前挂空菜单）

| 页面 | 路由（建议） | 阶段 | 说明 |
|---|---|---|---|
| 总览 | `/admin/traffic` | P2 | GSC+GA4 KPI、环比、趋势 |
| 搜索表现 | `/admin/traffic/search` | P2 | 查询/页面/国家/设备 |
| 流量 | `/admin/traffic/analytics` | P2 | GA4 会话/用户/来源/落地页 |
| 索引与收录 | `/admin/traffic/indexing` | P3 | Page Indexing、Sitemap、原因 |
| SEO 体检 | `/admin/seo`（现有） | P3 | 产物体检，扩到规则证据 |
| 关键词与机会 | `/admin/traffic/keywords` | P5 | DataForSEO 研究结果与报告 |
| 报告 | `/admin/traffic/reports` | P4 | 报告目录、参数、证据、导出 |

### 5.2 系统配置

- `/admin/system/google`：OAuth Client ID/Secret、连接/重新授权/断开、
  授权账号、scope、token 状态、属性列表。
- `/admin/system/dataforseo`：API Login/Password、连接测试（非收费端点）、
  余额/验证状态、用量入口。
- `/admin/system/extensions`：数据库扩展状态页。显示 `pg_trgm`、`pgvector`、
  `zhparser`/`pg_jieba` 的可用/已装/版本、效果基准与当前启用的检索档；
  只读探测 + “重新检测”，不提供 Web 端 root 安装。缺失时显示初始化脚本命令：
  `scripts/init-db-extensions.sh --check` /
  `--apply --with-pgvector --with-zhparser --with-pg-jieba`。
- 密钥字段只显示“已配置”，写后不回显；加密存 `seo_provider_connections`，
  加密密钥走现有 cipher secret 配置，不写日志、不写 HTML、不进 DTO JSON。

### 5.3 站点设置

在 `/admin/settings` 增加「流量连接」区：当前工程的 GSC property、
GA4 property、启用的数据源、同步开关。一个工程第一版只绑定一个 GSC +
一个 GA4 属性；多账号/多属性后续再扩。

### 5.4 AI 能力（管理 → 大模型，三级菜单）

`大模型` 是二级目录，下面是三级页面；AI 相关能力不再挂在站点或流量：

```text
管理
└─ 大模型
   ├─ 模型供应商        /admin/ai/providers   （已落地）
   ├─ AI 会话           /admin/ai/sessions    （已落地）
   ├─ AI 用量           /admin/ai/overview    （已落地）
   ├─ MCP 与外部访问    /admin/ai/mcp         （已落地）
   ├─ 工具调用审计      /admin/ai/audit       （已落地）
   ├─ Skills            /admin/ai/skills      （P6）
   ├─ 审核              /admin/ai/review      （P7）
   └─ 任务              /admin/ai/tasks       （P7）
```

- 现有五项已从站点/管理二级迁入；Skills/审核/任务随对应阶段上线，不提前挂空链接。
- 模型供应商、会话、用量仍用现有页面与权限；MCP 与工具审计的权限不变。
- AI 任务只在这里展示，SEO 数据与报告仍在 `流量`；不要把任务中心塞回流量。
- 审核页承载 AI 输出/工具调用的复核结论；与「工具调用审计」的流水明细分开。

### 5.5 知识库与技能（全项目共享）

**知识库挂 `内容`，与媒体库并列**（页面随 P6 上线）：

- `内容 → 知识库`（排在媒体管理之后）：
  - 文档库：列表、导入、详情、版本、删除；按文档类型/来源/可见范围筛选。
  - 检索测试：查询、模式（keyword_only/hybrid）、引用到版本+分块+位置。
  - 向量空间（仅启用 pgvector 时显示）：provider/model/维度/状态、重建与回滚。
- `管理 → 大模型 → Skills`（共享工作流，页面随 P6）：
  - 技能目录：版本、来源、许可、依赖、启用范围。
  - 运行记录：参数、工具调用、证据、结果、失败原因。
- 知识库的消费入口不限于内容页：SEO 任务、内容写作/审核、商品文案、客服问答
  都通过 `knowledge.contract` 检索；技能通过 `skill.contract` 被各模块任务引用。
- 内容组的菜单数据在页面落地时再加，避免提前挂空链接；知识库的权限仍是
  `kb:*`，不因挂在内容组就复用文章权限。

### 5.6 权限

新增权限码（示例，最终以 seed 为准）：
`traffic:overview`、`traffic:search_view`、`traffic:analytics_view`、
`traffic:index_view`、`traffic:keywords`、`traffic:reports`、
`traffic:sync`、`traffic:budget`、
`sysconfig:google_manage`、`sysconfig:dataforseo_manage`、
`kb:read`、`kb:write`、`kb:retrieval`、`kb:embedding_manage`、
`ai:skill_read`、`ai:skill_manage`、`ai:skill_run`、
`ai:task_view`、`ai:task_manage`、`ai:review`。
现有 `seo:audit` 继续用。每个页面/写入口在 `sys_permission` +
`sys_casbin_rule` 各补一行；漏了就是 403，由 `check-permission-gaps.sh` 拦。
同一页面的敏感区块（同步、预算、凭据、向量重建）单独授权，不共用页面权限。

## 6. 分阶段计划

### P0 — 冻结计划与契约（本文）

- 产出：本任务书；确认参考项目路径、许可证边界、首批报告与 DataForSEO 动作。
- 验收：范围、非目标、数据硬口径、页面/权限清单评审通过；没有代码改动。

### P1 — 基础设施、初始化管理与设置页

- 模块骨架 `internal/module/seo`；`seo_provider_connections`、
  `seo_project_bindings` 表与 model/service；`pkg/crypto` 加密。
- **初始化管理**：`scripts/init-db-extensions.sh`（`--check` 只检测，
  `--apply` 显式安装可选扩展，幂等）；启动能力探测与缓存；
  `系统配置 → 数据库扩展` 状态页。标准档只要求 `pg_trgm`；增强档可显式安装
  pgvector/zhparser/pg_jieba，并跑中文检索与向量效果基准后再决定是否启用。
- `管理 → 系统配置 → Google 授权`：Web OAuth（PKCE + state）、回调、
  refresh token 加密、属性列表、断开；`DataForSEO`：凭据保存、非收费测试。
- `站点设置` 的流量连接区：GSC/GA4 属性绑定。
- 权限/词条/菜单 seed，schema 水位与重启。
- 验收：无凭据时显式 `dependency_missing`；密钥不回显、不入日志；
  OAuth state/PKCE 错误被拒；DataForSEO 测试端点只做账号读取；
  跨工程绑定互不可见；扩展缺失时标准档仍可启动并走 trgm；
  初始化脚本重复执行幂等；相关门禁与架构测试绿。

### P2 — GSC/GA4 采集与流量总览

- `outbound/google`：GSC Search Analytics（分页、searchType、日期时区）、
  URL Inspection 只读、GA4 runReport（固定 landing-pages + 明确扩展维度）、
  GSC/GA4 属性列表。
- `seo_collections`/`seo_gsc_rows`/`seo_ga4_rows`/`seo_raw_artifacts` 落库；
  每日同步任务（lifecycle）与手动补采；幂等、重试、配额与 partial 标记。
- 页面：总览、搜索表现、流量；与现有访问统计并列或互相链接。
- 验收：`TestMissingIsNotZero`、`TestWrongProperty`、`TestPagination`、
  `TestDateTimezone`、`TestGA4LandingPagesContract`、刷新单飞、
  跨工程隔离；真实账号仅单独授权后验证，缺账号标 `live_pending`。

### P3 — 索引、抓取与 SEO 体检

- `seo_index_snapshots`（Page Indexing 守恒）、`seo_sitemap_urls`、
  `seo_crawl_runs/pages/links/rule_findings`；抓取限速、robots、超时与取消。
- 扩展现有 `/admin/seo`：产物体检与抓取证据共用同一报告/证据输出。
- 验收：索引数量与原因守恒；缺失快照不回填；抓取夹具覆盖跳转、robots、
  JS 内容、错误页；partial 与空态不伪装成 0；`TestIndexConservation`。

### P4 — 报告与机会

- 报告引擎：按 `report_id` + 参数 schema 运行，输出
  `result/evidence/findings/caveats/provenance`，落 `seo_report_runs`。
- 首批报告（建议）：`search-performance-overview`、`quick-wins`、
  `striking-distance`、`second-page`、`ctr-underperformers`、
  `cannibalisation`、`index-coverage`、`audit-page`。
- 参考项目 `docs/reference/report-*.json` 作 golden 夹具，逐报告差分；
  位置 10/10.5/20/20.5、匿名查询缺失、空行与 partial 必须保留。
- 验收：`TestReportParity/<id>`、`TestPartialReportPreserved`、
  `TestMissingIndexSnapshot`；未移植报告保持未完成，不填“通过”。

### P5 — 关键词研究与 DataForSEO
	
- 动作先接：`keyword_metrics`、`ranked_keywords`、`serp`、`competitors`、
  `keyword_ideas`（最终以账号额度与真实端点确认为准）。
- `Quote → 预留 → 执行 → 轮询 → 结算`；provider task ID 立即落库；
  断线 unknown 只核对不盲重试；refresh 视为新收费；结果缓存可见。
- 页面：关键词与机会；报告可引用研究结果。
- 验收：`TestResearchActions`、`TestPaidTaskResume`、`TestRefreshChargesAgain`、
  `TestBudgetExceeded`；没有计费数据时显示 unknown，不写 0；
  未批准不打真实收费接口。

### P6 — 知识库与技能（全项目共享）

- `internal/module/knowledge`：`kb_*` 表；文档导入/版本/分块；标准档用
  `pg_trgm` + 生成 tsv 做中文/模糊检索；初始化已安装且效果基准通过时，
  检索切到 zhparser/pg_jieba 文本配置；启用 pgvector 时才建向量空间与 HNSW；
  无 embedding 时 keyword_only 仍可用；引用到 document_version + chunk +
  原文位置；软删除立即不可见。P6 不把 `CREATE EXTENSION` 写成硬依赖，
  由 P1 的初始化管理/能力探测决定；缺扩展时显式降级，不静默改走 BYTEA。
- `internal/module/skill`：`skill_*` 表；内置 SEO/内容原生工作流，技能只绑定
  内置 Go 工具与 MCP；启用按工程，运行快照保留版本/参数/证据。
- 页面：`内容 → 知识库`（与媒体管理并列，文档、检索、向量空间）、
  `管理 → 大模型 → Skills`（目录、启用、运行记录）；为其他模块提供 contract。
- 接口按 3.2 拆分：导入、版本、删除、检索、空间重建、技能启用、技能运行、
  运行状态各自独立；不把“知识库页面”做成一个全量接口。
- 验收：`TestCitationVersion`、`TestDeletedSourceInvisible`、
  `TestChineseKeywordSearch`、`TestEmbeddingSpaceIsolation`、
  `TestNoEmbeddingStillPersists`、`TestProjectIsolation`、
  `TestVectorIndexUsed`（EXPLAIN 证明走 HNSW/trgm 索引）；
  若支持外部技能包，再加 `TestSkillPathEscape`、`TestSkillHashChanged`；
  不执行旧脚本，`TestNativeWorkflowWithoutLegacyRuntime`（适配版）。

### P7 — AI 任务工作流

- 移植参考项目任务内核：jobs/nodes/events、租约、CAS 状态、暂停/恢复/取消、
  approvals、budget reservations、tool_calls、证据。
- 角色：Coordinator/Planner/Worker/Reviewer；writer 不能自己出 audit verdict；
  模型走 `internal/module/ai`；SEO 能力、知识与技能通过 MCP/contract 暴露。
- 页面：`管理 → 大模型 → 任务`（目标、DAG、工具调用、证据、费用、等待原因、
  审批）与 `管理 → 大模型 → 审核`（复核结论）；不塞回流量。
- 第一版只做只读分析与内容建议，不做远程写入；IndexNow/发布等写入单独批准。
- 验收：`TestPauseStopsClaims`、`TestApprovalParamHash`、
  `TestUnknownOutcomeRequiresReconcile`、`TestWriterCannotAudit`、
  `TestBudgetReservation`；任务完成必须过验收，不从模型文本推断成功。

### P8 — 收口与发布

- 权限、词条、菜单、schema 水位、文档、配额/保留/备份、审计与错误文案。
- 全量门禁：架构测试、权限缺口、i18n、写属性、HTMX、资产新鲜度、
  `go vet`；本域受影响包测试 + 真实 PG 定向用例。
- 接口审查：逐页核对 3.2 的拆分原则，确认没有 mega endpoint、没有共用
  页面权限掩盖敏感动作、没有把长任务塞进同步请求。
- 真实账号验收记录：GSC/GA4 登录、属性绑定、30 天同步、报告、
  DataForSEO 只读动作、知识库检索引用、技能运行、任务暂停恢复；
  缺依赖项标 `live_pending`。

## 7. 测试与门禁（横向）

- 单测：算法/阈值/日期窗口/分页/缺失值；`internal/module/seo/...`、
  `internal/module/knowledge/...`、`internal/module/skill/...`。
- 真实 PG：`public/test/seo/feature`、`public/test/knowledge/feature`，
  覆盖工程隔离、幂等、预算、任务租约、审批、采集 partial、报告 golden、
  知识引用版本、删除不可见、技能运行快照。
- 提供方替身：`httptest` 覆盖 401/403/429/超时、属性错误、分页、
  GA4 固定 landing-pages、GSC 匿名查询缺失。
- 接口契约：逐接口断言参数/权限/分页/缓存键；页面壳只输出模板与区块占位，
  不内含全量数据；同一页面内敏感动作不共用页面权限；长任务只返回任务事实。
- 扩展能力：`TestExtensionCapabilityFallback`（无 pgvector/分词扩展时标准档
  仍可用）、`TestChineseTrigramSearch`、`TestInitExtensionsCheckIdempotent`
  （脚本 `--check` 幂等、缺包不误报）、`TestChineseFtsBenchmark`
  （固定查询集对比 trgm 与已装分词扩展，未达标不启用）、
  `TestVectorIndexUsed`（仅启用 pgvector 档）。
- 门禁：`check-permission-gaps.sh`、`check-page-endpoint-authz.py`、
  `check-i18n-keys-seeded.sh`、`check-write-attributes.sh`、
  `check-htmx-api.sh`、`check-assets-fresh.sh`、`check-no-internal-error-leak.sh`、
  `check-service-db-boundary.sh`。
- 安全：OAuth state/PKCE、refresh token 加密、DataForSEO Basic 头不入日志、
  SSRF（抓取目标）、配额与预算、跨工程越界零结果、知识库/技能不越权。

## 8. 开放问题（实施前确认）

1. **Google OAuth 身份**：用哪个 Google Cloud 项目、回调地址、谁维护
   Client ID/Secret；第一版是否只支持管理员单账号。
2. **DataForSEO 首批动作**：确认上表 5 个动作与币种；是否先只做只读、
   不接 backlinks/link_gap 等更贵动作。
3. **属性绑定粒度**：一工程一个 GSC + 一个 GA4 是否够；是否需要
   多账号/多属性（会影响 `seo_project_bindings` 唯一键）。
4. **预算**：默认币种、每工程限额、超额是拒绝还是等待审批。
5. **报告优先级**：首批 8 个报告是否合适；主报告 sections 是否同期上。
6. **AI 工作流范围**：第一版是否只读分析；审批粒度与写入白名单如何定。
7. **知识库范围**：默认工程级；是否需要跨工程/全局共享（显式命名空间），
   以及 `owner_module` 之外的可见性模型。知识库管理页已定为 `内容 → 知识库`。
8. **Embedding（可选档）**：只有初始化管理启用 pgvector 时才需要选 provider/
   model/维度；首版 HNSW 的维度与分表策略；未启用时知识库只跑 trgm/keyword。
9. **中文检索与效果门槛**：初始化脚本可安装 zhparser/pg_jieba；需要定一套
   固定中文查询集、召回/排序指标与“明显提升”的阈值，达标才设为默认，
   否则保留安装但不启用；托管 PG 只允许 `--check`。
10. **初始化脚本范围**：`scripts/init-db-extensions.sh` 支持哪些部署形态
    （本机/自建 PG/托管 PG）；源码编译的依赖（SCWS/cppjieba）是否随脚本预检，
   以及失败时如何回退与告警。
11. **技能来源**：内置原生技能先做哪些；是否支持外部技能包。若支持，
    包来源、许可、hash/签名、路径边界与禁用策略需单独定；技能页已定为
    `管理 → 大模型 → Skills`。
12. **数据保留与回填**：GSC/GA4 保留窗口（参考项目按 30/90 天与项目
    `analytics_retention_days` 现有字段）；是否允许历史回填；大表分区键
    （按采集月还是报表日期）需用真实数据量基准确认。
13. **与现有访问统计的关系**：总览是否合并一方访问统计与 GA4；
    两者口径差异如何在页面上标注。

## 9. 参考证据

- `/home/sky/project/go/go_seo/` 的 `01-product-spec.md`：范围、硬口径、
  PG 数据域、权限与写入审批。
- `02-capability-matrix.md`：59 命令、28 报告、13 research 动作、
  15 MCP 工具、提供方与 Skills。
- `03-implementation-plan.md`：T01–T12 的任务依赖、接口与测试入口。
- `docs/reference/report-*.json`：报告参数、阈值与 golden 夹具。
- `migrations/0001_core.sql`、`0002_providers.sql`、`0003_knowledge.sql`、
  `0004_research.sql`：连接、原始数据、知识库、任务/预算/审批的参考形状。
  其中知识库向量是 BYTEA + Go 余弦（不依赖 pgvector）；go_wp 标准档用
  pg_trgm + 分区，pgvector 仅作可选增强，属于对参考实现的增强，不是等价复刻。
- `internal/providers/google`、`dataforseo`、`internal/oauth`、
  `internal/dashboard`、`internal/reports`、`internal/research`：
  可移植的 Go 实现与测试形状（按 Apache-2.0 归属记录）。
- `internal/knowledge`、`internal/skills`：知识库与原生技能的检索、版本、
  绑定与运行快照形状；知识库在 go_wp 中升级为全项目共享模块。
