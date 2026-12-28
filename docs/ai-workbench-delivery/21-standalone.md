# 个人工作台与可选工程

## 先用自己的资料试一遍

1. 打开 `/admin/knowledge`，在「个人与平台」中点「导入个人文档」。可用文档键 `delivery`、标题「发货说明」、正文「工作日 16 点前付款的订单当天发货」。在「检索测试」中查「当天发货」，核对来源与版本。
2. 打开 `/admin/ai/skills`，在个人空间试用「知识检索」。接入知识库且账号有读取权限时，这项技能在个人空间默认启用。可先在本地查看结果，此步骤不会请求模型。工程空间的「知识检索」需另行启用。其他原生分析和仓库技能见[内容技能](11-skills-workflows.md)和[导入技能](15-repository-skills.md)。
3. 打开 `/admin?tab=ai`，核对自接模型。保持个人空间，提问“根据知识库的发货说明，给我一条客服回复，标出依据”。检查来源，确认回答没有把个人约定当作平台政策。对话、工作流和定时调用可能把相关片段发给所选模型并产生费用。
4. 在「自动化巡检」中创建一条个人计划，如“每天 09:00 根据发货说明整理客服提示”。个人计划可选只读问答、运营巡检或 SEO 巡检，只使用问题与已授权资料。没有工程就没有订单、库存、流量和页面快照。使用「立即执行」会实际调用模型。看完结果可暂停或删除计划。

## 数据边界

| 当前范围 | 检索与使用 | 写入 |
| --- | --- | --- |
| 个人，工程和站点都留空 | 本人的文档及平台公共文档，命中分别标记为 `personal`、`platform` | 普通导入写入本人，个人技能、设置、仓库版本和运行记录归本人 |
| 平台公共 | 有知识库读权限的后台账号均可查阅 | 管理员另授「管理平台公共知识」后，使用「发布平台文档」或「撤下」 |
| 已选工程、未选站点 | 仅该工程共享资料，标记为 `project` | 工程知识和技能由有权成员共享 |
| 已选工程及其站点 | 工程共享资料和本站专属资料，后者标记为 `site` | 站点限定报告不提供保存到共享知识库的入口 |

普通导入不会因为当前账号有平台管理权限就转为平台发布。文档键在本人与平台之间独立。同一范围、同一键、正文不变时重复导入不追加版本。修改正文会生成新版本，查询只返回未删除的当前版本。删除或撤下立即停止后续检索，重新导入同一键会追加版本。历史会话、已发出的模型请求和导出的报告不会随之删除。

有工程目录的用户可以切换范围。没有目录或工程列表权限时，个人入口无需选择工程，也不读取工程清单。手工提交未授权的工程或站点不会降级到个人空间。向量空间、主动经营和页面发布订阅需要相应工程能力，其中发布订阅还需选择有权访问的站点。

## 在无工程宿主中装配

以下是本仓库提供的装配方式，外部 `wp-starter` 的同步、部署和数据库升级另行验收。

- 从 [aiworkspace.PersonalManifests](../../internal/routers/aiworkspace/manifest.go) 获取三个模块的增量清单，先用 `modulekit.Validate` 校验。完整宿主继续使用各模块 `Manifest()`。个人版使用各模块 `PersonalManifest()`，无需建立空工程、默认站点或影子工程。
- 空 PostgreSQL 库准备 `ext_shared` 中的 `pg_trgm` 扩展。汇总清单中所有 `Tables`，一次调用 [schema.TableStructureSQL](../../public/schema/schema.go)。该函数仅返回按全量装载阶段排序的表结构。宿主可在新库事务中用 `sqlsplit.Split` 逐条执行。它不包含全局对象、系统数据、角色策略、词条或结构水位，也不会升级已有库。
- 宿主另行提供后台登录账号、角色权限、会话、系统配置、模型密钥加密口令、日志、CSRF、当前语言、Jet 模板及资产。同步 AI、工作台、技能、知识库及后台公共词库与资源权限。在请求上下文中设置鉴权后的 `actor.Actor`。个人知识和技能拒绝缺失身份，不能用表单中的账号、归属或角色代替登录身份。
- 通过 `knowledgehttp.NewKnowledgeModule` 和 `skillhttp.NewSkillModule` 依次构造服务，两个 `Projects` 均留空，技能依赖的 `Knowledge` 指向知识库服务。用 `aiworkspace.New(knowledge.Service, skill.Service, nil)` 作为 `aihttp.AIDeps.WorkbenchCtx`，并提供宿主的权限、后台账号状态及导航端口。工作台接口见 [WorkbenchContextPort](../../internal/module/ai/contract/workbench_ports.go)。完整宿主向第三参传入工程与站点目录，发布事件和草稿预览单独接线。
- 随宿主显式注册各模块的 `Setup`，技能模块会登记内置技能。独立服务测试也可直接调用 `EnsureBuiltins`。注册 AI 的 `Tasks()` 后，由 `ai.daily` 领取到期计划，重新核验账号和当前范围，以计划归属账号执行。停用调度器时计划只保存，不会随时间自行运行。

### 个人版表集合

| 模块 | 表 |
| --- | --- |
| 知识库 | `kb_account_documents`、`kb_account_chunks` |
| 技能 | `skill_packages`、`skill_versions`、`skill_personal_bindings`、`skill_personal_repository_versions`、`skill_personal_run_snapshots` |
| AI 供应商、会话与工具 | `ai_provider`、`ai_session`、`ai_event`、`ai_call_log`、`ai_tool_call_log`、`ai_access_token`、`ai_pending_action`、`api_idempotency` |
| AI 个人设置与计划 | `ai_expert`、`ai_memory`、`ai_memory_setting`、`ai_schedule` |
| AI 任务与历史 | `ai_task`、`ai_task_step`、`ai_task_candidate`、`ai_task_event`、`ai_task_decision` |

宿主的公共表与种子另计。个人版不加载 `projects`、`sites`、`ai_operation`、`ai_tool_reuse`、工程技能表或工程知识表。个人知识使用全文、关键词和短语检索，无需配置向量扩展。运行数据库账号应受到 RLS 约束。服务同时在查询中限定归属，账户范围只在事务内设置。

### 权限核对

| 功能 | 所需权限 |
| --- | --- |
| 工作台对话、管理个人计划 | 后台入口和 `POST /api/ai/chat`。查看任务历史还需会话访问权限 |
| 读知识库 | `kb:read` 对应 `GET /admin/knowledge`，同时保护检索测试与检索结果 |
| 导入、删除本人或工程文档 | 分别为 `kb:write`、`kb:delete`，对应 `POST /admin/knowledge/documents/save` 和 `POST /admin/knowledge/documents/delete` |
| 发布、撤下平台文档 | 同时需要 `kb:read` 和 `kb:platform`。后者的授权目标为 `POST /admin/knowledge/platform/save`，撤下接口 `POST /admin/knowledge/platform/delete` 使用相同组合。默认种子仅为角色 1 添加该管理权限 |
| 查看、试跑和管理技能 | `ai:skill_read`、`ai:skill_run`、`ai:skill_manage`。预览、安装和恢复还要核验读取权限 |
| 使用工程与站点 | 另需 `GET /api/project/list` 和相应工程归属。选择站点还需 `GET /api/sites/list` 和站点归属 |

## 复验

[空库装配测试](../../internal/routers/aiworkspace/context_test.go) 从无业务表的 PostgreSQL 开始，装载个人清单，验证知识与技能、工作台初始化、会话事件、历史任务、个人计划创建和停用，以及拒绝不存在的工程。测试通过受控权限端口调用服务，未请求付费模型。[双账号测试](../../public/test/knowledge/feature/knowledge_account_test.go) 另查平台写权限、同键版本、软删除、并发导入、工程和站点边界及受限数据库角色的行级权限。
