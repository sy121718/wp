package cartservice

import (
	cartcontract "go_wp/internal/module/cart/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
)

type Service struct {
	orders  ordercontract.OrderService
	product productcontract.VariantSnapshotPort

	availability productcontract.VariantAvailabilityLookupPort

	pay paymentcontract.CheckoutPort

	membership membershipcontract.Reader

	shippingPolicy projectcontract.ShippingPolicyReader

	codec cookieCodec
}

func NewService(
	orders ordercontract.OrderService,
	product productcontract.VariantSnapshotPort,
	availability productcontract.VariantAvailabilityLookupPort,
	pay paymentcontract.CheckoutPort,
	secret string,
	membership membershipcontract.Reader,
	shippingPolicy projectcontract.ShippingPolicyReader,
) *Service {
	return &Service{
		orders:         orders,
		product:        product,
		availability:   availability,
		pay:            pay,
		membership:     membership,
		shippingPolicy: shippingPolicy,
		codec:          cookieCodec{secret: []byte(secret)},
	}
}

var _ cartcontract.CartService = (*Service)(nil)
