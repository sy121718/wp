package mailservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	mailcontract "go_wp/internal/module/mail/contract"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/mailer"
	"gorm.io/gorm"
)

// SendRecoveryEmailOnce 复用营销模板、退订、抑制、限速及发送器；持久步骤由cart拥有，禁止另排mail.send跳过临发送前资格。
func (s *Service) SendRecoveryEmailOnce(ctx context.Context, in *mailcontract.RecoveryMailInput) (mailcontract.NoticeOutcome, error) {
	failed := mailcontract.NoticeOutcome{State: "failed", FailureKind: "configuration"}
	if in == nil || s == nil || s.renderer == nil {
		return failed, errors.New("弃购发送输入缺失")
	}
	if _, err := uuid.Parse(in.Identity); err != nil {
		return failed, err
	}
	req := in.Request
	req.Purpose = string(SendPurposeMarketing)
	if strings.TrimSpace(req.To) == "" || strings.TrimSpace(req.TemplateKey) == "" {
		return failed, errors.New("弃购发送缺少邮箱或模板")
	}
	blocked, err := s.isSuppressed(ctx, req.To, SendPurposeMarketing)
	if err != nil {
		return failed, err
	}
	if blocked {
		return mailcontract.NoticeOutcome{State: "suppressed", FailureKind: "suppressed"}, nil
	}
	acc, err := s.defaultAccountFor(ctx, SendPurposeMarketing)
	if err != nil {
		return failed, err
	}
	if acc == nil {
		return failed, errors.New("营销账号未配置")
	}
	if acc.Status != mailmodel.AccountStatusEnabled || acc.Purpose != mailmodel.AccountPurposeMarketing {
		return failed, errors.New("营销账号不可用")
	}
	tpl, err := s.lookupTemplateWithFallback(ctx, req.TemplateKey, req.Locale)
	if err != nil {
		return failed, err
	}
	htmlSrc, textSrc := bodyOf(tpl)
	subject, html, text, _, err := RenderTemplateLenient(messageSubject(req.Subject, tpl.Subject), htmlSrc, textSrc, req.Vars)
	if err != nil {
		return failed, err
	}
	logID, err := s.writeLog(ctx, &req, mailmodel.LogStatusPending, subject, &acc.ID)
	if err != nil {
		return failed, err
	}
	outbound := OutboundInput{Source: SendSourceAutomation, Purpose: SendPurposeMarketing, AccountID: acc.ID, To: req.To, Subject: subject, HTML: html, Text: text, TemplateKey: req.TemplateKey, Locale: req.Locale, ContactID: req.ContactID, Headers: map[string]string{"Message-ID": "<recovery-" + in.Identity + "@go-wp.invalid>"}}
	providerName := ""
	finish := func(out mailcontract.NoticeOutcome, sendErr error) (mailcontract.NoticeOutcome, error) {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		status := mailmodel.LogStatusFailed
		if out.State == "unknown" {
			status = mailmodel.LogStatusUnknown
		}
		if out.State == "accepted" {
			status = mailmodel.LogStatusSent
		} else if out.State == "suppressed" {
			status = mailmodel.LogStatusSuppressed
		}
		fields := map[string]any{"status": status, "provider_msg_id": out.ProviderMessageID, "error_kind": out.FailureKind, "provider": providerName}
		if out.State == "accepted" {
			fields["sent_at"] = time.Now().UTC()
		}
		s.persistAfterSend(finishCtx, logID, "弃购步骤结果", func(tx *gorm.DB) error {
			if sendErr != nil && out.State == "failed" {
				classified := classifyDeliveredOutcome(sendErr)
				if err := s.applySendFailure(finishCtx, tx, logID, 0, req.To, classified.Kind, classified.Message, classified, time.Now().UTC()); err != nil {
					return err
				}
			}
			return s.m.UpdateLogResultTx(finishCtx, tx, logID, fields)
		})
		return out, sendErr
	}
	outbound, err = s.PrepareOutbound(outbound, logID)
	if err != nil {
		return finish(failed, err)
	}
	if wait, err := s.acquireMarketingSlot(ctx, outbound, logID); err != nil {
		return finish(failed, err)
	} else if wait > 0 {
		return finish(mailcontract.NoticeOutcome{State: "failed", FailureKind: "rate_limited", Retryable: true}, nil)
	}
	sender, account, err := s.senderFor(ctx, acc.ID)
	if err != nil {
		return finish(failed, err)
	}
	providerName = sender.Name()
	// 排队期间的退订必须在实际发送前生效，不能沿用启动序列时的资格。
	blocked, err = s.isSuppressed(ctx, req.To, SendPurposeMarketing)
	if err != nil {
		return finish(failed, err)
	}
	if blocked {
		return finish(mailcontract.NoticeOutcome{State: "suppressed", FailureKind: "suppressed"}, nil)
	}
	msg := &mailer.Message{To: []mailer.Address{{Email: req.To}}, Subject: outbound.Subject, HTML: outbound.HTML, Text: outbound.Text, Headers: outbound.Headers}
	if account != nil && account.ReplyTo != nil {
		msg.ReplyTo = &mailer.Address{Email: *account.ReplyTo}
	}
	result, err := sender.Send(ctx, msg)
	out := mailcontract.NoticeOutcome{State: "accepted", ProviderMessageID: outbound.Headers["Message-ID"]}
	if err != nil {
		out = formNoticeSendOutcome(err)
		out.ProviderMessageID = outbound.Headers["Message-ID"]
	} else if result != nil && result.MessageID != "" {
		out.ProviderMessageID = result.MessageID
	}
	return finish(out, err)
}
