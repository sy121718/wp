package purchasedto

// PurchaseSettingsForm 是采购设置页表单。
type PurchaseSettingsForm struct {
	ProjectID             string `form:"projectId"`
	DefaultCurrency       string `form:"defaultCurrency"`
	DefaultTermDays       string `form:"defaultTermDays"`
	MatchTolerancePct     string `form:"matchTolerancePct"`
	DueAlertDays          string `form:"dueAlertDays"`
	CodePrefix            string `form:"codePrefix"`
	RequireReceiptVoucher string `form:"requireReceiptVoucher"`
}

// BillForm 是记账单抽屉表单。
type BillForm struct {
	ProjectID     string  `form:"projectId"`
	BillNo        string  `form:"billNo"`
	SourceID      string  `form:"sourceId"`
	Currency      string  `form:"currency"`
	Amount        float64 `form:"amount"`
	BookedAt      string  `form:"bookedAt"`
	OrderID       string  `form:"orderId"`
	AttachmentIDs []int64 `form:"attachmentIds"`
	Remark        string  `form:"remark"`
}

// PaymentForm 是登记付款抽屉表单。
type PaymentForm struct {
	ProjectID     string  `form:"projectId"`
	PaymentNo     string  `form:"paymentNo"`
	SourceID      string  `form:"sourceId"`
	BillID        string  `form:"billId"`
	OrderID       string  `form:"orderId"`
	Currency      string  `form:"currency"`
	Amount        float64 `form:"amount"`
	Method        string  `form:"method"`
	PaidAt        string  `form:"paidAt"`
	AttachmentIDs []int64 `form:"attachmentIds"`
	Remark        string  `form:"remark"`
}
