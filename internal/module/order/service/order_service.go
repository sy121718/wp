package orderservice

import (
	"context"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	fxcontract "go_wp/internal/module/fx/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	mailcontract "go_wp/internal/module/mail/contract"
	mediacontract "go_wp/internal/module/media/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	usercontract "go_wp/internal/module/user/contract"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/cache"
	"go_wp/pkg/logger"
)

const orderSettingsCacheTTL = 15 * time.Second

type ProjectPort interface {
	projectcontract.ProjectIDs
	projectcontract.ShippingPolicyReader
}

type Service struct {
	features  projectcontract.FeatureReader
	giftCards giftcardcontract.Ledger
	refunds   ordercontract.RefundPort
	orders    *ordermodel.OrderModel
	items     *ordermodel.OrderItemModel
	logs      *ordermodel.OrderStatusLogModel
	coupons   *ordermodel.CouponModel
	returns   *ordermodel.ReturnModel
	product   productcontract.CheckoutSnapshotPort
	inventory inventorycontract.InventoryService

	guest usercontract.GuestAccountProvisioner

	webhooks webhookcontract.Dispatcher

	sites    projectcontract.SiteReader
	projects ProjectPort

	membership membershipcontract.Reader

	shipments *ordermodel.OrderShipmentModel

	carriers *ordermodel.OrderCarrierModel

	dict          sysconfigcontract.DictReader
	currencyMu    sync.Mutex
	currencyCache []string

	// fx 是汇率只读契约（基础层）：order 不再自持汇率表。
	fx fxcontract.Service

	// corrections 是冻结单据的版本化更正框架（完结订单只走白名单更正）。
	corrections correctioncontract.Service

	// mail 是订单状态通知邮件端口（未接入时只跳过通知，不影响订单流程）。
	mail mailcontract.MailService

	// media 是媒体库只读契约（订单 Excel 批量导入从媒体库读取已入库表格附件）。
	media mediacontract.MediaService

	customers CustomerReader

	cacheOnce           sync.Once
	settingsCache       *cache.LocalCache[string, orderdto.OrderSettingsReq]
	notifySettingsCache *cache.LocalCache[string, orderdto.OrderNotifySettingsResp]
	discountRulesCache  *cache.LocalCache[string, discountRuleSets]
}

func (s *Service) initCaches() {
	s.cacheOnce.Do(func() {
		if s.settingsCache == nil {
			s.settingsCache = cache.NewLocalCache(cache.LocalOptions[string, orderdto.OrderSettingsReq]{
				Capacity: 256,
				TTL:      orderSettingsCacheTTL,
			})
		}
		if s.notifySettingsCache == nil {
			s.notifySettingsCache = cache.NewLocalCache(cache.LocalOptions[string, orderdto.OrderNotifySettingsResp]{
				Capacity: 256,
				TTL:      orderSettingsCacheTTL,
			})
		}
		if s.discountRulesCache == nil {
			s.discountRulesCache = cache.NewLocalCache(cache.LocalOptions[string, discountRuleSets]{
				Capacity: 256,
				TTL:      orderSettingsCacheTTL,
			})
		}
	})
}

func (s *Service) orderSettingsCache() *cache.LocalCache[string, orderdto.OrderSettingsReq] {
	s.initCaches()
	return s.settingsCache
}

func (s *Service) orderNotifySettingsCache() *cache.LocalCache[string, orderdto.OrderNotifySettingsResp] {
	s.initCaches()
	return s.notifySettingsCache
}

func (s *Service) orderDiscountRulesCache() *cache.LocalCache[string, discountRuleSets] {
	s.initCaches()
	return s.discountRulesCache
}

// CustomerReader 读取折扣判断所需的角色及客户统计所需的批量基础资料。
type CustomerReader interface {
	usercontract.UserRoleReader
	ByIDs(ctx context.Context, ids []uint64) (map[uint64]*usercontract.CustomerBasic, error)
}

// ServiceDeps 是构造订单服务所需的全部依赖。
type ServiceDeps struct {
	Features projectcontract.FeatureReader

	GiftCards   giftcardcontract.Ledger
	DB          *gorm.DB
	Product     productcontract.CheckoutSnapshotPort
	Inventory   inventorycontract.InventoryService
	Guest       usercontract.GuestAccountProvisioner
	Customers   CustomerReader
	Corrections correctioncontract.Service
	Webhooks    webhookcontract.Dispatcher
	Sites       projectcontract.SiteReader
	Projects    ProjectPort
	Dict        sysconfigcontract.DictReader

	// FX 是汇率只读契约（基础层 fx）；由启动层注入。
	FX         fxcontract.Service
	Membership membershipcontract.Reader
	Mail       mailcontract.MailService
	Media      mediacontract.MediaService
}

// NewService 交出订单服务：库表在内部组合，跨模块端口与平台能力全部是构造实参。
func NewService(d ServiceDeps) *Service {
	return &Service{
		features: d.Features, giftCards: d.GiftCards, sites: d.Sites, orders: ordermodel.NewOrderModel(d.DB),
		items:   ordermodel.NewOrderItemModel(d.DB),
		logs:    ordermodel.NewOrderStatusLogModel(d.DB),
		coupons: ordermodel.NewCouponModel(d.DB),
		returns: ordermodel.NewReturnModel(d.DB),

		shipments: ordermodel.NewOrderShipmentModel(d.DB),
		carriers:  ordermodel.NewOrderCarrierModel(d.DB),

		product: d.Product, inventory: d.Inventory, guest: d.Guest,
		customers: d.Customers, corrections: d.Corrections,
		webhooks: d.Webhooks, projects: d.Projects,
		dict: d.Dict, membership: d.Membership, fx: d.FX,
		mail: d.Mail, media: d.Media,
	}
}

func (s *Service) enabledFeatures(project, site string) projectcontract.FeatureSet {
	if s.features == nil || project == "" {
		return 0
	}
	return s.features.Features(project, site)
}

const (
	pendingShipPageDefault = 20
	pendingShipPageMax     = 200
)

var _ ordercontract.OrderService = (*Service)(nil)

func (s *Service) projectIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.orders == nil || s.projects == nil {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	ids, err := s.projects.ListProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	return ids, nil
}

func (s *Service) locateOrderProject(ctx context.Context, orderID uint64) (string, error) {
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return "", err
	}
	pid, err := s.orders.LocateProjectID(ctx, orderID, ids)
	if err != nil {
		return "", err
	}
	if pid == "" {
		return "", orderenums.Err(orderenums.ErrOrderNotFound)
	}
	return pid, nil
}

func (s *Service) resolveOrderProject(ctx context.Context, orderID uint64, explicit string) (string, error) {
	if pid := strings.TrimSpace(explicit); pid != "" {
		return pid, nil
	}
	return s.locateOrderProject(ctx, orderID)
}

func (s *Service) locateReturnProject(ctx context.Context, returnID uint64) (string, error) {
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return "", err
	}
	pid, err := s.returns.LocateProjectID(ctx, returnID, ids)
	if err != nil {
		return "", err
	}
	if pid == "" {
		return "", orderenums.Err(orderenums.ErrReturnNotFound)
	}
	return pid, nil
}

func (s *Service) locateCouponProject(ctx context.Context, couponID uint64) (string, error) {
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return "", err
	}
	found, err := s.coupons.LocateProjectIDs(ctx, []uint64{couponID}, ids)
	if err != nil {
		return "", err
	}
	if pid := found[couponID]; pid != "" {
		return pid, nil
	}
	return "", orderenums.Err(orderenums.ErrCouponNotFound)
}

func (s *Service) dispatchEvent(ctx context.Context, eventType string, payload any) {
	if s.webhooks == nil {
		return
	}
	if _, err := s.webhooks.DispatchEvent(ctx, eventType, payload); err != nil {

		logger.Error(err, "订单事件派发失败（不影响业务事实）："+eventType)
	}
}

// LinkRefund 接入支付模块的原路退款端口。
func (s *Service) LinkRefund(port ordercontract.RefundPort) { s.refunds = port }
