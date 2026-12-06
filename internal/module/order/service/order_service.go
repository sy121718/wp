package orderservice

import (
	"context"
	correctioncontract "go_wp/internal/module/correction/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	"strings"
	"time"

	"gorm.io/gorm"

	fxcontract "go_wp/internal/module/fx/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/logger"
)

type Service struct {
	refunds      ordercontract.RefundPort
	orders       *ordermodel.OrderModel
	items        *ordermodel.OrderItemModel
	logs         *ordermodel.OrderStatusLogModel
	coupons      *ordermodel.CouponModel
	returns      *ordermodel.ReturnModel
	product      productcontract.VariantSnapshotPort
	productFacts productcontract.ProductOverviewFactsPort
	stock        ordercontract.StockOperator

	guest usercontract.GuestAccountProvisioner

	webhooks webhookcontract.Dispatcher

	projects projectcontract.ProjectIDs

	membership membershipcontract.Reader

	warehouses ordercontract.WarehouseResolver

	stockRowLocator ordercontract.StockRowLocator

	shipments *ordermodel.OrderShipmentModel

	carriers *ordermodel.OrderCarrierModel

	warehouseSource ordercontract.ReturnWarehouseSource

	stockProbe ordercontract.ShipStockProbe

	currencies ordercontract.CurrencyLister

	// fx 是汇率只读契约（基础层）：order 不再自持汇率表。
	fx fxcontract.Service

	// outbound 是仓库出库单 / 退货入库单的写读端口（阶段 E 由组合根注入）。
	outbound inventorycontract.OutboundOperator

	// corrections 是冻结单据的版本化更正框架（完结订单只走白名单更正）。
	corrections correctioncontract.Service
}

// OrderLinkDeps 是订单域的晚接依赖。
type OrderLinkDeps struct {
	// Outbound 是仓库出库端口。
	Outbound inventorycontract.OutboundOperator
	// Corrections 是冻结单据的版本化更正框架。
	Corrections correctioncontract.Service
}

// Link 接齐订单域的晚接端口；nil 字段不覆盖已接好的端口。
func (s *Service) Link(d OrderLinkDeps) {
	if s == nil {
		return
	}
	if d.Outbound != nil {
		s.outbound = d.Outbound
	}
	if d.Corrections != nil {
		s.corrections = d.Corrections
	}
}

// ServiceDeps 是构造订单服务所需的全部依赖。
type ServiceDeps struct {
	DB      *gorm.DB
	Product productcontract.VariantSnapshotPort
	// ProductFacts 是商品概览所需的可售聚合与未配置体检（可空：为空时商品概览只少可售列）。
	ProductFacts    productcontract.ProductOverviewFactsPort
	Stock           ordercontract.StockOperator
	StockRows       ordercontract.StockRowLocator
	Guest           usercontract.GuestAccountProvisioner
	Webhooks        webhookcontract.Dispatcher
	Projects        projectcontract.ProjectIDs
	Warehouses      ordercontract.WarehouseResolver
	WarehouseSource ordercontract.ReturnWarehouseSource
	StockProbe      ordercontract.ShipStockProbe
	Currencies      ordercontract.CurrencyLister

	// FX 是汇率只读契约（基础层 fx）；由启动层注入。
	FX         fxcontract.Service
	Membership membershipcontract.Reader
}

// NewService 交出订单服务：库表在内部组合，跨模块端口与平台能力全部是构造实参。
// 库存操作面与库存行定位共用同一个 orderstock.Operator 实例（下单占用 / 改库存定位同一份）。
func NewService(d ServiceDeps) *Service {
	return &Service{
		orders:  ordermodel.NewOrderModel(d.DB),
		items:   ordermodel.NewOrderItemModel(d.DB),
		logs:    ordermodel.NewOrderStatusLogModel(d.DB),
		coupons: ordermodel.NewCouponModel(d.DB),
		returns: ordermodel.NewReturnModel(d.DB),

		shipments: ordermodel.NewOrderShipmentModel(d.DB),
		carriers:  ordermodel.NewOrderCarrierModel(d.DB),

		product: d.Product, productFacts: d.ProductFacts, stock: d.Stock, stockRowLocator: d.StockRows, guest: d.Guest,
		webhooks: d.Webhooks, projects: d.Projects, warehouses: d.Warehouses,
		warehouseSource: d.WarehouseSource, stockProbe: d.StockProbe,
		currencies: d.Currencies, membership: d.Membership, fx: d.FX,
	}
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
	for _, pid := range ids {
		if ctx.Err() != nil {
			break
		}
		e, gerr := s.orders.GetByID(ctx, orderID, pid)
		if gerr != nil {
			return "", gerr
		}
		if e != nil {
			return e.ProjectID, nil
		}
	}
	return "", orderenums.Err(orderenums.ErrOrderNotFound)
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
	for _, pid := range ids {
		if ctx.Err() != nil {
			break
		}
		e, gerr := s.returns.GetByID(ctx, pid, returnID)
		if gerr != nil {
			return "", gerr
		}
		if e != nil {
			return e.ProjectID, nil
		}
	}
	return "", orderenums.Err(orderenums.ErrReturnNotFound)
}

func (s *Service) locateCouponProject(ctx context.Context, couponID uint64) (string, error) {
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return "", err
	}
	for _, pid := range ids {
		if ctx.Err() != nil {
			break
		}
		e, gerr := s.coupons.GetByID(ctx, pid, couponID)
		if gerr != nil {
			return "", gerr
		}
		if e != nil {
			return e.ProjectID, nil
		}
	}
	return "", orderenums.Err(orderenums.ErrCouponNotFound)
}

type OrderPaidEvent struct {
	OrderID uint64 `json:"orderId"`

	OrderNo string `json:"orderNo"`

	Status string `json:"status"`

	Currency string `json:"currency"`

	Total int64 `json:"total"`

	Subtotal      int64 `json:"subtotal"`
	DiscountTotal int64 `json:"discountTotal"`
	ShippingTotal int64 `json:"shippingTotal"`
	TaxTotal      int64 `json:"taxTotal"`

	PaymentMethod string `json:"paymentMethod"`

	TransactionID string `json:"transactionId"`

	PaidAt time.Time `json:"paidAt"`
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
