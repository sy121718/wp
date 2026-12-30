# ai 模块 · 智能助手与工作流

从[会话](service/ai_session_chat.go)查对话，从[专家](service/ai_expert.go)和[工作流技能](service/ai_workflow_skills.go)查能力选择。需确认的操作查[待处理动作](service/ai_pending_action.go)和[工具调用审计](service/ai_toolcall_audit.go)，主动巡检查[调度](service/ai_schedule_proactive.go)和[运营扫描](service/ai_operations_scan.go)。

[HTTP 路由](http/ai_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/ai/) · [相关测试](../../../public/test/ai/feature/)

## 从设计咨询到画布草稿

在工作台试问「改版咖啡首页，访客按喝法选豆，说明每段内容和缺少的素材」。[页面建议](service/ai_page_design.go)按当前身份和空间读取获准的技能与[设计资料](../knowledge/README.md)，用[设计手册](prompt/manual/page_design.md)校对。咨询方案不代表已生成或发布页面。

画布「AI 写页面」可试「做咖啡选豆首页，首屏说明风味，第二段分批呈现三种喝法，用标签页说明冲煮差别」。[生成协议](prompt/page.go)限定可输出的内容，[画布转换器](../../templates/src/js/editor-app/page-writer.ts)将草稿转换成可编辑节点。核对素材、链接、商品绑定和手机效果后再决定是否发布。项目内置能力不依赖开发机的 Codex 技能目录。

工程记忆开启时，[召回逻辑](service/ai_workbench_modes.go)只在识别到页面制作请求时补充内置设计经验，个人空间和普通问答不加这段。暂停记忆后跳过召回。画布生成协议独立保留基础设计规则，无需读取个人记忆。更新方法与验证范围见[项目技能记录](../../../.agents/skills/theme-design/references/validation.md)。
