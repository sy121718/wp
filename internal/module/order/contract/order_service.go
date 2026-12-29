package ordercontract

import (
	"context"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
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

type OrderService interface {
	ReorderLines(ctx context.Context, project, site string, user, id uint64) ([]productcontract.PurchaseLineReq, error)
	TaxRule(context.Context, *orderdto.TaxRuleQueryReq) (*orderdto.TaxRuleResp, error)
	TaxRules(context.Context, *orderdto.TaxScopeReq) (*orderdto.TaxRulesResp, error)
	SaveTaxRule(context.Context, *orderdto.TaxRuleSaveReq) error
	DeleteTaxRule(context.Context, *orderdto.TaxRuleDeleteReq) error
	CreateCouponBatch(context.Context, *orderdto.CouponBatchCreateReq) (*orderdto.CouponBatchResp, error)
	ListCouponBatches(context.Context, *orderdto.CouponBatchQueryReq) (*orderdto.CouponBatchesResp, error)
	GetCouponBatch(context.Context, *orderdto.CouponBatchQueryReq) (*orderdto.CouponBatchResp, error)
	ExportCouponBatch(context.Context, *orderdto.CouponBatchQueryReq) ([]byte, error)
	QuoteCartPricing(context.Context, *orderdto.CartPricingReq) (*orderdto.CartPricingResp, error)
	QuoteCheckout(context.Context, *orderdto.CreateOrderReq) (*orderdto.CheckoutQuote, error)
	BasicOrderReader

	VisitorOrderPort

	CustomerOrderSummaryReader

	CustomerActivityReader

	CustomerSegmentReader

	CustomerRfmReader

	CustomerCohortReader

	OverviewReader

	GetOrderByNo(ctx context.Context, req *orderdto.GetOrderByNoReq) (res *orderdto.OrderResp, err error)

	GetOrderDetailByNo(ctx context.Context, req *orderdto.GetOrderByNoReq) (res *orderdto.OrderDetailResp, err error)

	// 优惠券管理与核销。
	CreateCoupon(ctx context.Context, req *orderdto.CouponSaveReq) (res *orderdto.CouponResp, err error)
	CreateCouponTx(ctx context.Context, tx *gorm.DB, req *orderdto.CouponSaveReq) (res *orderdto.CouponResp, err error)
	UpdateCoupon(ctx context.Context, req *orderdto.CouponSaveReq) (res *orderdto.CouponResp, err error)
	ListCoupons(ctx context.Context, req *orderdto.CouponListReq) (res *orderdto.CouponListResp, err error)
	GetCoupon(ctx context.Context, couponID uint64) (res *orderdto.CouponResp, err error)
	DeleteCoupon(ctx context.Context, couponID uint64) (err error)
	// DeleteCoupons 是批量删除的明确入口：整批同一事务，任一失败整批回滚。
	DeleteCoupons(ctx context.Context, req *orderdto.CouponBulkDeleteReq) (deleted int64, err error)
	// SetCouponsStatus 是批量启停的明确入口：只写 status，不整行覆盖其它字段。
	SetCouponsStatus(ctx context.Context, req *orderdto.CouponBulkStatusReq) (updated int64, err error)
	ValidateCoupon(ctx context.Context, req *orderdto.CouponValidateReq) (res *orderdto.CouponValidateResp, err error)
	ListCouponRedemptions(ctx context.Context, req *orderdto.CouponRedemptionListReq) (res *orderdto.CouponRedemptionListResp, err error)
	AuditCouponCounts(ctx context.Context, req *orderdto.CouponCountAuditReq) (res *orderdto.CouponCountAuditResp, err error)

	// 退货售后后台管理。
	CancelReturn(ctx context.Context, req *orderdto.ReturnCancelReq) (err error)
	ListReturns(ctx context.Context, req *orderdto.ReturnListReq) (res *orderdto.ReturnListResp, err error)
	GetReturn(ctx context.Context, returnID uint64) (res *orderdto.ReturnDetailResp, err error)
	ApproveReturn(ctx context.Context, req *orderdto.ReturnReviewReq) (res *orderdto.ReturnResp, err error)
	ApproveReturnBatch(ctx context.Context, reqs []*orderdto.ReturnReviewReq) (err error)
	RejectReturn(ctx context.Context, req *orderdto.ReturnReviewReq) (res *orderdto.ReturnResp, err error)
	RejectReturnBatch(ctx context.Context, reqs []*orderdto.ReturnReviewReq) (err error)
	ReceiveReturn(ctx context.Context, req *orderdto.ReturnReceiveReq) (res *orderdto.ReturnResp, err error)

	// 销售概览与统计序列。
	SalesOverview(ctx context.Context, req *orderdto.SalesOverviewReq) (res *orderdto.SalesOverviewResp, err error)

	// 订单详情区块、订单设置页与订单/商品概览读口。
	DispatchItems(ctx context.Context, projectID string, orderID uint64) ([]orderdto.WorkbenchItem, error)
	OrderDetailBlocks(ctx context.Context, projectID string, orderID uint64, finance bool) (*orderdto.OrderEBlockViews, error)
	OrderProfitView(ctx context.Context, projectID string, orderID uint64) (*orderdto.OrderProfitFragmentView, *orderdto.OrderResp, error)
	OrderSettingsPageData(ctx context.Context, projectID string) (*orderdto.OrderSettingsPageResp, error)
	SaveOrderSettingsPage(ctx context.Context, form *orderdto.OrderSettingsFormReq, operatorID, operatorName string) error
	OrderOverview(ctx context.Context, projectID, from, to, grain, paymentMethod, utmSource string) (*orderdto.OrderOverviewPageResp, error)
	OrderOverviewTab(ctx context.Context, tab, projectID, from, to, grain, paymentMethod, utmSource string) (*orderdto.OrderOverviewPageResp, error)
	ProductOverview(ctx context.Context, projects []projectcontract.ProjectResp, q *orderdto.OverviewQuery, includeSummary bool) (*orderdto.ProductOverviewPageResp, error)

	// 发货与承运商管理。
	ShipOrder(ctx context.Context, req *orderdto.ShipOrderReq) (res *orderdto.ShipmentResp, err error)
	PreviewTracking(ctx context.Context, req *orderdto.TrackingUploadReq) (*orderdto.TrackingBatch, error)
	ApplyTracking(ctx context.Context, req *orderdto.TrackingApplyReq, operatorID uint64) (*orderdto.TrackingBatch, error)
	ListShipments(ctx context.Context, req *orderdto.ListShipmentReq) (list []*orderdto.ShipmentResp, err error)
	ListPendingShip(ctx context.Context, req *orderdto.PendingShipReq) (res *orderdto.PendingShipPageResp, err error)
	BuildShipForm(ctx context.Context, req *orderdto.ListShipmentReq) (form *orderdto.ShipForm, err error)
	ListCarriers(ctx context.Context, req *orderdto.ListCarrierReq) (list []*orderdto.CarrierResp, err error)
	CreateCarrier(ctx context.Context, req *orderdto.CarrierCreateReq) (res *orderdto.CarrierResp, err error)
	UpdateCarrier(ctx context.Context, req *orderdto.CarrierUpdateReq) (res *orderdto.CarrierResp, err error)
	// DeleteCarrier 在历史发货单未引用时删除承运商；有引用则报 ErrCarrierInUse，提示改为停用。
	DeleteCarrier(ctx context.Context, req *orderdto.CarrierDeleteReq) error
	// BulkUpdateCarrierStatus 批量启用/停用承运商。
	BulkUpdateCarrierStatus(ctx context.Context, req *orderdto.CarrierBulkStatusReq) (int64, error)
	// BulkDeleteCarriers 批量删除未被历史发货单引用的承运商，有引用的自动跳过。
	BulkDeleteCarriers(ctx context.Context, req *orderdto.CarrierBulkDeleteReq) error

	// 汇率配置。
	GetRate(ctx context.Context, req *orderdto.GetRateReq) (res *orderdto.RateResp, err error)
	SetRate(ctx context.Context, req *orderdto.SetRateReq) (res *orderdto.RateResp, err error)

	CreateOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error)

	CreateAPIOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error)

	CreateAdminOrder(ctx context.Context, req *orderdto.CreateOrderReq) (res *orderdto.CreateOrderResp, err error)

	GetOrder(ctx context.Context, req *orderdto.GetOrderReq) (res *orderdto.OrderDetailResp, err error)

	ExportOrders(ctx context.Context, project string, query *orderdto.OrderExportQuery) ([]orderdto.OrderExportRow, error)
	ListOrders(ctx context.Context, req *orderdto.ListOrderReq) (res *orderdto.OrderListResp, err error)

	ChangeStatus(ctx context.Context, req *orderdto.ChangeStatusReq) (err error)

	ChangeStatusBatch(ctx context.Context, reqs []*orderdto.ChangeStatusReq) (err error)

	PayOrder(ctx context.Context, req *orderdto.PayOrderReq) (res *orderdto.PayOrderResp, err error)

	CancelOrder(ctx context.Context, req *orderdto.CancelOrderReq) (res *orderdto.CancelOrderResp, err error)

	CancelOrderBatch(ctx context.Context, reqs []*orderdto.CancelOrderReq) (err error)

	UpdateOrderNote(ctx context.Context, req *orderdto.UpdateOrderNoteReq) (res *orderdto.OrderResp, err error)

	RefundOrder(ctx context.Context, req *orderdto.RefundOrderReq) (err error)

	// DispatchPackageLines 按运营提交的订单行分包推单。
	DispatchPackageLines(ctx context.Context, form *orderdto.DispatchPackagesForm, operatorID uint64, operatorName string) error
	// SyncFulfillment 仓库发包后订单侧刷新履约进度。
	SyncFulfillment(ctx context.Context, projectID string, orderID uint64) error
	// RefundNoReturn 退款不退货：金额 + 必填原因。
	RefundNoReturn(ctx context.Context, req *orderdto.RefundNoReturnReq) error
	// ReplaceOrderItem 凭证换品：释放旧预占、预占新品、保留原购记录。
	ReplaceOrderItem(ctx context.Context, form *orderdto.ReplaceItemForm, operatorID uint64, operatorName string) error
	// FinishOrder 人工完结：计算利润并冻结（无解冻/反完结）。
	FinishOrder(ctx context.Context, req *orderdto.FinishOrderReq) error
	// EstimateProfit 未完结订单估算利润（显式标预估）。
	EstimateProfit(ctx context.Context, projectID string, orderID uint64) (int64, error)
	// CreatePostAdjustment 完结后调整单：晚到退款/费用按独立日期记账。
	CreatePostAdjustment(ctx context.Context, req *orderdto.PostAdjustmentReq) error
	// GetOrderSettings / SaveOrderSettings 订单设置。
	GetOrderSettings(ctx context.Context, projectID string) (*orderdto.OrderSettingsReq, error)
	SaveOrderSettings(ctx context.Context, projectID string, in *orderdto.OrderSettingsReq, operatorID, operatorName string) error
	// CustomerOrderHistory 交该订单所属客户在本工程内的历史订单摘要。
	CustomerOrderHistory(ctx context.Context, projectID string, head *orderdto.OrderResp) (*orderdto.CustomerOrderHistoryResp, error)
	// GetOrderNotifySettings / SaveOrderNotifySettings / OrderNotifyTemplateOptions 订单通知模板配置。
	ListDiscountRules(ctx context.Context, projectID string) ([]*orderdto.DiscountRuleResp, error)
	BuildDiscountRulesPage(ctx context.Context, projects []projectcontract.ProjectResp, q *orderdto.DiscountPageQuery) (*orderdto.DiscountRulesPageResp, error)
	BuildDiscountRuleDrawer(ctx context.Context, projectID, editID string) (*orderdto.DiscountRuleDrawerResp, error)
	SaveDiscountRule(ctx context.Context, in *orderdto.DiscountRuleResp) error
	SaveDiscountRuleFromForm(ctx context.Context, form *orderdto.DiscountRuleFormReq) error
	DeleteDiscountRule(ctx context.Context, projectID, id string) error
	OrderDiscountDetails(ctx context.Context, projectID string, orderID uint64) ([]*orderdto.OrderDiscountDetailResp, error)
	QuoteDiscountRules(ctx context.Context, req *orderdto.DiscountQuoteReq) (*orderdto.DiscountQuoteResp, error)
	GetOrderNotifySettings(ctx context.Context, projectID string) (*orderdto.OrderNotifySettingsResp, error)
	SaveOrderNotifySettings(ctx context.Context, projectID string, in *orderdto.OrderNotifySettingsResp, operatorID, operatorName string) error
	OrderNotifyTemplateOptions(ctx context.Context) []*orderdto.OrderNotifyTemplateOption
}

type VisitorOrderPort interface {
	VisitorOrderTools(context.Context, *orderdto.VisitorOrderToolsReq) (*orderdto.VisitorOrderToolsResp, error)
	ListVisitorOrders(ctx context.Context, req *orderdto.VisitorOrderListReq) (res *orderdto.VisitorOrderListResp, err error)
	GetVisitorOrder(ctx context.Context, req *orderdto.VisitorOrderDetailReq) (res *orderdto.VisitorOrderDetailResp, err error)

	RequestReturn(ctx context.Context, req *orderdto.ReturnRequestReq) (res *orderdto.VisitorReturnResp, err error)
	ReturnableOfOrder(ctx context.Context, req *orderdto.VisitorOrderDetailReq) (res *orderdto.ReturnableResp, err error)
	ListVisitorReturns(ctx context.Context, req *orderdto.VisitorReturnListReq) (res *orderdto.VisitorReturnListResp, err error)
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
