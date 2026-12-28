# mail 模块 · 邮件模板与营销

[预设](service/mail_template_presets.json)与[变量](service/mail_template_vars.go)提供模板输入。排查邮件正文时查[模板编译](service/template_compile.go)、[渲染](render/render.go)和[HTML 清理](service/mail_html_sanitize.go)。发送链路另查[自动化流程](service/mail_automation_graph.go)、[活动调度](service/mail_campaign_schedule.go)、[发送](service/mail_send.go)和[追踪](service/mail_tracking.go)。

[HTTP 路由](inbound/http/mail_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/mail/) · [相关测试](../../../public/test/mail/feature/)
