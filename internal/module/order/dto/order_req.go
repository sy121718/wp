package orderdto

import (
	productcontract "go_wp/internal/module/product/contract"
	"strings"
)

func NormalizeCountryCode(raw string) string {
	v := strings.TrimSpace(raw)
	if len(v) != 2 {
		return ""
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return ""
		}
	}
	return strings.ToUpper(v)
}

type OrderItemReq struct {
	LineID     string                                 `json:"lineId" form:"lineId"`
	Selections []productcontract.PurchaseSelectionReq `json:"selections,omitempty" form:"-"`
	VariantID  string                                 `json:"variantId" form:"variantId"`
	Quantity   int                                    `json:"quantity" form:"quantity"`

	WarehouseID string `json:"warehouseId" form:"warehouseId"`
}

type OrderAddress struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Province string `json:"province"`
	City     string `json:"city"`
	District string `json:"district"`
	Address  string `json:"address"`
	Zip      string `json:"zip"`

	Country string `json:"country"`
}

type CreateOrderReq struct {
	AuthenticatedUserID   *uint64        `json:"-" form:"-"`
	AcquisitionID         string         `json:"-" form:"-"`
	AcquisitionActorKey   string         `json:"-" form:"-"`
	DeferTax              bool           `json:"-" form:"-"`
	CheckoutActorKey      string         `json:"-" form:"-"`
	AutomaticShipping     bool           `json:"-" form:"-"`
	ExpectedCheckout      *CheckoutQuote `json:"-" form:"-"`
	PricingIdentityFrozen bool           `json:"-" form:"-"`
	PricingUserID         *uint64        `json:"-" form:"-"`
	RequirePublished      bool           `json:"-" form:"-"`
	ProjectID             string         `json:"projectId" form:"projectId"`
	SourceSiteID          string         `json:"sourceSiteId" form:"sourceSiteId"`
	SourceDomain          string         `json:"sourceDomain" form:"sourceDomain"`
	CustomerEmail         string         `json:"customerEmail" form:"customerEmail"`
	CustomerName          string         `json:"customerName" form:"customerName"`
	CustomerPhone         string         `json:"customerPhone" form:"customerPhone"`
	Items                 []OrderItemReq `json:"items" form:"items"`
	Shipping              OrderAddress   `json:"shipping" form:"shipping"`
	Billing               OrderAddress   `json:"billing" form:"billing"`
	PaymentMethod         string         `json:"paymentMethod" form:"paymentMethod"`
	PaymentMethodTitle    string         `json:"paymentMethodTitle" form:"paymentMethodTitle"`

	Currency string `json:"currency" form:"currency"`

	ShippingTotal int64 `json:"shippingTotal" form:"shippingTotal"`
	DiscountTotal int64 `json:"discountTotal" form:"discountTotal"`

	CouponCode string `json:"couponCode" form:"couponCode"`
	Remark     string `json:"remark" form:"remark"`

	RequestID string `json:"requestId" form:"requestId"`

	AdminNote string `json:"adminNote" form:"adminNote"`

	Locale string `json:"locale" form:"locale"`

	ProvisionGuestAccount *bool `json:"provisionGuestAccount" form:"provisionGuestAccount"`

	Attribution *Attribution `json:"attribution" form:"attribution"`

	UserID    *uint64 `json:"-"`
	IPAddress string  `json:"-"`
	UserAgent string  `json:"-"`
	CreateBy  uint64  `json:"-"`
}

type ListOrderReq struct {
	ProjectID     string `form:"projectId"`
	Status        string `form:"status"`
	Keyword       string `form:"keyword"`
	PaymentMethod string `form:"paymentMethod"`

	CreatedVia string `form:"createdVia"`
	// SourceSiteID 按来源站点筛选：空为全部，none 为无来源（后台手工等），其余按 source_site_id 精确匹配。
	SourceSiteID string `form:"sourceSiteId"`
	// ProductID 按商品筛订单（订单里含该商品的订单行）。
	ProductID string `form:"productId"`
	// From / To 是下单日区间（ISO 日期，含首尾）；空串表示不按时间筛。
	From   string  `form:"from"`
	To     string  `form:"to"`
	Page   int     `form:"page"`
	Offset int     `form:"offset"`
	Limit  int     `form:"limit"`
	UserID *uint64 `form:"-"`
	// IDs 是页面的可见范围过滤，只由服务端填充；不从查询串或 JSON 注入。
	IDs []uint64 `form:"-" json:"-"`
}

// OrderAssignFormReq 是订单分配表单：管理员与角色都可多选。
type OrderAssignFormReq struct {
	ProjectID string   `form:"projectId"`
	RecordID  string   `form:"recordId"`
	AdminIDs  []uint64 `form:"adminIds"`
	RoleCodes []string `form:"roleCodes"`
}

// OrderAssignQuery 是分配抽屉的查询。
type OrderAssignQuery struct {
	ProjectID string `form:"projectId"`
	OrderID   string `form:"orderId"`
}

type GetOrderReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	OrderID   uint64 `form:"orderId" json:"orderId"`
}

type ChangeStatusReq struct {
	OrderID  uint64 `json:"orderId" form:"orderId"`
	ToStatus string `json:"toStatus" form:"toStatus"`
	Remark   string `json:"remark" form:"remark"`

	OperatorType string `json:"-"`
	OperatorID   uint64 `json:"-"`
	OperatorName string `json:"-"`
}

type CancelOrderReq struct {
	OrderID uint64 `json:"orderId" form:"orderId"`
	Reason  string `json:"reason" form:"reason"`

	ProjectID string `json:"-"`

	OperatorType string `json:"-"`
	OperatorID   uint64 `json:"-"`
	OperatorName string `json:"-"`
}

type PayOrderReq struct {
	OrderID uint64 `json:"orderId" form:"orderId"`

	PaymentMethod      string `json:"paymentMethod" form:"paymentMethod"`
	PaymentMethodTitle string `json:"paymentMethodTitle" form:"paymentMethodTitle"`
	TransactionID      string `json:"transactionId" form:"transactionId"`
	Remark             string `json:"remark" form:"remark"`

	OperatorType string `json:"-"`
	OperatorID   uint64 `json:"-"`
	OperatorName string `json:"-"`
}

type RefundOrderReq struct {
	Original      bool   `json:"original" form:"original"`
	OrderID       uint64 `json:"orderId" form:"orderId"`
	Reason        string `json:"reason" form:"reason"`
	TransactionID string `json:"transactionId" form:"transactionId"`

	OperatorType string `json:"-"`
	OperatorID   uint64 `json:"-"`
	OperatorName string `json:"-"`
}

type UpdateOrderNoteReq struct {
	OrderID   uint64 `json:"orderId" form:"orderId"`
	AdminNote string `json:"adminNote" form:"adminNote"`

	OperatorType string `json:"-" form:"-"`
	OperatorID   uint64 `json:"-" form:"-"`
	OperatorName string `json:"-" form:"-"`
}

type GetOrderByNoReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	OrderNo   string `form:"orderNo" json:"orderNo"`
}

type CouponSaveReq struct {
	CouponEligibility
	AutoApply bool   `json:"autoApply" form:"autoApply,checkbox=1"`
	ID        uint64 `form:"id" json:"id"`

	ProjectID string `form:"projectId" json:"projectId"`

	Code string `form:"code" json:"code"`
	Name string `form:"name" json:"name"`

	DiscountType  string `form:"discountType" json:"discountType"`
	DiscountValue int64  `form:"discountValue" json:"discountValue"`

	MinSubtotal int64 `form:"minSubtotal" json:"minSubtotal"`

	MaxUses int `form:"maxUses" json:"maxUses"`

	PerUserLimit int `form:"perUserLimit" json:"perUserLimit"`

	StartsAt string `form:"startsAt" json:"startsAt"`
	EndsAt   string `form:"endsAt" json:"endsAt"`

	Status int    `form:"status" json:"status"`
	Remark string `form:"remark" json:"remark"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

type CouponListReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	Keyword   string `form:"keyword" json:"keyword"`

	Status string `form:"status" json:"status"`
	Page   int    `form:"page" json:"page"`
	Offset int    `form:"offset" json:"offset"`
	Limit  int    `form:"limit" json:"limit"`
	// IDs 是页面可见范围过滤，只由服务端填充。
	IDs []uint64 `form:"-" json:"-"`
}

// CouponAssignFormReq 是优惠码分配表单：管理员与角色都可多选。
type CouponAssignFormReq struct {
	ProjectID string   `form:"projectId"`
	RecordID  string   `form:"recordId"`
	AdminIDs  []uint64 `form:"adminIds"`
	RoleCodes []string `form:"roleCodes"`
}

type CouponValidateReq struct {
	Country       string         `json:"country" form:"country"`
	Province      string         `json:"province" form:"province"`
	SiteID        string         `json:"siteId" form:"siteId"`
	Items         []OrderItemReq `json:"items" form:"-"`
	CustomerEmail string         `json:"customerEmail" form:"customerEmail"`
	Currency      string         `json:"currency" form:"currency"`
	ProjectID     string         `form:"projectId" json:"projectId"`
	Code          string         `form:"code" json:"code"`

	Subtotal int64 `form:"subtotal" json:"subtotal"`

	UserID uint64 `form:"-" json:"-"`
}

type CouponRedemptionListReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	CouponID  uint64 `form:"couponId" json:"couponId"`
	Code      string `form:"code" json:"code"`
	OrderID   uint64 `form:"orderId" json:"orderId"`
	Offset    int    `form:"offset" json:"offset"`
	Limit     int    `form:"limit" json:"limit"`
}

// OpenAPIOrderProjectQuery 是 Open API v1 订单查询可选工程筛选参数。
type OpenAPIOrderProjectQuery struct {
	ProjectID string `form:"projectId"`
}

// OpenAPIShipOrderReq 是 Open API v1 订单发货 JSON 入参（orderId 由路径参数提供）。
type OpenAPIShipOrderReq struct {
	ProjectID   string        `json:"projectId"`
	RequestID   string        `json:"requestId"`
	CarrierID   string        `json:"carrierId"`
	CarrierName string        `json:"carrierName"`
	TrackingNo  string        `json:"trackingNo"`
	Remark      string        `json:"remark"`
	Lines       []ShipLineReq `json:"lines"`
}

// OpenAPICancelOrderReq 是 Open API v1 取消订单 JSON 入参。
type OpenAPICancelOrderReq struct {
	ProjectID string `json:"projectId"`
	Reason    string `json:"reason"`
}

// OpenAPIRefundOrderReq 是 Open API v1 订单退款 JSON 入参。
type OpenAPIRefundOrderReq struct {
	ProjectID     string `json:"projectId"`
	Original      bool   `json:"original"`
	Reason        string `json:"reason"`
	TransactionID string `json:"transactionId"`
}

// OpenAPIAftersaleResolveReq 是 Open API v1 售后单审核（同意/拒绝）JSON 入参。
type OpenAPIAftersaleResolveReq struct {
	ProjectID     string `json:"projectId"`
	Action        string `json:"action" binding:"required,oneof=approve reject"`
	Remark        string `json:"remark"`
	AutoReceive   bool   `json:"autoReceive"`
	WarehouseID   string `json:"warehouseId"`
	TransactionID string `json:"transactionId"`
}
