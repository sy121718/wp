# project 模块 · 工程与站点

[工程管理](service/project.go)与[站点管理](service/site_service.go)分开。域名解析查[主机注册表](service/host_registry.go)，站点脚本与主题分别查[脚本](service/site_scripts.go)和[主题设置](service/theme_settings.go)。

[HTTP 路由](inbound/http/project_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/project/) · [相关测试](../../../public/test/project/feature/)
