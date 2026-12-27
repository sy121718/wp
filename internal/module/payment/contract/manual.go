package paymentcontract

import (
	"context"
	paymentdto "go_wp/internal/module/payment/dto"
)

type ManualPaymentInstructions = paymentdto.ManualPaymentInstructions

// 空币种仅用于管理配置就绪检查；付款订单必须给出真实币种/应付金额。
type ManualPaymentReader interface {
	BankTransferInstructions(context.Context, *AvailableQuery) ([]ManualPaymentInstructions, error)
}
