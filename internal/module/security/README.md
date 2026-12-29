# security 模块 · 安全设置与事件统计

从[安全服务](service/security.go)的 `Initialize`、`Refresh` 查配置生效，从 `Record`、`Flush`、`Cleanup` 查事件记录和清理。报表口径见[统计服务](service/security_statistics.go)。

后台任务 `security.observe` 由模块的 `Tasks()` 提供，随[主路由](../../routers/modules.go)登记，由组合根管理启停。

[HTTP 路由](http/security_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/security/) · [相关测试](../../../public/test/security/feature/)
