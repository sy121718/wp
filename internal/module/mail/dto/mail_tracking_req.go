package maildto

type TrackPayload struct {
	LogID      uint64
	CampaignID uint64
	ContactID  uint64

	URL string

	// Purpose 限定 token 用途（如 "optin"），与默认追踪 token 隔离，防跨用途重放。
	Purpose string
}

// MailAccountWebhook 是投递商入站回调定位账号所需的账号事实（含解密后的 webhook 密钥）。
type MailAccountWebhook struct {
	ID         uint64
	Provider   string
	WebhookKey string
	FromEmail  string
}
