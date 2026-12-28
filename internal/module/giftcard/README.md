# giftcard 模块 · 礼品卡发放与使用

[礼品卡服务](service/giftcard.go)中的 `Issue` 和 `Change` 处理发放与变更，`Account`、`Choices` 返回账户和可用选项，`ChargeTx`、`RefundTx` 处理交易扣款与退款。

[HTTP 路由](inbound/http/giftcard_router.go) · [相关测试](service/giftcard_test.go)
