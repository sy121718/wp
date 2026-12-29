package ordercontract

import (
	"context"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	productcontract "go_wp/internal/module/product/contract"
)

type (
	OrderDailySeriesReq      = orderdto.OrderDailySeriesReq
	OrderDailySeriesResp     = orderdto.OrderDailySeriesResp
	OrderDailyPointDTO       = orderdto.OrderDailyPointDTO
	OrderTopProductsReq      = orderdto.OrderTopProductsReq
	OrderTopProductsResp     = orderdto.OrderTopProductsResp
	OrderTopProductItemDTO   = orderdto.OrderTopProductItemDTO
	OrderStatusCountsReq     = orderdto.OrderStatusCountsReq
	OrderStatusCountsResp    = orderdto.OrderStatusCountsResp
	OrderSoldQuantityReq     = orderdto.OrderSoldQuantityReq
	OrderSoldQuantityResp    = orderdto.OrderSoldQuantityResp
	CustomerGrowthTrendPoint = orderdto.CustomerGrowthTrendPoint
	OrderRangeSummaryReq     = orderdto.OrderRangeSummaryReq
	OrderRangeSummaryResp    = orderdto.OrderRangeSummaryResp
)

// OverviewReader 只交付经营概览所需的销售和客户统计。
type OverviewReader interface {
	OrderRangeSummaryReader
	CustomerGrowthReader
	DailySeries(ctx context.Context, req *OrderDailySeriesReq) (res *OrderDailySeriesResp, err error)
	HourlySeries(ctx context.Context, req *OrderDailySeriesReq) (res *OrderDailySeriesResp, err error)
	TopProducts(ctx context.Context, req *OrderTopProductsReq) (res *OrderTopProductsResp, err error)
	StatusCounts(ctx context.Context, req *OrderStatusCountsReq) (res *OrderStatusCountsResp, err error)
	SoldQuantityByRange(ctx context.Context, req *OrderSoldQuantityReq) (res *OrderSoldQuantityResp, err error)
}

type CheckoutQuote = orderdto.CheckoutQuote

type CartPricingReq = orderdto.CartPricingReq
type CartPricingResp = orderdto.CartPricingResp

// OrderService 仅暴露购物车计价、结算、复购和挽回所需的订单操作。
type OrderService interface {
	ReorderLines(ctx context.Context, project, site string, user, id uint64) ([]productcontract.PurchaseLineReq, error)
	QuoteCartPricing(context.Context, *orderdto.CartPricingReq) (*orderdto.CartPricingResp, error)
	QuoteCheckout(context.Context, *orderdto.CreateOrderReq) (*orderdto.CheckoutQuote, error)
	GetOrderByNo(ctx context.Context, req *orderdto.GetOrderByNoReq) (res *orderdto.OrderResp, err error)
	GetOrderDetailByNo(ctx context.Context, req *orderdto.GetOrderByNoReq) (res *orderdto.OrderDetailResp, err error)
	CreateCouponTx(ctx context.Context, tx *gorm.DB, req *orderdto.CouponSaveReq) (res *orderdto.CouponResp, err error)
	CreateOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error)
	PayOrder(ctx context.Context, req *orderdto.PayOrderReq) (res *orderdto.PayOrderResp, err error)
}

type CustomerOrderSummaryReader interface {
	CustomerOrderSummaryOf(ctx context.Context, req *orderdto.CustomerOrderSummaryReq) (res *orderdto.CustomerOrderSummaryResp, err error)
}

type CustomerActivityReader interface {
	CustomerActivityIDsReader
	CustomerActivityByRange(ctx context.Context, req *orderdto.CustomerActivityReq) (res *orderdto.CustomerActivityResp, err error)
}

type CustomerActivityIDsReader interface {
	CustomerActivityIDsByRange(ctx context.Context, req *orderdto.CustomerActivityIDsReq) (res *orderdto.CustomerActivityIDsResp, err error)
}

type CustomerGrowthReader interface {
	CustomerGrowthByRange(ctx context.Context, req *orderdto.CustomerGrowthReq) (res *orderdto.CustomerGrowthResp, err error)

	CustomerGrowthTrendByRange(ctx context.Context, req *orderdto.CustomerGrowthTrendReq) (res *orderdto.CustomerGrowthTrendResp, err error)
}

type CustomerSegmentReader interface {
	CustomerSegmentIDsByRange(ctx context.Context, req *orderdto.CustomerSegmentIDsReq) (res *orderdto.CustomerSegmentIDsResp, err error)
}

type CustomerRfmReader interface {
	CustomerRfmSegmentReader
	CustomerRfmByRange(ctx context.Context, req *orderdto.CustomerRfmReq) (res *orderdto.CustomerRfmResp, err error)
}

type CustomerRfmSegmentReader interface {
	CustomerRfmSegmentIDsByRange(ctx context.Context, req *orderdto.CustomerRfmSegmentIDsReq) (res *orderdto.CustomerRfmSegmentIDsResp, err error)
}

type CustomerCohortReader interface {
	CustomerCohortByRange(ctx context.Context, req *orderdto.CustomerCohortReq) (res *orderdto.CustomerCohortResp, err error)
}

type OrderRangeSummaryReader interface {
	SummaryByRange(ctx context.Context, req *orderdto.OrderRangeSummaryReq) (res *orderdto.OrderRangeSummaryResp, err error)
}

type (
	CreateOrderReq  = orderdto.CreateOrderReq
	CreateOrderResp = orderdto.CreateOrderResp
	OrderItemReq    = orderdto.OrderItemReq
	OrderAddress    = orderdto.OrderAddress

	PayOrderReq  = orderdto.PayOrderReq
	PayOrderResp = orderdto.PayOrderResp

	GetOrderByNoReq = orderdto.GetOrderByNoReq
	OrderResp       = orderdto.OrderResp

	Attribution = orderdto.Attribution
	FirstTouch  = orderdto.FirstTouch
	UTMInfo     = orderdto.UTMInfo
	AdInfo      = orderdto.AdInfo
	SessionInfo = orderdto.SessionInfo
	DeviceInfo  = orderdto.DeviceInfo
	TrailPage   = orderdto.TrailPage

	CustomerRfmSegment       = orderdto.CustomerRfmSegment
	CustomerCohortRow        = orderdto.CustomerCohortRow
	CustomerActivityIDsReq   = orderdto.CustomerActivityIDsReq
	CustomerActivityReq      = orderdto.CustomerActivityReq
	CustomerActivityResp     = orderdto.CustomerActivityResp
	CustomerCohortReq        = orderdto.CustomerCohortReq
	CustomerCohortResp       = orderdto.CustomerCohortResp
	CustomerGrowthReq        = orderdto.CustomerGrowthReq
	CustomerGrowthResp       = orderdto.CustomerGrowthResp
	CustomerGrowthTrendReq   = orderdto.CustomerGrowthTrendReq
	CustomerGrowthTrendResp  = orderdto.CustomerGrowthTrendResp
	CustomerRfmReq           = orderdto.CustomerRfmReq
	CustomerRfmResp          = orderdto.CustomerRfmResp
	CustomerRfmScoreRow      = orderdto.CustomerRfmScoreRow
	CustomerRfmSegmentIDsReq = orderdto.CustomerRfmSegmentIDsReq
	CustomerSegmentIDsReq    = orderdto.CustomerSegmentIDsReq
	CustomerOrderSummaryReq  = orderdto.CustomerOrderSummaryReq
	CustomerOrderSummaryResp = orderdto.CustomerOrderSummaryResp

	CouponSaveReq      = orderdto.CouponSaveReq
	CouponResp         = orderdto.CouponResp
	CouponValidateReq  = orderdto.CouponValidateReq
	CouponValidateResp = orderdto.CouponValidateResp
)

const ErrOrderNotFound = orderenums.ErrOrderNotFound

func OrderStatusLabel(status string) (key, fallback string) {
	return orderenums.OrderStatusLabel(status)
}

// DiscountQuoteReq / DiscountQuoteResp 是折扣规则试算的跨模块别名。
type DiscountQuoteReq = orderdto.DiscountQuoteReq
type DiscountQuoteResp = orderdto.DiscountQuoteResp
