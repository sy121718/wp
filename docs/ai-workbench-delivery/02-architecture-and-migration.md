# 架构接线图、迁移方案与层归属表（B03）

## 1. 终态架构与单一调度归属

```mermaid
flowchart TB
    subgraph Entry["三入口协作（同一 task_id）"]
        Dash["/admin 双标签：AI 工作台 / 经营概览"]
        Drawer["全局抽屉 ai-fab.ts（业务页上下文）"]
        Canvas["/workbench 画布内嵌助手（未保存快照+选区）"]
    end

    subgraph AI["internal/module/ai（唯一任务状态权威 & 零业务包 import）"]
        Short["短问答流式通道 /admin/ai/ask/stream"]
        TaskSvc["TaskService：计划/步骤/候选/事件/决定/核对"]
        PendingSvc["PendingActionService：预演确认与版本/对象集绑定"]
        MetaTools["OpenAPIToolProvider：路由元数据写前拦截 + Acting-As"]
        Recover["单一恢复器：pkg/queue (sys_jobs) 唤醒 + lease_epoch"]
    end

    subgraph Gate["统一 Open API v1 网关 (/api/v1/**)"]
        Auth["OpenAPIAuth + Scope ∩ Casbin + RLS"]
        Idem["HTTPIdempotencyMiddleware (Idempotency-Key)"]
    end

    subgraph Biz["业务模块（零 AI 感知）"]
        Core["pages / products / orders / content / media / blocks / navigation / projects / analytics"]
        SEO["seo / skill / knowledge（站点级隔离 + 内置版本化技能）"]
        WB["workbench（候选编译预览 + 画布保存队列）"]
    end

    Dash --> Short
    Dash --> TaskSvc
    Drawer --> TaskSvc
    Canvas --> TaskSvc
    TaskSvc --> MetaTools
    TaskSvc --> Recover
    Short --> MetaTools
    PendingSvc --> Gate
    MetaTools --> Auth --> Idem --> Core
    MetaTools --> Auth --> SEO
    WB --> Core
```

### 调度与恢复唯一性约束
- **状态权威**：统一持久任务状态、计划版本、候选产物、单调序号事件、决定与核对台账全部归属 `internal/module/ai`（表：`ai_task`、`ai_task_step`、`ai_task_candidate`、`ai_task_event`、`ai_task_decision`、`ai_pending_action`）。
- **唤醒队列**：状态变更与事件落库同事务调用 `queue.EnqueueTx` 写入 `public.sys_jobs`（`unique_key` 去重，`lease_epoch` 代次防旧 worker 迟到回写）。
- **与 `seo_jobs` 的关系**：历史 `seo_jobs` / `seo_report_runs` / `seo_rule_findings` 保留只读查询；新增 AI 编排的 SEO 生产/审核/巡检任务统一由 `ai` 任务引擎调度并在任务结果/元数据记录关联 ID 与预算，禁止两套恢复器并行领取或重复计费。

## 2. 旧数据迁移策略

| 存量表 | 迁移策略 |
|---|---|
| `ai_session` / `ai_event` / `ai_tool_call_log` | 100% 保留，新任务通过 `ai_task.session_id` 关联原会话 |
| `ai_pending_action` | 原地扩展 `task_id`、`step_uid`、`project_id`、`site_id`、`candidate_version`、`expected_target_version`、`target_objects_json`；历史无法安全映射版本的 `pending` 记录在升级演练中标记 `expired` 并写明原因；`executing` 记录须先进入核对 |
| `seo_report_runs` / `seo_rule_findings` | 保留只读历史报告，不删除 |
| `knowledge_documents` | 扩展可空 `site_id uuid`（NULL = 工程级共享，非空 = 站点专属），存量数据默认 NULL 保持共享 |
| `sys_config` (`ai` 组) | 新增 `default_home_tab`（默认 `overview`）、任务预算默认值与 `seo_default_mode`（默认 `standard`）、`seo_external_paid_enabled`（默认 `false`）、`max_auto_revisions`（默认 `3`） |
| `sys_admin.metadata` | 存取个人偏好 `home_tab_pref`（默认 `system`）与按 `(project_id, site_id)` 隔离的 `last_home_tab` |

## 3. 层归属表（M0–M5）

| 层 | 改动模块/目录 | 职责 |
|---|---|---|
| Schema / Lang | `public/schema/tables/{ai_task*,ai_pending_action,knowledge_documents,sys_resource,sys_casbin_rule}.sql`、`public/lang/{zh-CN,en-US}/{ai,workbench,seo,skill,knowledge}.json` | 表结构唯一来源、权限目录与策略、双语短词条 |
| Model | `internal/module/ai/model/`、`internal/module/knowledge/model/` | 本模块表 CRUD、原子抢占、单调序号分配、租约代次校验、站点隔离查询 |
| Service | `internal/module/ai/service/`、`media/service/`、`project/service/`、`page/service/`、`workbench/service/`、`skill/service/`、`knowledge/service/`、`seo/service/`、`sysconfig/service/`、`admin/service/` | 业务规则、写前拦截、dryRun 无副作用校验、事务边界、任务状态机、预算、独立审核、SEO 规则检查 |
| Controller / HTTP | 各模块 `inbound/http/` | 绑定校验、转交服务、协议出口（Page/Fragment/JSON/SSE） |
| View / TS | `internal/templates/admin/dashboard.html`、`internal/templates/admin/ai/`、`internal/templates/workbench/`、`pkg/view/ui/src/js/ui/`、`pkg/builder/editor/src/js/editor/` | 双标签 UI、全局抽屉、画布助手、受控 DOM 卡片渲染、SEO 面板、撤销与自动保存对接 |
| 装配 | `internal/routers/` | 显式注入 `router.APIEntries()` 到 AI 写前拦截器、挂载任务恢复后台循环 |

## 4. 保留 / 改变行为表

| 能力 | 保留 | 改变 |
|---|---|---|
| 短问答 SSE `/admin/ai/ask/stream` | 保留 `stablePrefix`、流式输出、附件与审计 | 普通单次只读问答不强建后台任务；跨步骤/写入转持久任务 |
| 写操作预演 | 保留 `dryRun=true` + 人工确认机制 | **新增硬红线**：未在路由元数据声明 `SupportsDryRun: true` 的写请求在发往处理器前即阻断（调用数=0） |
| `A13/A14/A53`（媒体上传/元数据/主题导入） | 保持原有真实写入行为 | 补齐无副作用 `?dryRun=true` 并声明 `SupportsDryRun: true` |
| `/admin` 首页 | 保留快捷操作、日期、KPI、趋势、排行 | 移除概览大问答卡，改为「AI 工作台 / 经营概览」双标签并支持系统+个人默认偏好与状态保留 |
| 知识检索 | 保留工程共享资料能力 | 增加 `site_id` 站点隔离，严禁跨站串资料 |
| 页面/节点预演 | 保留现有草稿版本乐观锁 | 增加落库前候选编译预览（同源桌面/手机视口） |
| SEO 生产与审核 | 保留 `pkg/seo`、`seo_head.go`、`product_seo.go` | 新增内置版本化技能、独立只读审核上下文、自动修订上限（3 次）与草稿/发布面分离巡检 |
