package orderrefund

import (
	"context"

	ordercontract "go_wp/internal/module/order/contract"
	paymentdto "go_wp/internal/module/payment/dto"
	paymentservice "go_wp/internal/module/payment/service"
)

// Port 把订单域自持的退款窄端口适配到支付服务。
//
// 支付是存在落账依赖的一方：order 不反向 import payment/contract，
// 由这个适配器在组合根一次接通两个模块的退款契约。
type Port struct {
	svc *paymentservice.Service
}

var _ ordercontract.RefundPort = (*Port)(nil)

// New 交出订单退款端口适配器。
func New(svc *paymentservice.Service) *Port { return &Port{svc: svc} }

// Refund 把订单退款输入翻译成支付退款输入并调用支付服务。
func (p *Port) Refund(ctx context.Context, in *ordercontract.RefundRequest) (*ordercontract.RefundResult, error) {
	if in == nil {
		return nil, nil
	}
	res, err := p.svc.Refund(ctx, &paymentdto.RefundReq{
		ProjectID:   in.ProjectID,
		OrderID:     in.OrderID,
		OrderNo:     in.OrderNo,
		RefundNo:    in.RefundNo,
		Currency:    in.Currency,
		Reason:      in.Reason,
		AmountMinor: in.AmountMinor,
	})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	return &ordercontract.RefundResult{Status: res.Status, ProviderRefundNo: res.ProviderRefundNo}, nil
}
