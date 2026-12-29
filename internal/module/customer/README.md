# customer 模块 · 客户管理与分析

[客户查询](service/customer_search.go)与[统计区间](service/customer_range.go)提供列表与分析数据，流失风险查[风险监测](service/customer_churn.go)。[会员编辑数据](service/customer_membership.go)由 `Load` 读取。手工指定和恢复自动由[会员处理器](../membership/http/membership_handle.go)提交给[会员服务](../membership/README.md)。

在[主路由](../../routers/modules.go)登记 `customerhttp.Manifest()`。[CustomerDeps](http/customer_router.go) 声明用户、订单、工程、会员和购物车接口。[生成代码](../../routers/wiring_gen.go)按类型匹配服务并构造模块，无需在交易域单独安排构造顺序。其中 `Orders` 和 `ChurnMonitor` 复用同一个订单服务，`AbandonedCarts` 由购物车模块的服务提供。

[HTTP 路由](http/customer_router.go) · [后台客户模板](../../templates/admin/user/) · [相关测试](../../../public/test/customer/feature/)
