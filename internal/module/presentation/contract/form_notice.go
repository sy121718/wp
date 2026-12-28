package presentationcontract

import (
	"context"

	"go_wp/pkg/mailer"
)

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

type NoticeOutcome = mailer.NoticeOutcome

type FormNoticeSender interface {
	SendFormNoticeOnce(context.Context, *FormNoticeInput) (NoticeOutcome, error)
}
