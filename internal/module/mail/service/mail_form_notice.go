package mailservice

import (
	"context"
	"errors"
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/mailer"
	"net/mail"
	"strconv"
	"strings"
)

// SendFormNoticeOnce 使用既有账号与发送器执行一次；不在这里盲重试未知的外部结果。
func (s *Service) SendFormNoticeOnce(ctx context.Context, in *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
	failed := mailcontract.NoticeOutcome{State: "failed", FailureKind: "configuration"}
	if s == nil || s.renderer == nil || in == nil || strings.TrimSpace(in.Identity) == "" {
		return failed, errors.New("表单通知缺少持久身份")
	}
	if _, err := mail.ParseAddress(in.To); err != nil {
		return mailcontract.NoticeOutcome{State: "blocked", FailureKind: "recipient_invalid"}, nil
	}
	blocked, err := s.isSuppressed(ctx, in.To, SendPurposeTransactional)
	if err != nil {
		return mailcontract.NoticeOutcome{State: "failed", FailureKind: "suppression_unavailable", Retryable: true}, err
	}
	if blocked {
		return mailcontract.NoticeOutcome{State: "suppressed", FailureKind: "suppressed"}, nil
	}
	acc, err := s.defaultAccountFor(ctx, SendPurposeTransactional)
	if err != nil {
		return failed, err
	}
	if acc == nil {
		return failed, nil
	}
	sender, account, err := s.senderFor(ctx, acc.ID)
	if err != nil {
		return failed, err
	}
	subject, err := s.renderer.FormNotice(in.Locale, maildto.FormNoticeView{Input: in, Part: "subject"})
	if err != nil {
		return failed, err
	}
	text, err := s.renderer.FormNotice(in.Locale, maildto.FormNoticeView{Input: in, Part: "text"})
	if err != nil {
		return failed, err
	}
	message := &mailer.Message{To: []mailer.Address{{Email: in.To}}, Subject: strings.TrimSpace(subject), Text: text, Headers: map[string]string{"Message-ID": "<form-" + in.Identity + "@go-wp.invalid>"}}
	if account != nil && account.ReplyTo != nil {
		message.ReplyTo = &mailer.Address{Email: *account.ReplyTo}
	}
	result, err := sender.Send(ctx, message)
	if err == nil {
		out := mailcontract.NoticeOutcome{State: "accepted", ProviderMessageID: message.Headers["Message-ID"]}
		if result != nil && result.MessageID != "" {
			out.ProviderMessageID = result.MessageID
		}
		return out, nil
	}
	out := formNoticeSendOutcome(err)
	out.ProviderMessageID = message.Headers["Message-ID"]
	return out, err
}
func formNoticeSendOutcome(err error) mailcontract.NoticeOutcome {
	// 有SMTP/HTTP拒绝码才能确认没有被接收；裸超时/断线不可靠，必须留作unknown。
	e := mailer.AsError("", err)
	if e != nil {
		if code, parseErr := strconv.Atoi(e.Code); parseErr == nil && code >= 400 && code < 600 {
			return mailcontract.NoticeOutcome{State: "failed", FailureKind: "rejected", Retryable: code < 500}
		}
	}
	return mailcontract.NoticeOutcome{State: "unknown", FailureKind: "delivery_unknown"}
}
