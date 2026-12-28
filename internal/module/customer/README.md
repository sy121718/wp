# customer 模块 · 客户管理与分析

[客户查询](service/customer_search.go)与[统计区间](service/customer_range.go)提供列表与分析数据，流失风险查[风险监测](service/customer_churn.go)。[会员编辑数据](service/customer_membership.go)由 `Load` 读取。手工指定和恢复自动由[会员处理器](../membership/inbound/http/membership_handle.go)提交给[会员服务](../membership/README.md)。

[HTTP 路由](inbound/http/customer_router.go) · [后台客户模板](../../templates/admin/user/) · [相关测试](../../../public/test/customer/feature/)
