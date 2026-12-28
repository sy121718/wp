# membership 模块 · 会员等级与权益

[等级配置](service/membership_tier_crud.go)与[表单](service/membership_forms.go)维护等级和权益。[规则](service/membership_rules.go)处理组合条件、统计窗口、有效期、升级和降级。[会员服务](service/membership.go)处理手工指定、恢复自动和批量评估事务。

[客户管理](../../templates/admin/user/)提供身份入口，[等级与权益](../../templates/admin/membership/)提供配置界面。评估按多个周期批量读取订单消费事实，并用共享锁保护等级配置。存量回填与受控升级 SQL 见[会员升级说明](../../../docs/membership-rules-upgrade.md)。

[HTTP 路由](inbound/http/membership_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [相关测试](../../../public/test/membership/feature/)
