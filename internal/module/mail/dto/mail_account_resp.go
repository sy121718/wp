package maildto

type AccountItem struct {
	CanSetDefault, CanResume bool   `json:"-"`
	ID                       uint64 `json:"id"`
	Name                     string `json:"name"`
	Purpose                  string `json:"purpose"`
	IsDefault                bool   `json:"isDefault"`
	FromName                 string `json:"fromName"`
	FromEmail                string `json:"fromEmail"`
	ReplyTo                  string `json:"replyTo"`
	Provider                 string `json:"provider"`
	Host                     string `json:"host"`
	Port                     int    `json:"port"`
	Username                 string `json:"username"`
	Encryption               string `json:"encryption"`
	RatePerHour              int    `json:"ratePerHour"`
	DailyLimit               int    `json:"dailyLimit"`
	BounceBreakPct           int    `json:"bounceBreakPct"`
	DomainGapSec             int    `json:"domainGapSec"`
	Status                   int    `json:"status"`
	PauseReason              string `json:"pauseReason"`
	// WebhookURL 是投递商回调地址（含不可猜 token），页面复制给厂商配置。
	SNSTopicARN    string `json:"snsTopicArn"`
	WebhookURL     string `json:"webhookUrl"`
	SESRegion      string `json:"sesRegion"`
	HasConfig      bool   `json:"hasConfig"`
	HasPassword    bool   `json:"hasPassword"`
	Incomplete     bool   `json:"incomplete"`
	LastCheckAt    string `json:"lastCheckAt"`
	LastCheckError string `json:"lastCheckError"`
}

// MailAccountFormPageResp 是发信账号新建 / 编辑页的数据：Account 为 nil 表示新建。
type MailAccountFormPageResp struct {
	Account    *AccountItem
	CancelHref string

	// HasCipherSecret 是 app.secret 的配置事实（false 时页面顶部引导先配置密钥）。
	HasCipherSecret bool
}

type TestSendResp struct {
	OK        bool   `json:"ok"`
	To        string `json:"to"`
	ErrorKind string `json:"errorKind"`
	Error     string `json:"error"`
}
