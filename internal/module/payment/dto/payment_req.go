package paymentdto

// AvailableQuery 绑定公开通道查询参数。
type AvailableQuery struct {
	GiftCard    bool   `form:"giftCard"`
	ProjectID   string `form:"project" binding:"required,uuid"`
	Currency    string `form:"currency" binding:"required,len=3"`
	AmountMinor int64  `form:"amount" binding:"min=0"`
	Country     string `form:"country" binding:"omitempty,len=2"`
}

// ReturnQuery 绑定支付回跳查询参数。
//
// 只声明 ref：它是原发起交易的标识，缺失或非法时由 service 按既有语义返回 404。
// 其余网关参数（如 sign_verify）保持原样透传给驱动核对，不从查询串逐项建模。
type ReturnQuery struct {
	Ref string `form:"ref"`
}

// Address 保存提供给网关的地址快照。
type Address struct {
	Name       string `json:"name"`
	FirstName  string `json:"first_name,omitempty"`
	LastName   string `json:"last_name,omitempty"`
	Email      string `json:"email,omitempty"`
	Phone      string `json:"phone,omitempty"`
	Company    string `json:"company,omitempty"`
	Address    string `json:"address,omitempty"`
	Address2   string `json:"address2,omitempty"`
	City       string `json:"city,omitempty"`
	State      string `json:"state,omitempty"`
	PostalCode string `json:"postal_code,omitempty"`
	Country    string `json:"country,omitempty"`
}

// Customer 保存付款所需的联系人事实。
type Customer struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone,omitempty"`
}

// Item 是向网关提供的已计价商品快照。
type Item struct {
	Name            string `json:"name"`
	SKU             string `json:"sku,omitempty"`
	Quantity        int    `json:"quantity"`
	UnitAmountMinor int64  `json:"unit_amount_minor"`
}

// InitiateReq 由可信调用方使用已创建订单的金额填写。
type InitiateReq struct {
	ProjectID, ChannelCode          string
	OrderID                         uint64
	OrderNo, Currency               string
	AmountMinor                     int64
	Customer                        Customer
	Billing, Shipping               Address
	Items                           []Item
	PaymentToken, SessionID         string
	ReturnURL, CancelURL, NotifyURL string
	IPAddress, UserAgent            string
	IdempotencyKey                  string
}

// RefundReq 使用售后记录中的退款编号作为幂等键。
type RefundReq struct {
	ProjectID                           string
	OrderID                             uint64
	OrderNo, RefundNo, Currency, Reason string
	AmountMinor                         int64
}

// MockCompleteReq 绑定站内模拟收银台的提交参数。
type MockCompleteReq struct {
	ProjectID   string `form:"projectId" binding:"required,uuid"`
	ChannelCode string `form:"channelCode" binding:"required,max=40"`
	Ref         string `form:"ref" binding:"required,uuid"`
	Outcome     string `form:"outcome" binding:"required,oneof=paid failed cancelled"`
	ConfirmSig  string `form:"confirmSig" binding:"required,max=128"`
}
