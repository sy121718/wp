package mailcontract

import (
	"context"
	maildto "go_wp/internal/module/mail/dto"
)

type FormNoticeInput = maildto.FormNoticeInput

// NoticeOutcome 区分提供方接收、明确未发送和结果未知；accepted不代表最终送达。
type NoticeOutcome struct {
	State             string
	FailureKind       string
	ProviderMessageID string
	Retryable         bool
}
type FormNoticeSender interface {
	SendFormNoticeOnce(context.Context, *FormNoticeInput) (NoticeOutcome, error)
}

type RecoveryMailInput = maildto.RecoveryMailInput
