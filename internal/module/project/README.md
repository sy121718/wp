# project 模块 · 工程与站点

[工程管理](service/project.go)与[站点管理](service/site_service.go)分开。域名解析查[主机注册表](service/host_registry.go)，站点脚本与主题分别查[脚本](service/site_scripts.go)和[主题设置](service/theme_settings.go)。

[主题写入](service/theme.go)按工程与主题标记显式绑定的页面。站点应用主题后独立保存外观。更新站点外观或功能时，按受影响站点刷新[页面](../page/service/page_theme.go)和[展示实例](../presentation/service/presentation_stale.go)。配置、标记和[构建任务](../build/service/build_service.go)同事务提交，编译由后台执行。

[HTTP 路由](http/project_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/project/) · [相关测试](../../../public/test/project/feature/)
