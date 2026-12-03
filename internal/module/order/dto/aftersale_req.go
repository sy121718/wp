package orderdto

// AftersaleCreateForm 是后台客服建单表单。金额以原币分提交。
type AftersaleCreateForm struct {
	ProjectID        string   `form:"projectId" binding:"required,uuid"`
	OrderID          uint64   `form:"orderId" binding:"required"`
	ServiceType      string   `form:"serviceType" binding:"required,oneof=return_refund refund_only exchange reship gift"`
	Reason           string   `form:"reason" binding:"required,max=255"`
	RefundAmount     int64    `form:"refundAmount" binding:"min=0"`
	AdjustDay        string   `form:"adjustDay"`
	AttachmentIDs    []int64  `form:"attachmentIds" binding:"max=20,dive,gt=0"`
	ReturnItemIDs    []uint64 `form:"returnItemIds" binding:"max=100"`
	ReturnQuantities []int    `form:"returnQuantities" binding:"max=100"`
	ReshipItemIDs    []uint64 `form:"reshipItemIds" binding:"max=100"`
	ReshipQuantities []int    `form:"reshipQuantities" binding:"max=100"`
	OperatorID       uint64   `form:"-" json:"-"`
	OperatorName     string   `form:"-" json:"-"`
}

// AftersaleActionForm 定位客服要确认退款或作废的售后单。
type AftersaleActionForm struct {
	Original     bool   `form:"original"`
	ProjectID    string `form:"projectId" binding:"required,uuid"`
	ReturnID     uint64 `form:"returnId" binding:"required"`
	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}
