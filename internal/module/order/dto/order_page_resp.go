package orderdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

// StatusTabResp 是状态筛选标签：只交值与色调，文案由模板取词。
type StatusTabResp struct {
	Value string
	Kind  string
}

// StatusLabelFact 是状态到词条的事实，模板按请求语言取词。
type StatusLabelFact struct {
	Key      string
	Fallback string
}

// OrderListPageResp 是订单列表页的渲染数据。
type OrderListPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Orders []*OrderResp
	Counts map[string]int64
	Total  int64

	StatusTabs []StatusTabResp
	CountsAll  int64

	OrderStatusLabel func(string) string

	CountryLabel func(string) string

	FilterStatus  string
	FilterKeyword string
	FilterPayment string
	FilterFrom    string
	FilterTo      string
	// FilterSales 为真表示按已成交口径筛选；SalesCount 是这组状态的合计，
	// 供「已成交」快捷筛选显示数量。
	FilterSales bool
	SalesCount  int64

	FulfillmentTabs []StatusTabResp

	FulfillmentCounts map[string]int64

	FulfillmentLabels map[string]StatusLabelFact
	FilterFulfillment string

	CreatedViaValues []string
	FilterCreatedVia string

	CreatedViaLabels map[string]StatusLabelFact

	// MineOnly 为真时按「分配给我」取词；BasePath 是筛选/重置的规范路径。
	MineOnly bool
	BasePath string

	LoadErr string

	ListQuery string

	Page  int
	Limit int

	Pagination pagination.Page
}

// OrderDetailPageResp 是订单详情页的渲染数据：只读事实 + 列表返回上下文。
type OrderDetailPageResp struct {
	Title string `view:"title"`

	SelectedProject string
	Order           *OrderDetailResp

	OrderStatusLabel func(string) string
	CreatedViaFacts  map[string]StatusLabelFact
	FulfillmentFacts map[string]StatusLabelFact

	CountryLabel func(string) string

	// ListQuery 是返回列表时保留的筛选上下文（不含 orderId）。
	ListQuery string
	// ListHref 是「返回列表」的完整链接。
	ListHref string

	// ActionStatus / ActionCancel / ActionRefund 是「该状态可执行哪些动作」的显示事实，
	// 服务端仍是唯一裁决者；它们只决定入口按钮渲染与否。
	CanTransition bool
	CanCancel     bool
	CanRefund     bool
	TransitionURL string
	CancelURL     string
	RefundURL     string
	NoteURL       string

	// Blocks 是阶段 E 的业务区块（金额拆解 / 利润 / 包裹 / 费用 / 售后 / 更正）。
	Blocks *OrderEBlockViews

	LoadErr string
}

// OrderActionPageResp 是订单动作表单页的渲染数据（流转 / 取消 / 退款 / 备注各一页）。
type OrderActionPageResp struct {
	Title string `view:"title"`

	// Action 是动作标识：status / cancel / refund / note。
	Action string

	SelectedProject string
	Order           *OrderResp

	OrderStatusLabel func(string) string

	ListHref string

	LoadErr string
}

// OrderNewPageResp 是代客建单页的渲染数据。
type OrderNewPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	LoadFailed bool
	NoProject  bool
	FormReady  bool

	CandidateKeyword string
	Candidates       []SkuOptionResp
	CandidateCount   int
	CandidateError   string

	ItemRows []OrderNewItemRowResp
	MaxRows  int

	ShipCountries []CountryOptionResp
	BillCountries []CountryOptionResp

	CurrencyOptions []CountryOptionResp

	RowAddURL string

	Err string

	FieldErrors   map[string]string
	HasFieldError bool

	Form any
	Echo any
}

// SkuOptionResp 是建单页可选 SKU 的渲染数据。
type SkuOptionResp struct {
	ID    string
	Label string
}

// CountryOptionResp 是国家 / 币种下拉项的渲染数据。
type CountryOptionResp struct {
	Code     string
	Label    string
	Selected bool
}

// OrderNewItemRowResp 是建单页明细行的渲染数据。
type OrderNewItemRowResp struct {
	VariantID string
	Quantity  string
}

// OrderNewItemRow 是代客建单页表单里的一行明细初始值。
type OrderNewItemRow struct {
	VariantID string
	Quantity  string
}

// OrderNewFormResp 是代客建单页表单的初始值与回显事实（字段名与控件逐字一致）。
type OrderNewFormResp struct {
	ProjectID        string
	CandidateKeyword string
	Email            string
	CustomerName     string
	CustomerPhone    string
	PayMethod        string
	PayTitle         string

	Currency      string
	ShippingTotal string
	CouponCode    string
	Remark        string
	AdminNote     string
	RequestID     string

	ProvisionAccount bool

	SameBilling bool

	ItemsTooMany bool
	Ship         OrderAddress
	Bill         OrderAddress
	Items        []OrderNewItemRow
}

// CouponListPageResp 是优惠码列表页的渲染数据。
type CouponListPageResp struct {
	Title           string `view:"title"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Coupons []*CouponResp
	Total   int64

	StatusValues      []string
	StateLabels       map[string]StatusLabelFact
	FilterStatus      string
	FilterStatusValid bool
	FilterKeyword     string

	// MineOnly 为真时按「分配给我」取词；BasePath 是筛选/重置的规范路径。
	MineOnly bool
	BasePath string

	LoadErr string

	ListQuery string

	Page  int
	Limit int

	Pagination pagination.Page
}

// CouponDetailPageResp 是优惠码详情（核销记录）独立页的渲染数据。
type CouponDetailPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Coupon *CouponResp

	Redemptions     []*CouponRedemptionResp
	RedemptionTotal int64
	RedemptionLimit int

	StateLabels map[string]StatusLabelFact

	ListQuery string
	ListHref  string

	LoadErr string
}

// CouponEditFormView 是优惠码编辑表单片段的渲染数据。
// CouponFormPageResp 是优惠码新建 / 编辑独立页的渲染数据。
type CouponFormPageResp struct {
	Coupon          *CouponResp
	HasCoupon       bool
	SelectedProject string
	CancelHref      string
}

// PendingShipPageViewResp 是待发货页的渲染数据。
type PendingShipPageViewResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Rows  []*PendingShipRow
	Total int64

	FilterKeyword string

	LoadFailed bool
	LoadError  string

	Page  int
	Limit int

	Base string
}

// Paging 只交分页事实（总数 / 当前页 / 每页条数），窗口与链接由模板算。
func (v PendingShipPageViewResp) Paging() pagination.Page {
	return pagination.Page{Total: v.Total, Page: v.Page, Limit: v.Limit, Base: v.Base}
}

// CarrierListPageResp 是承运商页的渲染数据。
type CarrierListPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Carriers []*CarrierResp

	LoadFailed bool
	LoadError  string
}

// CarrierFormPageResp 是承运商新建 / 编辑页的数据：Carrier 为 nil 表示新建。
type CarrierFormPageResp struct {
	Carrier         *CarrierResp
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	CancelHref      string
}

// ShipFormFragmentResp 是发货表单片段（抽屉内容）的视图形状。
type ShipFormFragmentResp struct {
	Form      *ShipForm
	CSRFToken string
}

// ReturnWarehouseResp 是退货页可选仓库的渲染数据。
type ReturnWarehouseResp struct {
	ID        string
	Name      string
	Code      string
	IsDefault bool
}

// ReturnListPageResp 是退货列表页的渲染数据。
type ReturnListPageResp struct {
	Title           string `view:"title"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Returns []*ReturnResp
	Counts  map[string]int64
	Total   int64

	CountsAll int64

	StatusTabs []StatusTabResp

	ReturnStatusLabels map[string]StatusLabelFact
	OrderStatusLabels  map[string]StatusLabelFact

	FilterStatus  string
	FilterKeyword string
	FilterOrderID uint64

	LoadErr string

	ListQuery string

	CountryLabel func(string) string

	Page  int
	Limit int

	Pagination pagination.Page
}

// ReturnDetailPageResp 是退货详情页的渲染数据：只读事实 + 状态决定的动作入口。
type ReturnDetailPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Detail *ReturnDetailResp

	ReturnStatusLabels map[string]StatusLabelFact
	OrderStatusLabels  map[string]StatusLabelFact
	CountryLabel       func(string) string

	ListQuery string
	ListHref  string

	LoadErr string

	CanApprove     bool
	CanReject      bool
	CanReceive     bool
	CanRetryRefund bool
	ApproveURL     string
	RejectURL      string
	ReceiveURL     string
	RetryRefundURL string
}

// ReturnActionPageResp 是退货动作页的渲染数据（审核 / 拒绝 / 收货 / 补退款）。
type ReturnActionPageResp struct {
	Title string `view:"title"`

	Action string

	SelectedProject string

	Detail     *ReturnDetailResp
	Warehouses []ReturnWarehouseResp

	ReturnStatusLabels map[string]StatusLabelFact

	ListHref string

	LoadErr string
}

// OrderSalesPageResp 是销售概览页的渲染数据。
type OrderSalesPageResp struct {
	Title string `view:"title"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Todo SalesTodoResp

	Overview *SalesOverviewResp

	FilterFrom   string
	FilterTo     string
	FilterStatus string
	Monthly      int

	StatusQuickValues []string

	OrderStatusLabel func(string) string

	LoadErr string

	ListQuery string
}

// SalesTodoResp 是 OrderSalesPageResp.Todo 的字段值，模板按字段名访问。
type SalesTodoResp struct {
	AlertCount  int
	PendingShip int
	Total       int
}
