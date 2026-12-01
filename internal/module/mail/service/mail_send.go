package mailservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/internal/templates"
	"go_wp/pkg/mailer"
	"go_wp/pkg/queue"
)

// SendSource 是出站邮件的业务来源。三种来源共用同一条发送出口，
// 用途（营销 / 事务）由调用方显式给，不靠来源猜测。
type SendSource string

const (
	SendSourceCampaign      SendSource = "campaign"
	SendSourceAutomation    SendSource = "automation"
	SendSourceTransactional SendSource = "transactional"
)

// SendPurpose 是邮件业务用途：营销口径注入追踪与退订，事务口径不注入。
type SendPurpose string

const (
	SendPurposeMarketing     SendPurpose = mailmodel.AccountPurposeMarketing
	SendPurposeTransactional SendPurpose = mailmodel.AccountPurposeTransactional
)

// OutboundInput 是统一发送出口的输入。
type OutboundInput struct {
	Source  SendSource
	Purpose SendPurpose

	// AccountID 为 0 时由出口按用途回退对应默认账号。
	AccountID uint64

	To          string
	Subject     string
	HTML        string
	Text        string
	TemplateKey string

	// Locale 是退订区块取词用的语言标识，空值回退 zh-CN。
	Locale string

	// CampaignID / ContactID 落日志与追踪 token；可为 0。
	CampaignID uint64
	ContactID  uint64

	Headers map[string]string
}

// PrepareOutbound 执行营销口径的追踪、退订区块与退订头注入；事务口径原样返回。
func (s *Service) PrepareOutbound(in OutboundInput, logID uint64) (OutboundInput, error) {
	if in.Purpose != SendPurposeMarketing || strings.TrimSpace(in.HTML) == "" {
		return in, nil
	}
	payload := maildto.TrackPayload{
		LogID:      logID,
		CampaignID: in.CampaignID,
		ContactID:  in.ContactID,
	}
	tracked, err := s.InjectTracking(in.HTML, payload)
	if err != nil {
		return in, err
	}
	unsubURL, err := s.unsubscribeURL(payload)
	if err != nil {
		return in, err
	}
	block, err := templates.RenderFragmentForLang("mail_template_unsubscribe", in.Locale, maildto.TemplateUnsubscribeView{
		UnsubscribeURL: unsubURL,
	})
	if err != nil {
		return in, err
	}
	in.HTML = insertBeforeBodyEnd(tracked, block)

	headers := make(map[string]string, len(in.Headers)+2)
	for k, v := range in.Headers {
		headers[k] = v
	}
	headers["List-Unsubscribe"] = "<" + unsubURL + ">"
	headers["List-Unsubscribe-Post"] = "List-Unsubscribe=One-Click"
	in.Headers = headers
	return in, nil
}

// unsubscribeURL 签发退订 token 并拼出站点绝对退订地址。
func (s *Service) unsubscribeURL(p maildto.TrackPayload) (string, error) {
	base, err := trackingBaseURL()
	if err != nil {
		return "", err
	}
	token, err := s.SignTrackToken(p)
	if err != nil {
		return "", err
	}
	return base + TrackUnsubscribePath + token, nil
}

// defaultAccountFor 按用途取默认账号；没有默认账号时取该用途第一个启用账号。
func (s *Service) defaultAccountFor(ctx context.Context, purpose SendPurpose) (*mailmodel.MailAccountEntity, error) {
	acc, err := s.m.DefaultAccount(ctx, string(purpose))
	if err == nil {
		return acc, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}
	list, lerr := s.m.ListAccounts(ctx, string(purpose), true)
	if lerr != nil {
		return nil, lerr
	}
	if len(list) == 0 {
		return nil, nil
	}
	return list[0], nil
}

func suppressReasonsForPurpose(purpose SendPurpose) []string {
	if purpose == SendPurposeTransactional {
		return []string{mailmodel.SuppressionReasonHardBounce, mailmodel.SuppressionReasonComplaint}
	}
	return nil
}

// isSuppressed 按用途判断地址是否命中抑制名单：
// 营销拦全部原因；事务只拦硬退信与投诉，放行退订。
func (s *Service) isSuppressed(ctx context.Context, email string, purpose SendPurpose) (bool, error) {
	if strings.TrimSpace(email) == "" {
		return false, nil
	}
	blocked, err := s.m.SuppressedEmailsByPurpose(ctx, []string{email}, suppressReasonsForPurpose(purpose))
	if err != nil {
		return false, err
	}
	return blocked[strings.ToLower(strings.TrimSpace(email))], nil
}

// EnqueueOutbound 把已渲染的邮件投递到异步队列。
func (s *Service) enqueueOutbound(in OutboundInput, logID uint64) error {
	return enqueueMailSend(MailSendPayload{
		LogID:     logID,
		AccountID: in.AccountID,
		To:        in.To,
		Subject:   in.Subject,
		HTML:      in.HTML,
		Text:      in.Text,
		Headers:   in.Headers,
	})
}

// DeliverSync 执行一次同步发送并落日志；临时错误返回 *temporarySendError 交给上层决定重试。
func (s *Service) DeliverSync(ctx context.Context, in OutboundInput, logID uint64) (DeliveredOutcome, error) {
	sender, _, err := s.senderFor(ctx, in.AccountID)
	if err != nil {
		outcome := DeliveredOutcome{Kind: string(mailer.KindConfiguration), Message: err.Error()}
		_ = s.m.UpdateLogResult(ctx, logID, map[string]any{
			"status":        mailmodel.LogStatusFailed,
			"error_kind":    outcome.Kind,
			"error_message": outcome.Message,
		})
		return outcome, nil
	}
	_, sendErr := sender.Send(ctx, &mailer.Message{
		To:      []mailer.Address{{Email: in.To}},
		Subject: in.Subject,
		HTML:    in.HTML,
		Text:    in.Text,
		Headers: in.Headers,
	})
	now := time.Now()
	if sendErr == nil {
		_ = s.applySendSuccess(ctx, nil, logID, in.CampaignID, sender.Name(), now)
		return DeliveredOutcome{Delivered: true}, nil
	}
	outcome := classifyDeliveredOutcome(sendErr)
	if uerr := s.applySendFailure(ctx, nil, logID, in.CampaignID, in.To, outcome.Kind, outcome.Message, outcome, now); uerr != nil {
		return outcome, uerr
	}
	if outcome.Kind == string(mailer.KindTemporary) {
		return outcome, &temporarySendError{msg: outcome.Message}
	}
	return outcome, nil
}

// applySendSuccess 写发送成功：日志置 sent、记 provider 与消息 ID，并累计活动发送计数。
func (s *Service) applySendSuccess(ctx context.Context, tx *gorm.DB, logID, campaignID uint64, provider string, at time.Time) error {
	logFields := map[string]any{
		"status":   mailmodel.LogStatusSent,
		"sent_at":  at,
		"provider": provider,
	}
	if uerr := s.m.UpdateLogResultTx(ctx, tx, logID, logFields); uerr != nil {
		return uerr
	}
	if campaignID > 0 {
		return s.m.IncrCampaignCountsTx(ctx, tx, campaignID, 1, 0)
	}
	return nil
}

// applySendFailure 写发送失败：临时错误累计重试次数；永久错误落 failed 并累计活动失败，
// 其中硬退信才写抑制并置联系人退信，软退信（邮箱满 / 内容拒绝）不归咎收件人。
func (s *Service) applySendFailure(ctx context.Context, tx *gorm.DB, logID, campaignID uint64, to, kind, msg string, outcome DeliveredOutcome, at time.Time) error {
	if !outcome.Permanent {
		if rerr := s.m.IncrLogRetryTx(ctx, tx, logID); rerr != nil {
			return rerr
		}
		return s.m.UpdateLogResultTx(ctx, tx, logID, map[string]any{
			"error_kind": kind, "error_message": trimText(msg),
		})
	}
	if uerr := s.m.UpdateLogResultTx(ctx, tx, logID, map[string]any{
		"status": mailmodel.LogStatusFailed, "error_kind": kind, "error_message": trimText(msg),
	}); uerr != nil {
		return uerr
	}
	if campaignID > 0 {
		if cerr := s.m.IncrCampaignCountsTx(ctx, tx, campaignID, 0, 1); cerr != nil {
			return cerr
		}
	}
	if !outcome.IsHardBounce() {
		return nil
	}
	if aerr := s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
		Email: to, Reason: mailmodel.SuppressionReasonHardBounce, Source: strPtr("smtp"),
	}); aerr != nil {
		return aerr
	}
	return s.m.UpdateContactStatusByEmailTx(ctx, tx, to, mailmodel.ContactStatusBounced, at)
}

// MarkLogEnqueueFailed 在入队失败时把日志固化为 failed，并累计活动失败计数。
func (s *Service) MarkLogEnqueueFailed(ctx context.Context, logID, campaignID uint64, msg string) error {
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpdateLogResultTx(ctx, tx, logID, map[string]any{
			"status": mailmodel.LogStatusFailed, "error_kind": "enqueue", "error_message": msg,
		}); uerr != nil {
			return uerr
		}
		if campaignID > 0 {
			return s.m.IncrCampaignCountsTx(ctx, tx, campaignID, 0, 1)
		}
		return nil
	})
}

// SendTemplate 是事务邮件与自动化节点的统一入口；营销活动走 DispatchCampaign。
// 队列初始化时异步入队；未初始化时保留同步兜底，保证注册验证/重置密码可用。
func (s *Service) SendTemplate(ctx context.Context, req *maildto.SendTemplateReq) (res *maildto.SendResult, err error) {
	if req == nil || strings.TrimSpace(req.To) == "" || strings.TrimSpace(req.TemplateKey) == "" {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	to := strings.TrimSpace(req.To)

	purpose := SendPurposeTransactional
	if req.Purpose == string(SendPurposeMarketing) {
		purpose = SendPurposeMarketing
	}

	suppressed, err := s.isSuppressed(ctx, to, purpose)
	if err != nil {
		return nil, err
	}
	if suppressed {
		_, _ = s.writeLog(ctx, req, mailmodel.LogStatusSuppressed, "", nil)
		return &maildto.SendResult{To: to, Suppressed: true}, nil
	}

	tpl, err := s.m.GetTemplate(ctx, req.TemplateKey, req.Locale)
	if err != nil && strings.TrimSpace(req.Locale) != "" {
		tpl, err = s.m.GetTemplate(ctx, req.TemplateKey, "")
	}
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrTemplateNotFound)
	}

	htmlSrc, textSrc := bodyOf(tpl)
	subject, html, text, rerr := RenderTemplate(tpl.Subject, htmlSrc, textSrc, req.Vars)
	if rerr != nil {
		return nil, rerr
	}

	accountID := req.AccountID
	if accountID == 0 {
		acc, aerr := s.defaultAccountFor(ctx, purpose)
		if aerr != nil {
			return nil, aerr
		}
		if acc == nil {
			return nil, mailenums.Err(mailenums.ErrAccountNotFound)
		}
		accountID = acc.ID
	}

	in := OutboundInput{
		Source:      sendSourceOfPurpose(purpose),
		Purpose:     purpose,
		AccountID:   accountID,
		To:          to,
		Subject:     subject,
		HTML:        html,
		Text:        text,
		TemplateKey: strings.TrimSpace(req.TemplateKey),
		Locale:      strings.TrimSpace(req.Locale),
		CampaignID:  req.CampaignID,
		ContactID:   req.ContactID,
	}
	logID, err := s.writeLog(ctx, req, mailmodel.LogStatusPending, subject, &accountID)
	if err != nil {
		return nil, err
	}
	in, err = s.PrepareOutbound(in, logID)
	if err != nil {
		_ = s.m.UpdateLogResult(ctx, logID, map[string]any{
			"status": mailmodel.LogStatusFailed, "error_kind": "prepare", "error_message": err.Error(),
		})
		return nil, err
	}
	if queue.IsInited() {
		if qerr := s.enqueueOutbound(in, logID); qerr != nil {
			_ = s.MarkLogEnqueueFailed(ctx, logID, in.CampaignID, qerr.Error())
			return nil, qerr
		}
		return &maildto.SendResult{LogID: logID, To: to, Queued: true}, nil
	}
	outcome, derr := s.DeliverSync(ctx, in, logID)
	// 同步兜底约定：日志已落，临时失败（连接超时等）不向调用方当业务失败抛出；
	// 只有取号/装配类错误（未配置账号、密钥不可用等）才返回错误，避免注册验证静默丢失。
	if derr != nil && !errors.As(derr, new(*temporarySendError)) {
		return nil, derr
	}
	if outcome.Kind == string(mailer.KindConfiguration) {
		return nil, errors.New(outcome.Message)
	}
	return &maildto.SendResult{LogID: logID, To: to, Queued: false}, nil
}

func sendSourceOfPurpose(purpose SendPurpose) SendSource {
	if purpose == SendPurposeMarketing {
		return SendSourceCampaign
	}
	return SendSourceTransactional
}
