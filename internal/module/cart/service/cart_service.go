package cartservice

import (
	"gorm.io/gorm"

	cartcontract "go_wp/internal/module/cart/contract"
	cartmodel "go_wp/internal/module/cart/model"
	mailcontract "go_wp/internal/module/mail/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
)

type Service struct {
	orders  ordercontract.OrderService
	product productcontract.VariantSnapshotPort

	pay paymentcontract.CheckoutPort

	membership membershipcontract.Reader

	shippingPolicy projectcontract.ShippingPolicyReader

	codec cookieCodec

	snapshots *cartmodel.Model

	mail mailcontract.MailService
}

func NewService(
	orders ordercontract.OrderService,
	product productcontract.VariantSnapshotPort,
	pay paymentcontract.CheckoutPort,
	secret string,
	membership membershipcontract.Reader,
	shippingPolicy projectcontract.ShippingPolicyReader,
	db *gorm.DB,
	mail mailcontract.MailService,
) *Service {
	svc := &Service{
		orders:         orders,
		product:        product,
		pay:            pay,
		membership:     membership,
		shippingPolicy: shippingPolicy,
		codec:          cookieCodec{secret: []byte(secret)},
	}
	if db != nil {
		svc.snapshots = cartmodel.NewModel(db)
	}
	svc.mail = mail
	return svc
}

var _ cartcontract.CartService = (*Service)(nil)
