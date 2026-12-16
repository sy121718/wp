# SEO、流量与 AI 任务

> 本文记录 go_wp 的流量采集、SEO 报告、知识库、技能与 AI 任务工作流的运行口径与验收结果。
> 架构判据仍以 [AGENTS.md](../AGENTS.md) 为准；数据定义以 `public/schema/tables/` 为准。
> 最后更新：2026-11-24，对应 schema `schema-b1394ba5`。

## 1. 范围

已落地：

- Google OAuth、GSC/GA4 属性绑定与每日采集，流量总览与搜索表现。
- Page Indexing 快照、Sitemap 同步、站点抓取与体检证据。
- 8 个只读报告、报告批次、finding 转任务与审批。
- DataForSEO 关键词/SERP/竞品/关键词建议只读拉取，每次 HTTP 原始请求与响应落库。
- 知识库文档、版本、分块、关键词检索、pgvector 向量空间与 HNSW 混合检索。
- 共享技能注册、工程启停、运行快照，目前内置 `knowledge_search`。
- 只读 AI 任务内核：角色节点、租约、事件、工具调用、审批、预算、复核结论。

未落地或外部依赖未验收：

- 远程写动作（IndexNow、发布、商品/内容修改）未接入任务执行；审批内核已就绪。
- 外部技能包未支持，只运行内置原生技能。
- zhparser / pg_jieba 未安装，中文检索走 `pg_trgm` + 生成 tsv。
- Google、DataForSEO 真实账号链路标记为 `live_pending`，见第 7 节。

## 2. 模块与数据

| 模块 | 职责 | 主要表 |
|---|---|---|
| `internal/module/seo` | 连接、采集、索引、抓取、报告、研究、任务 | `seo_*` |
| `internal/module/analytics` | 一方访问统计与总览 | `page_views` 等 |
| `internal/module/knowledge` | 共享知识库、分块、引用、向量空间 | `kb_*` |
| `internal/module/skill` | 技能目录、工程绑定、运行快照 | `skill_*` |
| `internal/module/ai` | 模型供应商、会话、工具执行、embedding | `ai_*` |

所有工程数据表带 `project_id`，启用 RLS；跨模块只经 contract。

### 2.1 任务内核

一条任务由四个角色节点串行组成：

```text
coordinator → planner → worker → reviewer
```

- 节点领取使用 `seo_job_nodes` 的租约；过期或被暂停的任务不会被领取。
- 状态推进使用版本 CAS；暂停后只允许当前在途节点结束，不启动新节点。
- `seo_job_events` 事件序号在同一任务内单调，界面按归属任务过滤。
- worker 通过 `skill.contract` 执行只读技能；工具调用写入 `seo_tool_calls`。
- reviewer 必须与 writer 是不同身份；没有证据时给出 `revise`，任务失败，不从文本推断成功。
- 进程重启后后台循环只续跑 `running` 任务；新建任务保持 `ready`，由用户点击开始。
- 同一工程未结束任务（`ready/running/paused`）上限为 20 条。

## 3. 页面、接口与权限

### 3.1 页面

| 页面 | 路由 | 读权限 |
|---|---|---|
| 流量总览 | `/admin/traffic` | `analytics:view` |
| 搜索表现 | `/admin/traffic/search` | `analytics:view` |
| 索引与收录 | `/admin/traffic/indexing` | `analytics:view` |
| 报告与机会 | `/admin/traffic/reports` | `analytics:view` |
| 关键词与机会 | `/admin/traffic/keywords` | `traffic:keywords` |
| 知识库 · 文档库 | `/admin/knowledge` | `kb:read` |
| 知识库 · 检索测试 | `/admin/knowledge/retrieval` | `kb:read` |
| 知识库 · 向量空间 | `/admin/knowledge/vectors` | `kb:read` |
| Skills | `/admin/ai/skills` | `ai:skill_read` |
| 任务 | `/admin/ai/tasks` | `ai:task_view` |
| 任务详情 | `/admin/ai/tasks/detail?project=&job_id=` | `ai:task_view` |
| 审核 | `/admin/ai/review` | `ai:review` |
| 系统配置 → Google / DataForSEO / 数据库扩展 | `/admin/system/*` | `sysconfig:get` |

### 3.2 敏感动作与独立权限

同一页面内的敏感动作不共用页面权限：

| 动作 | 路由 | 权限 |
|---|---|---|
| 触发流量同步 | `POST /admin/traffic/sync` | `traffic:sync` |
| 导入索引快照 | `POST /admin/traffic/index/snapshots` | `traffic:index_import` |
| 同步 Sitemap | `POST /admin/traffic/index/sitemap/sync` | `traffic:sitemap_sync` |
| 发起/取消抓取 | `POST /admin/traffic/index/crawl[/cancel]` | `traffic:crawl` / `traffic:crawl_cancel` |
| 运行/取消报告 | `POST /admin/traffic/reports/run`、`report-runs/cancel` | `traffic:report_run` / `traffic:report_cancel` |
| 拉取关键词研究 | `POST /admin/traffic/keywords/run` | `traffic:keywords_run` |
| 导入/删除知识 | `POST /admin/knowledge/documents/save|delete` | `kb:write` / `kb:delete` |
| 创建/构建向量空间 | `POST /admin/knowledge/spaces/save|build` | `kb:embedding_manage` / `kb:embedding_build` |
| 启停/运行技能 | `POST /admin/ai/skills/toggle|run` | `ai:skill_manage` / `ai:skill_run` |
| 创建/控制任务 | `POST /admin/ai/tasks/create|control` | `ai:job_create` / `ai:job_control` |
| 保存任务预算 | `POST /admin/ai/tasks/budget` | `ai:job_budget` |
| 处理写审批 | `POST /admin/ai/review/approval` | `ai:review_approval` |
| 报告任务审批 | `POST /admin/ai/review/verdict` | `ai:review_verdict` |

### 3.3 接口拆分结论

- 总览页的 KPI、趋势、查询、页面、国家、设备各自一个 GET 片段，单区块失败不拖垮整页。
- 报告、抓取、研究、任务都先落任务行或批次行，再异步执行；请求只返回任务事实。
- 知识库按职责拆成文档库、检索测试、向量空间三个页面；导入走文档库页的抽屉。
- 知识库的导入、删除、检索、空间保存、空间构建分别成端点。
- 任务创建、控制、预算、审批分别成端点，没有“一把梭”的任务 mega endpoint。
- 页面 GET 均只渲染模板与工程壳；敏感动作由独立 POST 端点与独立权限拦截。

## 4. 配额与保留

| 项 | 当前口径 |
|---|---|
| HTTP 限流 | 默认 120 次 / 1 分钟；普通请求体 2MB，上传 32MB |
| 同步窗口 | 手动最多 90 天；每日后台默认 28 天 |
| AI 任务配额 | 每工程未结束任务最多 20 条 |
| AI 预算 | `seo_budgets` + `seo_budget_reservations`，numeric 原子预留/结算 |
| DataForSEO 费用 | 按产品决定直连拉取，不接预算拦截；原始调用记录全部保留 |
| SEO 证据保留 | 默认不做应用层定时删除；备份/归档承担保留 |
| 访问明细保留 | 沿用工程 `analytics_retention_days`，只清理一方访问明细 |

不默认删除 `seo_*` 证据表，是因为报告结论、抓取证据、原始提供方响应与任务工具调用都需要可回溯。
如果后续数据量要求在线清理，应先确定按月分区与 `DROP PARTITION` 的保留窗口，再补真实 PG 测试；
不要直接对大表做无界 `DELETE`。

## 5. 扩展能力

| 扩展 | 状态 | 行为 |
|---|---|---|
| `pg_trgm` | 已安装 | 中文子串/模糊检索，标准兜底 |
| 生成 tsv + GIN | 内置 | 关键词检索 |
| `pgvector` + HNSW | 已安装（0.8.7） | 1536 维、cosine、空间隔离；未建空间时自动回退关键词 |
| `zhparser` | 不可用 | 不启用 |
| `pg_jieba` | 不可用 | 不启用 |

初始化顺序：

```bash
bash scripts/init-db-extensions.sh --check
sudo bash scripts/init-db-extensions.sh --apply --with-pgvector
go run ./cmd -migrate-only
```

## 6. 备份与恢复

`scripts/backup.sh` 全库导出 PostgreSQL、站点产物与媒体资产；`scripts/restore.sh --drill`
恢复到临时库并逐表对账，不接触生产库。新增的 `seo_*`、`kb_*`、`skill_*` 表随全库备份自动覆盖。

2026-11-24 实测：

- 备份 787MB，`schema_head=schema-81605868`。
- 恢复演练 154 张表逐一对上。
- 修复了行数快照使用 `pg_stat_user_tables.n_live_tup` 估算值导致的误报；现在备份与恢复两侧都使用真实 `count(*)`。

上线前必须至少执行一次：

```bash
bash scripts/backup.sh
bash scripts/restore.sh --drill <备份目录>
```

## 7. 验收记录

日期：2026-11-24。

### 7.1 本机已通过

- P3：`TestIndexSnapshotConservationAndIsolation`、`TestCrawlAndSitemapPersistEvidence`。
- P4：报告 golden/缺失源/partial 口径，报告 finding → 任务 → 审批闭环。
- P5：5 个 DataForSEO 动作、费用未知口径、每次 HTTP 调用一条原始记录。
- P6：引用版本、删除不可见、中文关键词与工程隔离、向量空间构建、混合检索、HNSW 访问路径。
- P7：暂停停止领取、审批参数哈希与有效期、未知结果核对、writer 不能自审、预算预留/结算、任务完整执行。
- 全仓门禁 39/39 通过；相关包 `go test` 与任务执行 `-race` 通过。
- 开发环境 HTTP 验收：一键登录 → 导入知识 → 启用 `knowledge_search` → 创建任务 → 开始/暂停/恢复 →
  四节点完成 → 复核 `pass`；任务详情页渲染角色节点、工具调用、事件与结论。
- 备份/恢复演练通过（见第 6 节）。

### 7.2 live_pending

以下项目缺真实外部账号或凭据，未在本轮声明通过：

| 项目 | 原因 |
|---|---|
| Google OAuth 登录、GSC/GA4 属性绑定 | 缺真实 Google Cloud 客户端与授权账号 |
| GSC/GA4 30 天真实同步 | 依赖上项 |
| DataForSEO 真实只读拉取 | 缺真实账号与付费凭据 |
| 真实站点抓取（公网目标） | 本地开发环境未配置公网验收目标 |

上线前按 `docs/archive/root-tasks/TASK-seo-traffic.md` 第 P8 节补真实账号记录；这些项目不得用测试替身结果冒充验收。
