# user 模块 · 访客账号与会话

[账号](service/user_account.go)、[会话](service/user_session.go)与[访客设备管理](service/user_site.go)提供访客身份能力。[客户基础资料](service/customer_basic.go)供其他模块读取，后台客户页面和分析见[客户管理](../customer/README.md)。

[HTTP 路由](inbound/http/user_router.go) · [模块契约](contract/) · [相关测试](../../../public/test/user/feature/)
