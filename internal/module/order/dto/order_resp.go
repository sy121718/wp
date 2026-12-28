package orderdto

import json "go_wp/pkg/jsonx"

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// OrderExportRow 导出金额使用主货币单位，订单原始金额仍为分。
type OrderExportRow struct {
	*OrderResp
	SubtotalMajor, DiscountMajor, ShippingMajor, TotalMajor float64
	PaymentName                                             string
	CreatedAt                                               string
}

// OrderActions 表示订单当前业务状态允许的操作，路由授权另行校验。
type OrderActions struct {
	CanPay, CanCancel, CanDispatch, CanChangeAddress, CanReplace bool
	CanFinish, CanStartAftersale, CanNote, CanAdjustCompleted    bool
	CanAdjustItems                                               bool
}

type OrderResp struct {
	TaxRefundedTotal int64           `json:"taxRefundedTotal"`
	TaxSnapshot      json.RawMessage `json:"taxSnapshot"`
	NetSubtotal      int64           `json:"netSubtotal"`
	TaxAddedTotal    int64           `json:"taxAddedTotal"`
	PricesIncludeTax bool            `json:"pricesIncludeTax"`
	PartialRefund    bool            `json:"-"`
	PartialReturn    bool            `json:"-"`
	ID               uint64          `json:"id"`
	ProjectID        string          `json:"projectId"`
	OrderNo          string          `json:"orderNo"`
	Status           string          `json:"status"`
	ReserveStatus    string          `json:"reserveStatus"`
	FulfillError     string          `json:"fulfillError,omitempty"`
	MissingSKUs      []string        `json:"missingSkus,omitempty"`

	ItemQty             int      `json:"itemQty,omitempty"`
	ShippedQty          int      `json:"shippedQty,omitempty"`
	PackageCount        int      `json:"packageCount,omitempty"`
	ShippedPackageCount int      `json:"shippedPackageCount,omitempty"`
	ReturnedQty         int      `json:"returnedQty,omitempty"`
	RefundedAmount      int64    `json:"refundedAmount,omitempty"`
	TrackingNos         []string `json:"trackingNos,omitempty"`

	UserID                  *uint64 `json:"userId"`
	CustomerEmail           string  `json:"customerEmail"`
	CustomerName            string  `json:"customerName"`
	CustomerPhone           string  `json:"customerPhone"`
	Currency                string  `json:"currency"`
	Subtotal                int64   `json:"subtotal"`
	DiscountTotal           int64   `json:"discountTotal"`
	MembershipDiscountTotal int64   `json:"membershipDiscountTotal"`
	ShippingTotal           int64   `json:"shippingTotal"`
	TaxTotal                int64   `json:"taxTotal"`
	Total                   int64   `json:"total"`
	ShipName                string  `json:"shipName"`
	ShipPhone               string  `json:"shipPhone"`
	ShipProvince            string  `json:"shipProvince"`
	ShipCity                string  `json:"shipCity"`
	ShipDistrict            string  `json:"shipDistrict"`
	ShipAddress             string  `json:"shipAddress"`
	ShipZip                 string  `json:"shipZip"`

	ShipCountry        string          `json:"shipCountry"`
	BillName           string          `json:"billName"`
	BillPhone          string          `json:"billPhone"`
	BillProvince       string          `json:"billProvince"`
	BillCity           string          `json:"billCity"`
	BillDistrict       string          `json:"billDistrict"`
	BillAddress        string          `json:"billAddress"`
	BillZip            string          `json:"billZip"`
	BillCountry        string          `json:"billCountry"`
	PaymentMethod      string          `json:"paymentMethod"`
	PaymentMethodTitle string          `json:"paymentMethodTitle"`
	TransactionID      string          `json:"transactionId"`
	PaidAt             *utils.JSONTime `json:"paidAt"`
	CompletedAt        *utils.JSONTime `json:"completedAt"`
	CreatedVia         string          `json:"createdVia"`
	IPAddress          string          `json:"ipAddress"`
	UserAgent          string          `json:"userAgent"`
	AdminNote          string          `json:"adminNote"`
	Attribution        *Attribution    `json:"attribution,omitempty"`
	Remark             string          `json:"remark"`
	CancelReason       string          `json:"cancelReason"`
	CreateTime         utils.JSONTime  `json:"createTime"`
	UpdateTime         utils.JSONTime  `json:"updateTime"`

	// 阶段 E 快照：汇率、成本利润、费用退款、冻结与订单设置快照（金额均分）。
	FXRate                   string          `json:"fxRate"`
	FXBaseCode               string          `json:"fxBaseCode"`
	BaseTotal                int64           `json:"baseTotal"`
	CustomerShippingFee      int64           `json:"customerShippingFee"`
	BaseCustomerShippingFee  int64           `json:"baseCustomerShippingFee"`
	DiscountAmount           int64           `json:"discountAmount"`
	CostTotal                int64           `json:"costTotal"`
	ShipCostTotal            int64           `json:"shipCostTotal"`
	FeeTotal                 int64           `json:"feeTotal"`
	RefundTotal              int64           `json:"refundTotal"`
	ProfitAmount             int64           `json:"profitAmount"`
	ProfitIsEstimated        bool            `json:"profitIsEstimated"`
	FrozenAt                 *utils.JSONTime `json:"frozenAt"`
	ReturnWindowDaysSnapshot int             `json:"returnWindowDaysSnapshot"`
}

type OrderItemResp struct {
	TaxSnapshot        json.RawMessage `json:"taxSnapshot"`
	MembershipDiscount int64           `json:"membershipDiscount"`
	RuleDiscount       int64           `json:"ruleDiscount"`
	DiscountSnapshot   json.RawMessage `json:"discountSnapshot"`
	CouponDiscount     int64           `json:"couponDiscount"`
	CouponSnapshot     json.RawMessage `json:"couponSnapshot"`
	PurchaseSnapshot   json.RawMessage `json:"purchaseSnapshot"`
	ID                 uint64          `json:"id"`
	ProductID          string          `json:"productId"`
	VariantID          string          `json:"variantId"`
	ProductName        string          `json:"productName"`
	VariantLabel       string          `json:"variantLabel"`
	SKU                string          `json:"sku"`
	UnitPrice          int64           `json:"unitPrice"`
	Quantity           int             `json:"quantity"`
	LineSubtotal       int64           `json:"lineSubtotal"`
	LineDiscount       int64           `json:"lineDiscount"`
	LineTax            int64           `json:"lineTax"`
	LineTotal          int64           `json:"lineTotal"`

	// 阶段 E：成本经仓库出库单 source_ref 回读，不再挂在订单行。
	CostPrice          *int64          `json:"costPrice"`
	SKULines           json.RawMessage `json:"skuLines"`
	CategorySnapshot   json.RawMessage `json:"categorySnapshot"`
	BrandSnapshot      string          `json:"brandSnapshot"`
	ImageURL           string          `json:"imageUrl"`
	IsBundle           bool            `json:"isBundle"`
	IsReship           bool            `json:"isReship,omitempty"`
	ReshipSourceItemID *uint64         `json:"reshipSourceItemId,omitempty"`
}

type CancelOrderResp struct{}

type StatusLogResp struct {
	FromStatus   string         `json:"fromStatus"`
	ToStatus     string         `json:"toStatus"`
	OperatorType string         `json:"operatorType"`
	OperatorName string         `json:"operatorName"`
	Remark       string         `json:"remark"`
	CreateTime   utils.JSONTime `json:"createTime"`
}

type CreateOrderResp struct {
	ID       uint64 `json:"id"`
	OrderNo  string `json:"orderNo"`
	Status   string `json:"status"`
	Total    int64  `json:"total"`
	Currency string `json:"currency"`

	Duplicated bool `json:"duplicated"`

	AccountMailed bool `json:"accountMailed"`

	ReserveStatus string `json:"reserveStatus,omitempty"`
	FulfillError  string `json:"fulfillError,omitempty"`
}

type PayOrderResp struct {
	ID            uint64   `json:"id"`
	OrderNo       string   `json:"orderNo"`
	Status        string   `json:"status"`
	ReserveStatus string   `json:"reserveStatus"`
	FulfillError  string   `json:"fulfillError,omitempty"`
	MissingSKUs   []string `json:"missingSkus,omitempty"`
	TransactionID string   `json:"transactionId"`

	AlreadyPaid bool `json:"alreadyPaid"`

	NeedsManualReview bool `json:"needsManualReview"`
}

type OrderDetailResp struct {
	Head  *OrderResp       `json:"head"`
	Items []*OrderItemResp `json:"items"`
	Logs  []*StatusLogResp `json:"logs"`
}

type OrderListResp struct {
	TrackingEnabled bool            `json:"-"`
	Pagination      pagination.Page `json:"-"`
	List            []*OrderResp    `json:"list"`
	Total           int64           `json:"total"`
	Page            int             `json:"page,omitempty"`
	Limit           int             `json:"limit,omitempty"`

	// From / To 是生效后的下单日区间（含首尾）；空串表示没有时间筛选。
	From string `json:"from"`
	To   string `json:"to"`

	Counts    map[string]int64 `json:"counts"`
	CountsAll int64            `json:"countsAll"`
}

type CouponResp struct {
	BaseCurrency string `json:"-"`
	CouponEligibility
	AutoApply     bool              `json:"autoApply"`
	ProductNames  map[string]string `json:"productNames"`
	VariantNames  map[string]string `json:"variantNames"`
	ID            uint64            `json:"id"`
	ProjectID     string            `json:"projectId"`
	Code          string            `json:"code"`
	Name          string            `json:"name"`
	DiscountType  string            `json:"discountType"`
	DiscountValue int64             `json:"discountValue"`
	MinSubtotal   int64             `json:"minSubtotal"`
	MaxUses       int               `json:"maxUses"`
	UsedCount     int               `json:"usedCount"`
	PerUserLimit  int               `json:"perUserLimit"`
	StartsAt      *utils.JSONTime   `json:"startsAt"`
	EndsAt        *utils.JSONTime   `json:"endsAt"`

	TimeZone   string `json:"timeZone"`
	Status     int    `json:"status"`
	CanToggle  bool   `json:"-"`
	NextStatus int    `json:"-"`

	State      string          `json:"state"`
	StateLabel StatusLabelFact `json:"-"`

	Remark     string         `json:"remark"`
	CreateTime utils.JSONTime `json:"createTime"`
	UpdateTime utils.JSONTime `json:"updateTime"`
}

type CouponListResp struct {
	BatchEnabled, TaxEnabled bool            `json:"-"`
	Pagination               pagination.Page `json:"-"`
	List                     []*CouponResp   `json:"list"`
	Total                    int64           `json:"total"`
	Page                     int             `json:"page,omitempty"`
	Limit                    int             `json:"limit,omitempty"`
}

type CouponValidateResp struct {
	EligibleSubtotal int64  `json:"eligibleSubtotal"`
	EligibleQuantity int    `json:"eligibleQuantity"`
	CouponID         uint64 `json:"couponId"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	DiscountType     string `json:"discountType"`
	DiscountValue    int64  `json:"discountValue"`
	DiscountAmount   int64  `json:"discountAmount"`
	Subtotal         int64  `json:"subtotal"`

	Total int64 `json:"total"`

	Message string `json:"message"`
	Usable  bool   `json:"usable"`
}

type CouponRedemptionResp struct {
	Currency       string         `json:"currency"`
	ID             uint64         `json:"id"`
	CouponID       uint64         `json:"couponId"`
	Code           string         `json:"code"`
	OrderID        uint64         `json:"orderId"`
	OrderNo        string         `json:"orderNo"`
	DiscountAmount int64          `json:"discountAmount"`
	UserID         *uint64        `json:"userId"`
	CreateTime     utils.JSONTime `json:"createTime"`
}

type CouponRedemptionListResp struct {
	List  []*CouponRedemptionResp `json:"list"`
	Total int64                   `json:"total"`
}
