# membership 模块 · 会员等级与权益

[等级配置](service/membership_tier_crud.go)与[表单](service/membership_forms.go)维护等级和权益。[规则](service/membership_rules.go)处理组合条件、统计窗口、有效期、升级和降级。[会员服务](service/membership.go)处理手工指定、恢复自动和批量评估事务。

[客户管理](../../templates/admin/user/)提供身份入口，[等级与权益](../../templates/admin/membership/)提供配置界面。评估按多个周期批量读取订单消费事实，并用共享锁保护等级配置。存量回填与受控升级 SQL 见[会员升级说明](../../../docs/membership-rules-upgrade.md)。

[等级表](../../../public/schema/tables/membership_tiers.sql)直接保存两项结算权益。`free_shipping` 为空表示未配置，`false` 表示明确关闭。`discount_percent` 为空表示无折扣，填写 1 至 100 的整数，15 表示扣减 15%。编辑等级时省略权益沿用原值，提交空列表清空权益。已下单的金额保留原值，参见[结算回归测试](../../../public/test/cart/feature/cart_shipping_membership_test.go)。

[HTTP 路由](http/membership_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [相关测试](../../../public/test/membership/feature/)
