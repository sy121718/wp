package orderdto

// OrderNotifySettingsResp 是订单通知设置（每个状态一个模板 key，空串 = 该状态不发邮件）。
type OrderNotifySettingsResp struct {
	PendingTemplate    string
	PaidTemplate       string
	ProcessingTemplate string
	ShippedTemplate    string
	CompletedTemplate  string
	CancelledTemplate  string
	RefundedTemplate   string
	NoteTemplate       string
}

// OrderNotifySettingsFormReq 是订单通知设置的表单。
type OrderNotifySettingsFormReq struct {
	ProjectID          string `form:"projectId"`
	PendingTemplate    string `form:"pendingTemplate"`
	PaidTemplate       string `form:"paidTemplate"`
	ProcessingTemplate string `form:"processingTemplate"`
	ShippedTemplate    string `form:"shippedTemplate"`
	CompletedTemplate  string `form:"completedTemplate"`
	CancelledTemplate  string `form:"cancelledTemplate"`
	RefundedTemplate   string `form:"refundedTemplate"`
	NoteTemplate       string `form:"noteTemplate"`
}

// OrderNotifyTemplateOption 是通知模板下拉的一项。
type OrderNotifyTemplateOption struct {
	Key  string
	Name string
}
