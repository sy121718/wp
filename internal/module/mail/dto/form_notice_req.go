package maildto

// FormNoticeInput 是收件通知的业务事实，正文和主题由邮件模板生成。
type FormNoticeInput struct {
	Identity     string
	To           string
	Locale       string
	SiteName     string
	PagePath     string
	Instance     string
	SubmissionID int64
	Fields       map[string]string
}

// RecoveryMailInput 是持久弃购步骤的一次营销发送，身份由调用方业务步骤/尝试提供。
type RecoveryMailInput struct {
	Identity string
	Request  SendTemplateReq
}
