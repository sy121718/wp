package orderdto

import (
	projectcontract "go_wp/internal/module/project/contract"
)

// 阶段 E：订单详情页的业务区块、订单设置页、订单/商品概览页的渲染数据。

// OverviewQuery 是阶段 E 报表页的查询（工程 + 起止日期）。
type OverviewQuery struct {
	Project string `form:"project"`
	From    string `form:"from"`
	To      string `form:"to"`
	Grain   string `form:"grain" binding:"omitempty,oneof=day week month"`
	// Page 只服务已完结订单页（CompletedWorkbench）的分页，商品概览不使用。
	Page int `form:"page" binding:"omitempty,min=1"`
	// Dim 是「维度表现」的维度（走 GET 重新渲染）；商品排行固定按销量。
	Dim string `form:"dim" binding:"omitempty,oneof=attr category brand tag"`
	// New 为 "1" 时「商品排行」只看新品（上架在商品设置的新品标天数内）。
	New string `form:"new" binding:"omitempty,oneof=0 1"`
	// PaymentMethod / UTMSource 是订单概览的下钻条件（空 = 全部）。
	PaymentMethod string `form:"paymentMethod"`
	UTMSource     string `form:"utmSource"`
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
	CanReverse  bool
	CarrierName string
	TrackingNo  string
	Lines       []*OrderPackageLineView
	LineCount   int
}

// OrderFeeView 是订单费用一行（Kind 即词条 key，模板按请求语言取词）。
type OrderFeeView struct {
	Kind         string
	Currency     string
	Amount       int64
	BaseAmount   int64
	Reason       string
	OperatorName string
	CreateTime   string
}

// OrderPostAdjustmentView 是完结后调整单一行（Kind 是原始费用类型码，模板按语言取词）。
type OrderPostAdjustmentView struct {
	Kind         string
	Currency     string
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
	Tracking        []TrackingEvent
	Actions         OrderActions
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
	// OrderStatusLabels 是订单状态码到词条事实的映射，由模板按请求语言取词。
	OrderStatusLabels map[string]StatusLabelFact
}

// OrderSettingsFormReq 是订单设置页的保存表单（与控件逐字一致）。
type OrderSettingsFormReq struct {
	ProjectID              string `form:"projectId"`
	UnpaidCancelMinutes    int    `form:"unpaidCancelMinutes"`
	PendingRemindDays      int    `form:"pendingRemindDays"`
	ReturnWindowDays       int    `form:"returnWindowDays"`
	OrderNoPrefix          string `form:"orderNoPrefix"`
	AutoFinishEnabled      bool   `form:"autoFinishEnabled"`
	AutoFinishDays         int    `form:"autoFinishDays" binding:"required,min=1,max=365"`
	AllowUnreservedOrder   bool   `form:"allowUnreservedOrder"`
	AutoDispatchOnReserved bool   `form:"autoDispatchOnReserved"`
}

// OrderSettingsPageResp 是订单设置页的渲染数据。
type OrderSettingsPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Settings *OrderSettingsReq

	// NotifySettings / TemplateOptions 是「订单通知模板」页签的数据。
	NotifySettings  *OrderNotifySettingsResp
	TemplateOptions []*OrderNotifyTemplateOption
}

// OverviewDimensionRow 是一个维度（支付方式 / 来源）的销售额拆解。
type OverviewDimensionRow struct {
	Key      string
	Label    string
	Orders   int64
	Sales    int64
	SharePct float64
}

// OverviewRankRow 是排行的一行（商品 / 亏损 / 待完结共用）。
type OverviewRankRow struct {
	Label string
	Sub   string
	Value int64
	// Rank 是位次（从 1 开始），由服务端填；模板不再自己算下标。
	Rank int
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
	SettledOrderCount int64
	SettledRevenue    int64
	SettledProfit     int64
	// SettledUnits 是已结算订单的销量（件）；EstimatedUnits 是预估（未完结）的销量。
	SettledUnits int64
	// MarginPct 是已结算毛利率（利润 ÷ 收入 × 100）。
	MarginPct           float64
	EstimatedOrderCount int64
	EstimatedRevenue    int64
	EstimatedProfit     int64
	EstimatedUnits      int64
	EstimatedOrders     []*OverviewRankRow

	// 环比：与当前区间等长且紧邻的上一周期比较（收入 / 利润 / 订单数）。
	SettledRevenueChg    OverviewChange
	SettledProfitChg     OverviewChange
	SettledOrderCountChg OverviewChange
	EstimatedRevenueChg  OverviewChange

	// ProfitWaterfall 是利润瀑布：收入 → 退款 → 成本 → 运费 → 费用 → 利润。
	ProfitWaterfall []*OverviewRankRow

	ByPayment []*OverviewDimensionRow
	BySource  []*OverviewDimensionRow

	// TrendPoints / TrendGrain 是销售趋势折线图（净销售额 / 毛利 / 销量，按区间长度自动选粒度）。
	TrendPoints []*OverviewSalesTrendPoint
	TrendGrain  string

	// LossOrders 是亏损/低毛利清单；SlowProducts 是滞销榜。
	LossOrders   []*OverviewRankRow
	SlowProducts []*OverviewRankRow

	Currency string

	// 下钻筛选：支付方式 / UTM 来源（空串 = 全部），Options 是下拉候选值。
	FilterPayment  string
	FilterSource   string
	PaymentOptions []string
	SourceOptions  []string

	// WorkbenchCards 是工作台快捷卡（待处理订单 / 售后单 / 已完结订单），按账号权限给出。
	WorkbenchCards *OrderWorkbenchCards
}

// OverviewDimRow 是「维度表现」里一个维度值的一行（属性值 / 分类名 / 品牌名 / 标签名）。
type OverviewDimRow struct {
	// ID 是维度值在商品目录里的 id（分类 / 品牌 / 标签），供跳商品列表带参筛选；
	// 属性值与映射不到 id 的行留空，模板据此不生成筛选链接。
	ID    string
	Key   string
	Label string
	Units int64
	// SharePct 是该行销量占本组最大行销量的百分比（最大行 = 100）——与商品排行同一规则。
	SharePct float64
}

// OverviewDimGroup 是「维度表现」的一组：attr 维度每个属性一组，其余维度单组。
type OverviewDimGroup struct {
	Key  string
	Name string
	Rows []*OverviewDimRow
}

// OverviewSalesTrendPoint 是销售趋势折线图的一个时间桶（按日 / 周 / 月聚合）。
type OverviewSalesTrendPoint struct {
	// Label 是横轴标签：日 / 周桶是 MM-DD，月桶是 YYYY-MM。
	Label  string
	Units  int64
	Sales  int64
	Profit int64
	// Prev* 是上一周期同一桶的值（等长紧邻区间），供趋势图叠加上一期虚线。
	PrevUnits  int64
	PrevSales  int64
	PrevProfit int64
}

// OverviewChange 是一个指标相对上一周期（等长紧邻区间）的变化。
type OverviewChange struct {
	// HasPrev 为 false 表示上一周期没有可比基数（值为 0），模板不画环比。
	HasPrev bool
	// Pct 是百分比变化（金额 / 件数指标）；退货率的环比用百分点差（pp），含义见字段。
	Pct float64
}

// ProductOverviewPageResp 是商品概览页的渲染数据。
//
// 口径：商品概览是**商品销量视角**——KPI、趋势、排行与维度表现都以「件数」为单位，
// 金额 / 毛利 / 结算口径归订单概览。销量取已付款及以上订单行的件数；
// 退货率 = 退货件数 ÷ 销量。
type ProductOverviewPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	From string
	To   string

	// TrendPoints / TrendGrain 是销量趋势折线图：按区间长度自动选粒度（day / week / month）。
	TrendPoints []*OverviewSalesTrendPoint
	TrendGrain  string

	// Units 是区间销量（件）；SoldProducts 是有销量的商品数（动销商品），
	// SoldRatePct 是动销率（动销商品 ÷ 在售商品 × 100）。
	Units        int64
	SoldProducts int64
	SoldRatePct  float64
	// AvgDailyUnits 是日均销量（件 / 天），分母是所选区间的天数。
	AvgDailyUnits float64

	// 商品与库存：实时全量商品统计（在售 = published）。
	ActiveProducts  int64
	TotalProducts   int64
	StockTotal      int64
	OutOfStockCount int64

	// 退货：已收货退货件数与退货率（退货件数 ÷ 销量）。
	ReturnedUnits int64
	ReturnRatePct float64

	// 环比：与当前区间等长且紧邻的上一周期比较（库存是实时值，不做环比）。
	UnitsChg OverviewChange
	// 退货率环比是百分点差（pp），不是百分比变化。
	ReturnRateChg OverviewChange

	// 新品（商品设置「新品标天数」内上架）：NewDays 为 0 表示未启用新品标。
	NewDays     int
	NewCount    int64
	NewUnits    int64
	NewSharePct float64
	NewOnly     bool

	// Dim 是当前维度表现维度（模板用它做选中态）；商品排行固定按销量。
	Dim         string
	TopProducts []*OverviewRankRow
	DimGroups   []*OverviewDimGroup

	Currency string
}

// OrderProfitFragmentView 是独立受权的利润展示。
type OrderProfitFragmentView struct {
	Profit   *OrderProfitView
	Currency string
}
