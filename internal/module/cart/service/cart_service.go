package cartservice

import (
	"context"
	"sync"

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
	moduleSettings projectcontract.ModuleSettingsPort
	siteDomain     func(ctx context.Context, projectID, siteID string) (string, error)

	codec cookieCodec

	snapshots *cartmodel.Model
	couponMu  sync.Map // key: projectID + ":" + snapshotID -> *sync.Mutex

	mail      mailcontract.MailService
	userEmail func(ctx context.Context, userID uint64) (string, error)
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
	if ms, ok := shippingPolicy.(projectcontract.ModuleSettingsPort); ok && ms != nil {
		svc.moduleSettings = ms
	}
	if db != nil {
		svc.snapshots = cartmodel.NewModel(db)
	}
	svc.mail = mail
	return svc
}

// LinkModuleSettings 注入工程级模块设置读写口（projects.settings.modules.cart）。
func (s *Service) LinkModuleSettings(port projectcontract.ModuleSettingsPort) {
	if s != nil && port != nil {
		s.moduleSettings = port
	}
}

// LinkUserEmail 注入已登录访客邮箱查询函数（加购时同步快照邮箱以便弃购召回）。
func (s *Service) LinkUserEmail(fn func(ctx context.Context, userID uint64) (string, error)) {
	if s != nil && fn != nil {
		s.userEmail = fn
	}
}

// LinkSiteDomain 注入站点主域名解析函数（后台/定时挽回邮件解析快照所属站点主域名）。
func (s *Service) LinkSiteDomain(fn func(ctx context.Context, projectID, siteID string) (string, error)) {
	if s != nil && fn != nil {
		s.siteDomain = fn
	}
}

var _ cartcontract.CartService = (*Service)(nil)
