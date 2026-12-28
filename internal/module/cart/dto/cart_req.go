package cartdto

import (
	ordercontract "go_wp/internal/module/order/contract"
	productcontract "go_wp/internal/module/product/contract"
)

type TrackCookies struct {
	Current string
	First   string
	Session string
	Trail   string

	Visitor string
}

type CartAddReq struct {
	Selections          []productcontract.PurchaseSelectionReq `json:"selections" form:"-"`
	SelectionItemIDs    []string                               `json:"-" form:"selectionItemId"`
	SelectionVariantIDs []string                               `json:"-" form:"selectionVariantId"`
	SelectionQuantities []string                               `json:"-" form:"selectionQuantity"`
	ProjectID           string                                 `json:"projectId" form:"projectId" binding:"required,uuid"`
	VariantID           string                                 `json:"variantId" form:"variantId" binding:"required,uuid"`
	Quantity            int                                    `json:"quantity" form:"quantity"`
	Cookie              string                                 `json:"-" form:"-"`
	VisitorKey          string                                 `json:"-" form:"-"`
	UserID              *uint64                                `json:"-" form:"-"`
}

type CartSetQuantityReq struct {
	ProjectID  string  `json:"projectId" form:"projectId" binding:"required,uuid"`
	LineID     string  `json:"lineId" form:"lineId" binding:"required,uuid"`
	Quantity   *int    `json:"quantity" form:"quantity" binding:"required"`
	Cookie     string  `json:"-" form:"-"`
	VisitorKey string  `json:"-" form:"-"`
	UserID     *uint64 `json:"-" form:"-"`
}

type CartViewReq struct {
	ShippingProgress bool    `json:"shippingProgress,omitempty" form:"shippingProgress"`
	ProjectID        string  `json:"projectId" form:"projectId" binding:"required,uuid"`
	Cookie           string  `json:"-" form:"-"`
	VisitorKey       string  `json:"-" form:"-"`
	UserID           *uint64 `json:"-" form:"-"`
}

type CartCheckoutReq struct {
	ShippingProgress    bool   `json:"shippingProgress,omitempty" form:"shippingProgress"`
	AcquisitionID       string `json:"-" form:"-"`
	AcquisitionActorKey string `json:"-" form:"-"`
	CheckoutActorKey    string `json:"-" form:"-"`
	QuoteToken          string `json:"quoteToken" form:"quoteToken" binding:"max=4096"`
	PaymentMethod       string `form:"paymentMethod" json:"paymentMethod" binding:"max=40"`
	PaymentToken        string `form:"paymentToken" json:"paymentToken" binding:"max=4096"`
	PaymentSession      string `form:"paymentSession" json:"paymentSession" binding:"max=512"`
	ReturnURL           string `form:"returnUrl" json:"returnUrl" binding:"max=1000"`
	CancelURL           string `form:"cancelUrl" json:"cancelUrl" binding:"max=1000"`
	ProjectID           string `json:"projectId" form:"projectId" binding:"required,uuid"`
	Cookie              string `json:"-" form:"-"`

	Email string `json:"email" form:"email"`
	Name  string `json:"name" form:"name"`
	Phone string `json:"phone" form:"phone"`

	Shipping ordercontract.OrderAddress `json:"shipping" form:"-"`
	Billing  ordercontract.OrderAddress `json:"billing" form:"-"`

	Remark string `json:"remark" form:"remark"`

	RequestID string `json:"requestId" form:"requestId" binding:"required,max=100"`

	Locale string `json:"locale" form:"locale"`

	CouponCode string `json:"couponCode" form:"couponCode"`

	Tracking TrackCookies `json:"-" form:"-"`

	UserID    *uint64 `json:"-" form:"-"`
	IPAddress string  `json:"-" form:"-"`
	UserAgent string  `json:"-" form:"-"`
}

type CheckoutFormReq struct {
	CartCheckoutReq
	ShipName     string `form:"shipName"`
	ShipPhone    string `form:"shipPhone"`
	Country      string `form:"country"`
	Province     string `form:"province"`
	City         string `form:"city"`
	District     string `form:"district"`
	Address      string `form:"address"`
	Zip          string `form:"zip"`
	BillName     string `form:"billName"`
	BillPhone    string `form:"billPhone"`
	BillCountry  string `form:"billCountry"`
	BillProvince string `form:"billProvince"`
	BillCity     string `form:"billCity"`
	BillDistrict string `form:"billDistrict"`
	BillAddress  string `form:"billAddress"`
	BillZip      string `form:"billZip"`
}

type ReorderReq struct {
	ProjectID  string  `form:"projectId" binding:"required,uuid"`
	OrderID    uint64  `form:"orderId" binding:"required"`
	Cookie     string  `form:"-" json:"-"`
	VisitorKey string  `form:"-" json:"-"`
	UserID     *uint64 `form:"-" json:"-"`
}
