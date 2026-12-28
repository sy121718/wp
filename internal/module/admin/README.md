# admin 模块 · 后台账号与授权

从[角色](service/role.go)查授权，从[可分配资源](service/assignables.go)与[菜单](service/menu.go)查后台可见范围。数据权限查[数据规则](service/datarule.go)，操作记录查[审计日志](service/audit_log.go)。

[HTTP 路由](inbound/http/admin_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台账号模板](../../templates/admin/system/administrators.html) · [相关测试](../../../public/test/admin/feature/)

管理员、角色、数据规则和资源写入改用后台路由授权。已有库升级见[授权目标迁移](../../../docs/admin-authorization-upgrade.md)。
