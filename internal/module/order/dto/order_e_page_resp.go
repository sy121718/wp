package orderdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/utils"
)

// 阶段 E：订单详情页的业务区块、订单设置页、订单/商品概览页的渲染数据。

// OverviewQuery 是阶段 E 报表页的查询（工程 + 起止日期）。
type OverviewQuery struct {
	Project string `form:"project"`
	From    string `form:"from"`
	To      string `form:"to"`
	Grain   string `form:"grain" binding:"omitempty,oneof=day week month"`
	Page    int    `form:"page" binding:"omitempty,min=1"`
}

// OrderAmountBreakdown 是订单金额拆解（均以订单币种展示，主币种另给）。
type OrderAmountBreakdown struct {
	Subtotal             int64
	DiscountAmount       int64
	CustomerShippingFee  int64
	TaxTotal             int64
	Total                int64
	RefundTotal          int64
	FeeTotal             int64
	BaseTotal            int64
	BaseCustomerShipping int64
	Currency             string
	FXRateText           string
	FXBaseCode           string
}

// OrderProfitView 是利润区块：完结后为冻结值，未完结为预估（展示口径由模板按 Estimate 判）。
type OrderProfitView struct {
	Estimate      bool
	CostTotal     int64
	ShipCostTotal int64
	FeeTotal      int64
	RefundTotal   int64
	ProfitAmount  int64
	// UpdatedAt 是冻结时间；预估态为空串。
	FrozenAtText string
}

// OrderPackageLineView 是一个包裹里的一行订单项。
type OrderPackageLineView struct {
	ProductName  string
	VariantLabel string
	SKU          string
	Quantity     int
}

// OrderPackageView 是一个包裹：分包序号、出库单引用、运单与明细。
type OrderPackageView struct {
	PackageNo   int
	Status      string
	SourceRef   string
	CarrierName string
	TrackingNo  string
	Lines       []*OrderPackageLineView
	LineCount   int
}

// OrderFeeView 是订单费用一行（Kind 即词条 key，模板按请求语言取词）。
type OrderFeeView struct {
	Kind         string
	KindFallback string
	Amount       int64
	BaseAmount   int64
	Reason       string
	OperatorName string
	CreateTime   string
}

// OrderPostAdjustmentView 是完结后调整单一行（Kind 即词条 key，模板取词）。
type OrderPostAdjustmentView struct {
	Kind         string
	KindFallback string
	Amount       int64
	BaseAmount   int64
	AdjustDay    string
	Reason       string
	OperatorName string
	CreateTime   string
}

// OrderReturnBriefView 是订单售后（退货单）概要一行。
type OrderReturnBriefView struct {
	ID             uint64
	ReturnNo       string
	Status         string
	StatusKey      string
	StatusFallback string
	Reason         string
	RefundAmount   int64
	CreateTime     string
}

// OrderCorrectionFieldView 是更正抽屉里的一个可改字段。
type OrderCorrectionFieldView struct {
	Key   string
	Label string
	Value string
}

// OrderCorrectionVersionView 是一条更正历史。
type OrderCorrectionVersionView struct {
	Version      int
	CreateTime   string
	OperatorName string
	Reason       string
	Diff         string
}

// OrderEBlockViews 是订单详情页阶段 E 追加的业务区块。
type OrderEBlockViews struct {
	AftersaleActive bool
	CanContinue     bool
	Amount          *OrderAmountBreakdown
	Profit          *OrderProfitView
	Packages        []*OrderPackageView
	Fees            []*OrderFeeView
	Returns         []*OrderReturnBriefView

	// 完结后调整单与更正仅在冻结态下发。
	Frozen           bool
	FrozenAtText     string
	PostAdjustments  []*OrderPostAdjustmentView
	CorrectionFields []*OrderCorrectionFieldView
	CorrectionVers   []*OrderCorrectionVersionView
}

// OrderFulfilDrawerResp 是履约 / 售后 / 完结 / 调整单四个抽屉的渲染数据。
type OrderFulfilDrawerResp struct {
	DispatchItems      []WorkbenchItem
	SelectedProject    string
	Order              *OrderDetailResp
	EstimateProfitText string
	// OrderStatusLabel 把订单状态码翻成界面文案，由模板以 let 绑定后调用。
	OrderStatusLabel func(string) string
}

// OrderSettingsFormReq 是订单设置页的保存表单（与控件逐字一致）。
type OrderSettingsFormReq struct {
	ProjectID           string `form:"projectId"`
	UnpaidCancelMinutes int    `form:"unpaidCancelMinutes"`
	PendingRemindDays   int    `form:"pendingRemindDays"`
	ReturnWindowDays    int    `form:"returnWindowDays"`
	OrderNoPrefix       string `form:"orderNoPrefix"`
	AutoFinishEnabled   bool   `form:"autoFinishEnabled"`
	AutoFinishDays      int    `form:"autoFinishDays" binding:"required,min=1,max=365"`
}

// OrderSettingsPageResp 是订单设置页的渲染数据。
type OrderSettingsPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Settings *OrderSettingsReq

	// 入口收口：承运商 / 支付方式 / 优惠码。
	CarrierHref string
	CouponHref  string

	LoadErr string
}

// OverviewDimensionRow 是一个维度（支付方式 / 来源）的销售额拆解。
type OverviewDimensionRow struct {
	Key      string
	Label    string
	Orders   int64
	Sales    int64
	SharePct float64
}

// OverviewTrendPoint 是趋势折线的一个点。
type OverviewTrendPoint struct {
	Key   string
	Value int64
}

// OverviewRankRow 是排行的一行（商品 / 亏损 / 待完结共用）。
type OverviewRankRow struct {
	Label string
	Sub   string
	Value int64
	// ValueText 是已格式化的展示值（金额或数量）。
	ValueText string
	SharePct  float64
	// OrderID 仅亏损 / 待完结清单使用，供点入详情。
	OrderID uint64
}

// OverviewProductStats 是商品概览的一行统计。
type OverviewProductStats struct {
	ProductID   string
	ProductName string
	Units       int64
	Sales       int64
	Profit      int64
	// ReturnedUnits 是已收货退货件数；ReturnRatePct 为退货率。
	ReturnedUnits int64
	ReturnRatePct float64
	Available     int
}

// OrderOverviewPageResp 是订单概览页的渲染数据。
type OrderOverviewPageResp struct {
	Settlement *SettlementSummary
	Title      string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	From string
	To   string

	// Settled 与 Estimated 是两组不相加的口径：已结算（完结）与预估（未完结）。
	SettledOrderCount   int64
	SettledRevenue      int64
	SettledProfit       int64
	EstimatedOrderCount int64
	EstimatedRevenue    int64
	EstimatedProfit     int64
	EstimatedOrders     []*OverviewRankRow

	// ProfitWaterfall 是利润瀑布：收入 → 退款 → 成本 → 运费 → 费用 → 利润。
	ProfitWaterfall []*OverviewRankRow

	ByPayment []*OverviewDimensionRow
	BySource  []*OverviewDimensionRow

	TrendPoints []*OverviewTrendPoint
	TrendBars   []utils.BarChartPoint

	// LossOrders 是亏损/低毛利清单；SlowProducts 是滞销榜。
	LossOrders   []*OverviewRankRow
	SlowProducts []*OverviewRankRow

	Currency string
	LoadErr  string
}

// ProductOverviewPageResp 是商品概览页的渲染数据。
type ProductOverviewPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	From string
	To   string

	// 三维度排行：销量 / 净销售额 / 毛利。
	ByUnits  []*OverviewRankRow
	BySales  []*OverviewRankRow
	ByProfit []*OverviewRankRow

	Stats []*OverviewProductStats

	// 滞销 / 零动销 / 未配置 SKU 体检。
	SlowSellers  []*OverviewRankRow
	Unconfigured []*OverviewRankRow

	Currency string
	LoadErr  string
}

// OrderProfitFragmentView 是独立受权的利润展示。
type OrderProfitFragmentView struct {
	Profit   *OrderProfitView
	Currency string
}
