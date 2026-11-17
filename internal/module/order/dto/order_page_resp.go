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
	Menu  string `view:"menu"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Orders []*OrderResp
	Counts map[string]int64
	Total  int64
	Detail *OrderDetailResp

	StatusTabs []StatusTabResp
	CountsAll  int64

	OrderStatusLabel func(string) string

	CountryLabel func(string) string

	FilterStatus  string
	FilterKeyword string
	FilterPayment string

	FulfillmentTabs []StatusTabResp

	FulfillmentCounts map[string]int64

	FulfillmentLabels map[string]StatusLabelFact
	FilterFulfillment string

	CreatedViaValues []string
	FilterCreatedVia string

	CreatedViaLabels map[string]StatusLabelFact

	LoadErr string

	ListQuery string

	Page  int
	Limit int

	Pagination pagination.Page
}

// OrderNewPageResp 是代客建单页的渲染数据。
type OrderNewPageResp struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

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
	Menu            string `view:"menu"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Coupons []*CouponResp
	Total   int64

	Expanded        *CouponResp
	Redemptions     []*CouponRedemptionResp
	RedemptionTotal int64
	RedemptionLimit int

	StatusValues      []string
	StateLabels       map[string]StatusLabelFact
	FilterStatus      string
	FilterStatusValid bool
	FilterKeyword     string

	LoadErr string

	ListQuery string

	Page  int
	Limit int

	Pagination pagination.Page
}

// CouponEditFormView 是优惠码编辑表单片段的渲染数据。
type CouponEditFormView struct {
	Coupon    *CouponResp
	ListQuery string
}

// PendingShipPageViewResp 是待发货页的渲染数据。
type PendingShipPageViewResp struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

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
	Menu  string `view:"menu"`

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Carriers []*CarrierResp

	LoadFailed bool
	LoadError  string
}

// ShipFormFragmentResp 是发货表单片段（抽屉内容）的视图形状。
type ShipFormFragmentResp struct {
	Form      *ShipForm
	CSRFToken string
}

// ReturnWarehouseResp 是退货页可选仓库的渲染数据。
type ReturnWarehouseResp struct {
	ID   string
	Name string
}

// ReturnListPageResp 是退货列表页的渲染数据。
type ReturnListPageResp struct {
	Title           string `view:"title"`
	Menu            string `view:"menu"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Returns []*ReturnResp
	Counts  map[string]int64
	Total   int64

	CountsAll int64
	Detail    *ReturnDetailResp

	StatusTabs []StatusTabResp

	ReturnStatusLabels map[string]StatusLabelFact
	OrderStatusLabels  map[string]StatusLabelFact

	FilterStatus  string
	FilterKeyword string
	FilterOrderID uint64

	LoadErr string

	ListQuery string

	Warehouses []ReturnWarehouseResp

	CountryLabel func(string) string

	Page  int
	Limit int

	Pagination pagination.Page
}

// OrderSalesPageResp 是销售概览页的渲染数据。
type OrderSalesPageResp struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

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
