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
	Sites           []projectcontract.SiteResp
	SelectedSiteID  string

	Orders []*OrderResp
	Counts map[string]int64
	Total  int64

	StatusTabs []StatusTabResp
	CountsAll  int64

	OrderStatusLabels map[string]StatusLabelFact

	CountryLabel func(string) string

	FilterStatus    string
	FilterKeyword   string
	FilterPayment   string
	FilterFrom      string
	FilterTo        string
	FilterProductID string
	HasFilter       bool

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

// ComputeHasFilter 判断订单列表当前是否启用了除工程与页码外的筛选条件。
func (r *OrderListPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return r.FilterStatus != "" || r.FilterKeyword != "" || r.FilterPayment != "" ||
		r.FilterCreatedVia != "" || r.SelectedSiteID != "" ||
		r.FilterFrom != "" || r.FilterTo != "" || r.FilterProductID != ""
}

// OrderDetailPageResp 是订单详情页的渲染数据：只读事实 + 列表返回上下文。
type OrderDetailPageResp struct {
	Title string `view:"title"`

	SelectedProject string
	Order           *OrderDetailResp

	OrderStatusLabels map[string]StatusLabelFact
	CreatedViaFacts   map[string]StatusLabelFact

	CountryLabel func(string) string

	// ListQuery 是返回列表时保留的筛选上下文（不含 orderId）。
	ListQuery string
	// ListHref 是「返回列表」的完整链接。
	ListHref string

	Origin            string
	AftersaleAllowed  bool
	AddressAllowed    bool
	CorrectionAllowed bool

	// Blocks 是阶段 E 的业务区块（金额拆解 / 利润 / 包裹 / 费用 / 售后 / 更正）。
	Blocks *OrderEBlockViews

	// DiscountDetails 是下单时命中的折扣规则明细。
	DiscountDetails []*OrderDiscountDetailResp

	// CustomerHistory 是该客户在本工程内的历史订单摘要（按登录用户或下单邮箱关联）。
	CustomerHistory *CustomerOrderHistoryResp

	LoadErr string
}

// OrderNewPageResp 是代客建单页的渲染数据。
type OrderNewPageResp struct {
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

	Err string

	Form any
	Echo any
}

// SkuOptionResp 是建单页可选 SKU 的渲染数据。
type SkuOptionResp struct {
	ID           string
	ProductName  string
	SKUCode      string
	Price        float64
	HasAvailable bool
	Available    int
}

// CountryOptionResp 是国家 / 币种下拉项的渲染数据。
type CountryOptionResp struct {
	Code      string
	Label     string
	Selected  bool
	IsDefault bool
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

	FilterStatus    string
	FilterKeyword   string
	FilterOrderID   uint64
	FilterProductID string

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
	CanRefund      bool
	CanCancel      bool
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

// SalesTodoResp 是 OrderSalesPageResp.Todo 的字段值，模板按字段名访问。
type SalesTodoResp struct {
	AlertCount  int
	PendingShip int
	Total       int
}

// OrderDiscountDetailResp 是订单上一条折扣规则命中明细（只读展示）。
type OrderDiscountDetailResp struct {
	RuleName string
	Kind     string
	Amount   int64
}
