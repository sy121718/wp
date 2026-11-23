# TASK-seo-traffic.md — 「流量」SEO 与流量数据工作计划

> 状态：计划稿（2026-11-23），未开始实施。本文是这一域的唯一实施清单；
> 架构判据仍以 [AGENTS.md](AGENTS.md) 为准，本文只写本任务的范围、分层、数据与验收。
> 参考实现：[go_seo](../go_seo/)（MyGo SEO 工作台，下称“参考项目”）。
> 参考项目的能力证据见其 `docs/01-product-spec.md`、`02-capability-matrix.md`、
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
   事件游标的 AI 工作流，落成 go_wp 的 SEO 任务中心；模型走 go_wp 现有 AI 供应商，
   工具走统一 MCP 注册表。
6. **界面**：`流量` 一级分组承载数据与分析页；`管理 → 系统配置` 承载全局连接；
   `站点设置` 承载每工程的属性绑定。

### 1.2 当前基线（已落地，不在本任务内重做）

- 一级菜单 `流量`（238）已建，包含：访问统计、SEO 控制台、重定向管理。
- `管理 → 系统配置`（239）已建，现有 `系统设置`（119，`/admin/system`）是其三级页面。
- 现有能力：`internal/module/analytics`（一方访问统计、现有 SEO 体检）、
  `internal/module/ai`（模型供应商、会话、工具调用审计、MCP 入口）、
  `pkg/mcp`（工具注册）、`pkg/lifecycle`（后台任务）、`pkg/crypto`（AES 加解密）、
  `projects.settings` 与项目级 RLS。
- 现有 SEO 体检页 `/admin/seo` 仍归 analytics；本任务不立即搬迁，先复用其权限与页面。

### 1.3 本轮不做

- 不移植 MyGo 桌面壳、兼容 CLI（59 命令/128 帮助入口）、Skills 市场、知识库/pgvector、
  建站与部署、IndexNow/IndexMySite 等写入动作（后续单独立项）。
- 不移植 Bing/Clicky/Simple Analytics/Ahrefs/Index My Site；第一版只做 Google +
  DataForSEO，provider 协议预留。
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
| `internal/skills`、`internal/knowledge`、`internal/agent` 的知识与 Skills 部分 | 本任务不移植 | 后续单独立项 |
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

### 4.4 AI 任务内核（P6 再加）

参考项目 `0001_core.sql` 的 jobs/nodes/events/approvals/budgets/tool_calls，
按 project_id 重写为 `seo_jobs`、`seo_job_nodes`、`seo_job_events`、
`seo_approvals`、`seo_tool_calls`；事件序号单调、CAS 状态转换、租约与暂停/取消。
模型走 `internal/module/ai` 的供应商；工具走 `pkg/mcp` 统一注册表；
不复用参考项目的桌面执行壳。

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
| 任务中心 | `/admin/traffic/tasks` | P6 | AI 任务、审批、费用、证据 |

### 5.2 系统配置

- `/admin/system/google`：OAuth Client ID/Secret、连接/重新授权/断开、
  授权账号、scope、token 状态、属性列表。
- `/admin/system/dataforseo`：API Login/Password、连接测试（非收费端点）、
  余额/验证状态、用量入口。
- 密钥字段只显示“已配置”，写后不回显；加密存 `seo_provider_connections`，
  加密密钥走现有 cipher secret 配置，不写日志、不写 HTML、不进 DTO JSON。

### 5.3 站点设置

在 `/admin/settings` 增加「流量连接」区：当前工程的 GSC property、
GA4 property、启用的数据源、同步开关。一个工程第一版只绑定一个 GSC +
一个 GA4 属性；多账号/多属性后续再扩。

### 5.4 权限

新增权限码（示例，最终以 seed 为准）：
`traffic:overview`、`traffic:search_view`、`traffic:analytics_view`、
`traffic:index_view`、`traffic:keywords`、`traffic:reports`、
`traffic:tasks`、`traffic:sync`、`traffic:budget`、
`sysconfig:google_manage`、`sysconfig:dataforseo_manage`。
现有 `seo:audit` 继续用。每个页面/写入口在 `sys_permission` +
`sys_casbin_rule` 各补一行；漏了就是 403，由 `check-permission-gaps.sh` 拦。

## 6. 分阶段计划

### P0 — 冻结计划与契约（本文）

- 产出：本任务书；确认参考项目路径、许可证边界、首批报告与 DataForSEO 动作。
- 验收：范围、非目标、数据硬口径、页面/权限清单评审通过；没有代码改动。

### P1 — 基础设施与设置页

- 模块骨架 `internal/module/seo`；`seo_provider_connections`、
  `seo_project_bindings` 表与 model/service；`pkg/crypto` 加密。
- `管理 → 系统配置 → Google 授权`：Web OAuth（PKCE + state）、回调、
  refresh token 加密、属性列表、断开；`DataForSEO`：凭据保存、非收费测试。
- `站点设置` 的流量连接区：GSC/GA4 属性绑定。
- 权限/词条/菜单 seed，schema 水位与重启。
- 验收：无凭据时显式 `dependency_missing`；密钥不回显、不入日志；
  OAuth state/PKCE 错误被拒；DataForSEO 测试端点只做账号读取；
  跨工程绑定互不可见；相关门禁与架构测试绿。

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

### P6 — AI 任务工作流

- 移植参考项目任务内核：jobs/nodes/events、租约、CAS 状态、暂停/恢复/取消、
  approvals、budget reservations、tool_calls、证据。
- 角色：Coordinator/Planner/Worker/Reviewer；writer 不能自己出 audit verdict；
  模型走 `internal/module/ai`，SEO 能力注册为 MCP 工具。
- 页面：任务中心（目标、DAG、工具调用、证据、费用、等待原因、审批）。
- 第一版只做只读分析与内容建议，不做远程写入；IndexNow/发布等写入单独批准。
- 验收：`TestPauseStopsClaims`、`TestApprovalParamHash`、
  `TestUnknownOutcomeRequiresReconcile`、`TestWriterCannotAudit`、
  `TestBudgetReservation`、`TestSkill...`（若启用 Skills 则另批）；
  任务完成必须过验收，不从模型文本推断成功。

### P7 — 收口与发布

- 权限、词条、菜单、schema 水位、文档、配额/保留/备份、审计与错误文案。
- 全量门禁：架构测试、权限缺口、i18n、写属性、HTMX、资产新鲜度、
  `go vet`；本域受影响包测试 + 真实 PG 定向用例。
- 真实账号验收记录：GSC/GA4 登录、属性绑定、30 天同步、报告、
  DataForSEO 只读动作、任务暂停恢复；缺依赖项标 `live_pending`。

## 7. 测试与门禁（横向）

- 单测：算法/阈值/日期窗口/分页/缺失值；`internal/module/seo/...`。
- 真实 PG：`public/test/seo/feature`，覆盖工程隔离、幂等、预算、
  任务租约、审批、采集 partial、报告 golden。
- 提供方替身：`httptest` 覆盖 401/403/429/超时、属性错误、分页、
  GA4 固定 landing-pages、GSC 匿名查询缺失。
- 门禁：`check-permission-gaps.sh`、`check-page-endpoint-authz.py`、
  `check-i18n-keys-seeded.sh`、`check-write-attributes.sh`、
  `check-htmx-api.sh`、`check-assets-fresh.sh`、`check-no-internal-error-leak.sh`、
  `check-service-db-boundary.sh`。
- 安全：OAuth state/PKCE、refresh token 加密、DataForSEO Basic 头不入日志、
  SSRF（抓取目标）、配额与预算、跨工程越界零结果。

## 8. 开放问题（实施前确认）

1. **Google OAuth 身份**：用哪个 Google Cloud 项目、回调地址、谁维护
   Client ID/Secret；第一版是否只支持管理员单账号。
2. **DataForSEO 首批动作**：确认上表 5 个动作与币种；是否先只做只读、
   不接 backlinks/link_gap 等更贵动作。
3. **属性绑定粒度**：一工程一个 GSC + 一个 GA4 是否够；是否需要
   多账号/多属性（会影响 `seo_project_bindings` 唯一键）。
4. **预算**：默认币种、每工程限额、超额是拒绝还是等待审批。
5. **报告优先级**：首批 8 个报告是否合适；主报告 sections 是否同期上。
6. **AI 工作流范围**：第一版是否只读分析；Skills/知识库是否排除到后续立项。
7. **数据保留与回填**：GSC/GA4 保留窗口（参考项目按 30/90 天与项目
   `analytics_retention_days` 现有字段）；是否允许历史回填。
8. **与现有访问统计的关系**：总览是否合并一方访问统计与 GA4；
   两者口径差异如何在页面上标注。

## 9. 参考证据

- `/home/sky/project/go/go_seo/docs/01-product-spec.md`：范围、硬口径、
  PG 数据域、权限与写入审批。
- `02-capability-matrix.md`：59 命令、28 报告、13 research 动作、
  15 MCP 工具、提供方与 Skills。
- `03-implementation-plan.md`：T01–T12 的任务依赖、接口与测试入口。
- `docs/reference/report-*.json`：报告参数、阈值与 golden 夹具。
- `migrations/0001_core.sql`、`0002_providers.sql`、`0004_research.sql`：
  连接、原始数据、任务/预算/审批的参考形状。
- `internal/providers/google`、`dataforseo`、`internal/oauth`、
  `internal/dashboard`、`internal/reports`、`internal/research`：
  可移植的 Go 实现与测试形状（按 Apache-2.0 归属记录）。
