package ordercontract

import "context"

// RefundRequest 是订单发起原路退款时交给支付适配器的输入。
//
// 端口类型归订单域自持，避免 order 反向 import payment/contract：
// 支付侧用适配器把本类型转成支付模块自己的退款输入。
type RefundRequest struct {
	ProjectID                   string
	OrderID                     uint64
	OrderNo, RefundNo, Currency string
	Reason                      string
	AmountMinor                 int64
	ReturnID, OperatorID        uint64
	OperatorType, OperatorName  string
}

// RefundResult 是支付适配器确认的原路退款结果。
type RefundResult struct{ Status, ProviderRefundNo string }

// RefundPort 由支付服务实现；订单只持有这份窄端口。
type RefundPort interface {
	RefundOrder(context.Context, *RefundRequest) (*RefundResult, error)
}
