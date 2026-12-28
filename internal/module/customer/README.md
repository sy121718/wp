# customer 模块 · 客户管理与分析

[客户查询](service/customer_search.go)与[统计区间](service/customer_range.go)提供列表与分析数据，流失风险查[风险监测](service/customer_churn.go)。客户的会员身份操作见[会员管理](service/customer_membership.go)，等级判定见[会员规则](../membership/README.md)。

[HTTP 路由](inbound/http/customer_router.go) · [相关测试](../../../public/test/customer/feature/)
