package paymentdto

// ActionType 表示结账完成后由浏览器执行的动作。
type ActionType = string

const (
	ActionNone      = "none"       // 站内回执或线下付款。
	ActionRedirect  = "redirect"   // 跳转至托管收银台。
	ActionFormPost  = "form_post"  // 向网关提交表单。
	ActionIframeSDK = "iframe_sdk" // 使用通道提供的 SDK。
)

// PaymentAction 只包含可交给付款浏览器的数据。
type PaymentAction struct {
	Type         ActionType        `json:"action_type"`
	RedirectURL  string            `json:"redirect_url,omitempty"`
	ActionURL    string            `json:"form_action,omitempty"`
	FormFields   map[string]string `json:"form_fields,omitempty"`
	ScriptURL    string            `json:"script_url,omitempty"`
	ClientToken  string            `json:"client_token,omitempty"`
	SDKParams    map[string]string `json:"sdk_params,omitempty"`
	Instructions string            `json:"instructions,omitempty"`
	BankDetails  map[string]string `json:"bank_details,omitempty"`
}

// AvailableChannel 是访客可用通道及其公开初始化数据。
type AvailableChannel struct {
	Code        string            `json:"code"`
	Driver      string            `json:"driver"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	IconURL     string            `json:"icon_url"`
	ActionMode  ActionType        `json:"action_mode"`
	IframeJSURL string            `json:"iframe_js_url,omitempty"`
	ClientToken string            `json:"client_token,omitempty"`
	SDKParams   map[string]string `json:"sdk_params,omitempty"`
}

// RefundResp 保存原路退款的确认结果。
type RefundResp struct {
	Status           string `json:"status"`
	ProviderRefundNo string `json:"provider_refund_no"`
}

// ReturnReceipt 是不含联系人数据的支付回执。
type ReturnReceipt struct{ OrderNo, Status string }

// MockCashierResp 是站内模拟收银台页面的只读展示事实。
type MockCashierResp struct {
	ProjectID      string
	ChannelCode    string
	ChannelTitle   string
	Ref            string
	OrderNo        string
	Currency       string
	AmountMinor    int64
	AmountText     string
	Status         string
	Instructions   string
	AlreadySettled bool
	ConfirmSig     string
}
