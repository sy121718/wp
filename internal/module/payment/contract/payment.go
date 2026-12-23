package paymentcontract

import (
	"context"

	"go_wp/internal/module/payment/dto"
)

// PaymentAction 是访客结账动作。
type PaymentAction = paymentdto.PaymentAction

// AvailableChannel 是可用支付通道。
type AvailableChannel = paymentdto.AvailableChannel

// AvailableQuery 按订单环境筛选支付通道。
type AvailableQuery = paymentdto.AvailableQuery

// InitiateReq 是可信调用方发起支付的输入。
type InitiateReq = paymentdto.InitiateReq

// Address 是账单或配送地址快照。
type Address = paymentdto.Address

// Customer 是付款联系人。
type Customer = paymentdto.Customer

// Item 是向网关提交的商品快照。
type Item = paymentdto.Item

// CheckoutPort 供结账服务发起支付。
type CheckoutPort interface {
	Initiate(context.Context, *InitiateReq) (*PaymentAction, error)
}

// PaymentService 是支付模块公开的业务能力。
type PaymentService interface {
	CheckoutPort
	ListAvailableChannels(context.Context, *AvailableQuery) ([]AvailableChannel, error)
}
