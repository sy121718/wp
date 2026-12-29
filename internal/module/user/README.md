# user 模块 · 访客账号与会话

[账号](service/user_account.go)、[会话](service/user_session.go)与[访客设备管理](service/user_site.go)提供访客身份能力。[客户基础资料](service/customer_basic.go)供其他模块读取，后台客户页面和分析见[客户管理](../customer/README.md)。

[个人资料](model/user_profile_model.go)保存在 `users.item.profile`。本人账户一次读取资料和偏好，普通账号查询排除 `item`、`meta` 两列。访客随订单开户时一并写入账单资料，订单失败时共同回滚。编辑资料可清空字段，保留首次创建时间，生日按日历日期保存。参见[资料读写测试](../../../public/test/user/feature/user_profile_test.go)。

[账号偏好](model/user_preference_model.go)归属 `users.meta.preferences`，由登录用户的账号标识限定读写，和可编辑资料及原有 `metadata` 分开。原有偏好按用户编号迁入，升级前核对孤立记录。未设置的账号沿用默认值，明确关闭的通知和在线状态按原值读取。参见[偏好和普通资料并发保存测试](../../../public/test/user/feature/user_preferences_test.go)。

在[组合根](../../routers/providers_foundation.go)的 `readyUser` 中准备访客中间件。`wire:"visitorIdentity"` 依次处理 Host 归属和访客身份，`wire:"visitorWrites"` 另含访客 CSRF 防护。

[HTTP 路由](http/user_router.go) · [模块契约](contract/) · [相关测试](../../../public/test/user/feature/)
