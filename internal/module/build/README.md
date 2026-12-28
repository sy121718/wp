# build 模块 · 构建队列

从[任务服务](service/build_service.go)查页面和展示实例入队、重试与超时回收，从[执行器](service/build_worker.go)查工作循环。菜单变更触发的重建另见[失效任务](service/build_menu_stale_exec.go)。

[HTTP 路由](inbound/http/build_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [相关测试](../../../public/test/build/feature/)
