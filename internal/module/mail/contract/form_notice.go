package mailcontract

import (
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/mailer"
)

type FormNoticeInput = maildto.FormNoticeInput

type NoticeOutcome = mailer.NoticeOutcome

type RecoveryMailInput = maildto.RecoveryMailInput
