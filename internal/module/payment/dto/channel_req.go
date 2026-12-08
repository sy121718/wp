package paymentdto

// ChannelWriteReq 保存支付通道设置。
type ChannelWriteReq struct {
	ProjectID     string            `form:"projectId" binding:"required,uuid"`
	Code          string            `form:"code" binding:"required,max=40"`
	Driver        string            `form:"driver" binding:"required,max=32"`
	Title         string            `form:"title" binding:"required,max=80"`
	Description   string            `form:"description" binding:"max=300"`
	IconURL       string            `form:"iconUrl" binding:"max=255"`
	Mode          string            `form:"mode" binding:"omitempty,oneof=live sandbox"`
	Enabled       bool              `form:"enabled"`
	Sort          int               `form:"sort"`
	MinAmount     int64             `form:"minAmount"`
	MaxAmount     int64             `form:"maxAmount"`
	FeeRateBPS    int               `form:"feeRateBps"`
	FeeFixedCents int64             `form:"feeFixedCents"`
	CurrencyList  string            `form:"currencyList" binding:"max=400"`
	Currencies    []string          `form:"currencies" binding:"max=100,dive,len=3"`
	FieldKey      []string          `form:"fieldKey" binding:"max=30,dive,max=40"`
	FieldValue    []string          `form:"fieldValue" binding:"max=30,dive,max=16000"`
	Values        map[string]string `form:"-" json:"-"`
	OperatorID    string            `form:"-" json:"-"`
	OperatorName  string            `form:"-" json:"-"`
}

// NotificationTarget 从外部回调寻找待验签工程与通道。
type NotificationTarget struct {
	ProjectID   string `json:"project_id"`
	ChannelCode string `json:"channel_code"`
}

// AdminQuery 筛选工程内的支付记录。
type AdminQuery struct {
	ProjectID string `form:"project" binding:"omitempty,uuid"`
	Code      string `form:"code" binding:"max=40"`
	Driver    string `form:"driver" binding:"max=32"`
	OrderNo   string `form:"order" binding:"max=40"`
	Status    string `form:"status" binding:"max=24"`
	Page      int    `form:"page" binding:"min=0,max=100000"`
}

// DetailQuery 定位单条流水 / 回调日志的只读详情。
type DetailQuery struct {
	ProjectID string `form:"project" binding:"required,uuid"`
	ID        string `form:"id" binding:"required,max=64"`
}

// ChannelTestReq 定位要检查的已保存通道。
type ChannelTestReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	Code      string `form:"code" binding:"required,max=40"`
}
