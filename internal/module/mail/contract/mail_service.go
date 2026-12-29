package mailcontract

import (
	"context"

	maildto "go_wp/internal/module/mail/dto"
)

type MailService interface {
	SendRecoveryEmailOnce(context.Context, *RecoveryMailInput) (NoticeOutcome, error)
	ListTemplates(ctx context.Context, key string) ([]*maildto.TemplateItem, error)
	SendTemplate(ctx context.Context, req *maildto.SendTemplateReq) (*maildto.SendResult, error)
}

type SendInput struct {
	TemplateKey string

	Locale string

	To string

	Vars map[string]any
}

type SendOutcome struct {
	Queued bool

	Suppressed bool
}

// SendTemplateReq 是单封模板邮件发送的请求（透传 maildto）。
type SendTemplateReq = maildto.SendTemplateReq
