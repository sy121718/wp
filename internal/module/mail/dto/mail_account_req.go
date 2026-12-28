package maildto

type SaveAccountReq struct {
	ID          uint64 `form:"id" json:"id"`
	Name        string `form:"name" json:"name"`
	Purpose     string `form:"purpose" json:"purpose"`
	FromName    string `form:"fromName" json:"fromName"`
	FromEmail   string `form:"fromEmail" json:"fromEmail"`
	ReplyTo     string `form:"replyTo" json:"replyTo"`
	Provider    string `form:"provider" json:"provider"`
	Host        string `form:"host" json:"host"`
	Port        int    `form:"port" json:"port"`
	Username    string `form:"username" json:"username"`
	Password    string `form:"password" json:"password"`
	Encryption  string `form:"encryption" json:"encryption"`
	RatePerHour int    `form:"ratePerHour" json:"ratePerHour"`
	// 发送风控阈值：0 表示该项不启用。
	DailyLimit     int `form:"dailyLimit" json:"dailyLimit"`
	BounceBreakPct int `form:"bounceBreakPct" json:"bounceBreakPct"`
	DomainGapSec   int `form:"domainGapSec" json:"domainGapSec"`
	// SES/API 投递商的额外配置（加密存储）。
	SESRegion      string  `form:"sesRegion" json:"sesRegion"`
	SESAccessKey   string  `form:"sesAccessKey" json:"sesAccessKey"`
	SESSecretKey   string  `form:"sesSecretKey" json:"sesSecretKey"`
	SESEndpointURL string  `form:"sesEndpointUrl" json:"sesEndpointUrl"`
	SNSTopicARN    *string `form:"snsTopicArn" json:"snsTopicArn"`
	WebhookKey     string  `form:"webhookKey" json:"webhookKey"`
	OperatorID     uint64  `form:"-" json:"-"`
}

type TestSendReq struct {
	AccountID uint64 `form:"accountId" json:"accountId" binding:"required"`
	ToEmail   string `form:"toEmail" json:"toEmail" binding:"required,email,max=254"`
	Lang      string `form:"-" json:"-"`
}
