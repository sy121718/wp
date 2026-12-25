package mailservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/cache"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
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
	// VariantID 是 A/B 变体（0 表示未启用 A/B）。
	VariantID uint64

	Headers map[string]string
}

// PrepareOutbound 执行营销口径的追踪、退订区块与退订头注入；事务口径原样返回。
func (s *Service) PrepareOutbound(in OutboundInput, logID uint64) (OutboundInput, error) {
	if in.Purpose != SendPurposeMarketing {
		return in, nil
	}
	if s.renderer == nil {
		return in, errors.New("邮件渲染端口未接线")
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
	prefURL, err := s.preferenceURL(payload)
	if err != nil {
		return in, err
	}
	block, err := s.renderer.Unsubscribe(in.Locale, maildto.TemplateUnsubscribeView{
		UnsubscribeURL: unsubURL,
		PreferenceURL:  prefURL,
	})
	if err != nil {
		return in, err
	}
	if strings.TrimSpace(in.HTML) != "" {
		in.HTML = s.insertBeforeBodyEnd(tracked, block)
	}
	if strings.TrimSpace(in.Text) != "" {
		in.Text += "\n\n" + unsubURL + "\n" + prefURL
	}

	headers := make(map[string]string, len(in.Headers)+2)
	for k, v := range in.Headers {
		headers[k] = v
	}
	headers["List-Unsubscribe"] = "<" + unsubURL + ">"
	headers["List-Unsubscribe-Post"] = "List-Unsubscribe=One-Click"
	in.Headers = headers
	return in, nil
}

// acquireMarketingSlot 对营销发送执行限速与风控：返回 >0 的等待时长表示被限速延后。
// 判定需要的账号统计全部走聚合 SQL，不把日志拉进内存；命中熔断时把账号置 paused。
func (s *Service) acquireMarketingSlot(ctx context.Context, in OutboundInput, logID uint64) (time.Duration, error) {
	acc, err := s.m.GetAccount(ctx, in.AccountID)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	wait, err := s.rateAcquire(ctx, in.AccountID, acc.RatePerHour, now)
	if err != nil || wait > 0 {
		return wait, err
	}
	decision, derr := s.checkRiskForAccount(ctx, acc, in, now, logID)
	if derr != nil {
		return 0, derr
	}
	if !decision.Allow {
		// 日志置 failed、活动失败计数与熔断暂停账号是一组一致性写：同一事务内条件迁移，防重投双计。
		var transitioned bool
		if terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			affected, uerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
				"status": mailmodel.LogStatusFailed, "error_kind": decision.Reason,
			})
			if uerr != nil {
				return uerr
			}
			transitioned = affected == 1
			if !transitioned {
				return nil
			}
			if in.CampaignID > 0 {
				if cerr := s.m.IncrCampaignCountsTx(ctx, tx, in.CampaignID, 0, 1); cerr != nil {
					return cerr
				}
			}
			if decision.Reason == RiskReasonBounceBreak {
				return s.m.PauseAccountTx(ctx, tx, acc.ID, decision.Reason, now)
			}
			return nil
		}); terr != nil {
			return 0, terr
		}
		if transitioned && decision.Reason == RiskReasonBounceBreak {
			s.invalidateDefaultAccounts()
		}
		return 0, errRiskBlocked
	}
	return 0, nil
}

// checkRiskForAccount 拉取账号统计事实并调用纯函数 CheckRisk。
func (s *Service) checkRiskForAccount(ctx context.Context, acc *mailmodel.MailAccountEntity, in OutboundInput, now time.Time, logID uint64) (RiskDecision, error) {
	sentToday, err := s.m.CountSentSince(ctx, acc.ID, startOfDay(now))
	if err != nil {
		return RiskDecision{}, err
	}
	sent24h, bounced24h, err := s.m.SentAndBounced24h(ctx, acc.ID, now.Add(-24*time.Hour))
	if err != nil {
		return RiskDecision{}, err
	}
	lastDomain, err := s.m.LastSentAtToDomain(ctx, acc.ID, EmailDomain(in.To))
	if err != nil {
		return RiskDecision{}, err
	}
	sameKey, err := s.m.SentSameKeySince(ctx, acc.ID, in.To, in.Subject, now.Add(-riskDuplicateWindow), logID)
	if err != nil {
		return RiskDecision{}, err
	}
	return CheckRisk(RiskInput{
		SentToday:        int(sentToday),
		Sent24h:          int(sent24h),
		Bounced24h:       int(bounced24h),
		LastSentToDomain: lastDomain,
		To:               in.To,
		Duplicate:        sameKey,
		Now:              now,
		Policy: RiskPolicy{
			DailyLimit:     acc.DailyLimit,
			BounceBreakPct: acc.BounceBreakPct,
			DomainGap:      time.Duration(acc.DomainGapSec) * time.Second,
		},
	}), nil
}

func startOfDay(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location())
}

// errRiskBlocked 表示发送被风控拦截（日志已落 failed）。
var errRiskBlocked = errors.New("发送被发送风控拦截")

// riskDuplicateWindow 是同账号同收件人同主题的去重窗口。
const riskDuplicateWindow = 10 * time.Minute

// unsubscribeURL 签发退订 token 并拼出站点绝对退订地址。
func (s *Service) unsubscribeURL(p maildto.TrackPayload) (string, error) {
	base, err := trackingBaseURL()
	if err != nil {
		return "", err
	}
	p.Purpose = maildto.TrackPurposeUnsubscribe
	token, err := s.SignTrackToken(p)
	if err != nil {
		return "", err
	}
	return base + TrackUnsubscribePath + token, nil
}

// preferenceURL 签发偏好中心 token（用途 pref），与退订 token 分离，不能互相代替。
func (s *Service) preferenceURL(p maildto.TrackPayload) (string, error) {
	if p.ContactID == 0 {
		return "", nil
	}
	base, err := trackingBaseURL()
	if err != nil {
		return "", err
	}
	token, err := s.SignTrackToken(maildto.TrackPayload{
		ContactID: p.ContactID, Purpose: maildto.TrackPurposePreference,
	})
	if err != nil {
		return "", err
	}
	return base + "/_t/p/" + token, nil
}

// defaultAccountFor 按用途取默认账号；没有默认账号时取该用途第一个启用账号。
func (s *Service) invalidateDefaultAccounts() {
	if s.defaultAccCache != nil {
		s.defaultAccCache.Clear()
	}
	if s.accountCache != nil {
		s.accountCache.Clear()
	}
}

func (s *Service) invalidateTemplateCache() {
	if s.templateCache != nil {
		s.templateCache.Clear()
	}
}

func (s *Service) getAccountCached(ctx context.Context, accountID uint64) (*mailmodel.MailAccountEntity, error) {
	if s.accountCache == nil {
		return s.m.GetAccount(ctx, accountID)
	}
	acc, err := s.accountCache.Remember(ctx, accountID, func(loadCtx context.Context) (*mailmodel.MailAccountEntity, error) {
		row, gerr := s.m.GetAccount(loadCtx, accountID)
		if gerr != nil {
			if errors.Is(gerr, gorm.ErrRecordNotFound) {
				return nil, cache.ErrNotFound
			}
			return nil, gerr
		}
		return row, nil
	})
	if errors.Is(err, cache.ErrNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	return acc, err
}

func (s *Service) defaultAccountFor(ctx context.Context, purpose SendPurpose) (*mailmodel.MailAccountEntity, error) {
	loader := func(loadCtx context.Context) (*mailmodel.MailAccountEntity, error) {
		acc, err := s.m.DefaultAccount(loadCtx, string(purpose))
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			list, lerr := s.m.ListAccounts(loadCtx, string(purpose), true)
			if lerr != nil {
				return nil, lerr
			}
			if len(list) == 0 {
				return nil, cache.ErrNotFound
			}
			return list[0], nil
		}
		if acc == nil {
			return nil, cache.ErrNotFound
		}
		return acc, nil
	}
	var (
		acc *mailmodel.MailAccountEntity
		err error
	)
	if s.defaultAccCache == nil {
		acc, err = loader(ctx)
	} else {
		acc, err = s.defaultAccCache.Remember(ctx, purpose, loader)
	}
	if errors.Is(err, cache.ErrNotFound) {
		return nil, nil
	}
	return acc, err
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

// SendSystemNotice 直接向管理员或系统联系人投递事务型短通知（无需预先在库建模板）。
func (s *Service) SendSystemNotice(ctx context.Context, to, subject, text string) error {
	to = strings.TrimSpace(to)
	subject = strings.TrimSpace(subject)
	if s == nil || to == "" || subject == "" {
		return nil
	}
	if suppressed, err := s.isSuppressed(ctx, to, SendPurposeTransactional); err != nil {
		return err
	} else if suppressed {
		return nil
	}
	acc, err := s.defaultAccountFor(ctx, SendPurposeTransactional)
	if err != nil {
		return err
	}
	if acc == nil {
		return mailenums.Err(mailenums.ErrAccountNotFound)
	}
	sender, accRow, err := s.senderFor(ctx, acc.ID)
	if err != nil {
		return err
	}
	msg := &mailer.Message{
		To:      []mailer.Address{{Email: to}},
		Subject: subject,
		Text:    text,
	}
	if accRow != nil && accRow.ReplyTo != nil && strings.TrimSpace(*accRow.ReplyTo) != "" {
		msg.ReplyTo = &mailer.Address{Email: strings.TrimSpace(*accRow.ReplyTo)}
	}
	_, sendErr := sender.Send(ctx, msg)
	return sendErr
}

func mailSendPayloadOf(in OutboundInput, logID uint64) MailSendPayload {
	return MailSendPayload{
		LogID:     logID,
		AccountID: in.AccountID,
		Purpose:   string(in.Purpose),
		To:        in.To,
		Subject:   in.Subject,
		HTML:      in.HTML,
		Text:      in.Text,
		Headers:   in.Headers,
	}
}

// EnqueueOutbound 把已渲染的邮件投递到异步队列。
func (s *Service) enqueueOutbound(in OutboundInput, logID uint64) error {
	return enqueueMailSend(mailSendPayloadOf(in, logID))
}

func (s *Service) enqueueOutboundWithTaskID(in OutboundInput, logID uint64, taskID string) error {
	p := mailSendPayloadOf(in, logID)
	if strings.TrimSpace(taskID) != "" {
		return enqueueMailSendWithOpts(p, queue.WithTaskID(strings.TrimSpace(taskID)))
	}
	return enqueueMailSend(p)
}

// enqueueMailSendAt 把投递任务延迟到 at 再入队（限速延后重投用）。
func enqueueMailSendAt(p MailSendPayload, at time.Time) error {
	if !queue.IsInited() {
		return errors.New("队列未启用，无法延迟投递邮件")
	}
	return mailSendTask.EnqueueAt(at, p)
}

// DeliverSync 执行一次同步发送并落日志；临时错误返回 *temporarySendError 交给上层决定重试。
func (s *Service) DeliverSync(ctx context.Context, in OutboundInput, logID uint64) (DeliveredOutcome, error) {
	sender, acc, err := s.senderFor(ctx, in.AccountID)
	if err != nil {
		outcome := DeliveredOutcome{Kind: string(mailer.KindConfiguration), Message: err.Error()}
		s.persistAfterSend(ctx, logID, "配置错误落库", func(tx *gorm.DB) error {
			affected, uerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
				"status":        mailmodel.LogStatusFailed,
				"error_kind":    outcome.Kind,
				"error_message": outcome.Message,
			})
			if uerr != nil {
				return uerr
			}
			if affected == 1 && in.CampaignID > 0 {
				return s.m.IncrCampaignCountsTx(ctx, tx, in.CampaignID, 0, 1)
			}
			return nil
		})
		return outcome, nil
	}
	msg := &mailer.Message{
		To:      []mailer.Address{{Email: in.To}},
		Subject: in.Subject,
		HTML:    in.HTML,
		Text:    in.Text,
		Headers: in.Headers,
	}
	if acc != nil && acc.ReplyTo != nil && strings.TrimSpace(*acc.ReplyTo) != "" {
		msg.ReplyTo = &mailer.Address{Email: strings.TrimSpace(*acc.ReplyTo)}
	}
	res, sendErr := sender.Send(ctx, msg)
	now := time.Now()
	if sendErr == nil {
		msgID := ""
		if res != nil {
			msgID = res.MessageID
		}
		// 信已发出：落库失败不能返回错误（会触发队列重投、重复发信），改为有限重试并留痕。
		s.persistAfterSend(ctx, logID, "发送成功落库", func(tx *gorm.DB) error {
			return s.applySendSuccess(ctx, tx, logID, in.CampaignID, sender.Name(), msgID, now)
		})
		return DeliveredOutcome{Delivered: true}, nil
	}
	outcome := classifyDeliveredOutcome(sendErr)
	if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.applySendFailure(ctx, tx, logID, in.CampaignID, in.To, outcome.Kind, outcome.Message, outcome, now)
	}); uerr != nil {
		return outcome, uerr
	}
	if outcome.Kind == string(mailer.KindTemporary) {
		// 重试耗尽（已达队列 MaxRetry）后必须落 failed，不能停在 pending。
		exhausted, rerr := s.m.RetryExhausted(ctx, logID, 3)
		if rerr != nil {
			logger.Scene("mail").With("log_id", logID).Error(rerr, "查询发送重试次数失败")
			return outcome, rerr
		}
		if exhausted {
			s.persistAfterSend(ctx, logID, "重试耗尽落库", func(tx *gorm.DB) error {
				affected, uerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
					"status": mailmodel.LogStatusFailed, "error_kind": outcome.Kind, "error_message": outcome.Message,
				})
				if uerr != nil {
					return uerr
				}
				if affected == 1 && in.CampaignID > 0 {
					return s.m.IncrCampaignCountsTx(ctx, tx, in.CampaignID, 0, 1)
				}
				return nil
			})
			return outcome, nil
		}
		return outcome, &temporarySendError{msg: outcome.Message}
	}
	return outcome, nil
}

// persistAfterSend 在事务里写发送结果：失败时短间隔重试 3 次，仍失败则记 error 日志（带 log_id）。
// 供「外部副作用已发生、不能回头重发」的收尾写入使用，不向队列返回错误。
func (s *Service) persistAfterSend(ctx context.Context, logID uint64, what string, fn func(tx *gorm.DB) error) {
	var err error
	for i := 0; i < 3; i++ {
		if err = s.m.Transaction(ctx, fn); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			i = 3
		case <-time.After(time.Duration(i+1) * 200 * time.Millisecond):
		}
	}
	logger.Scene("mail").With("log_id", logID).Error(err, what+"失败，日志可能停留在 pending")
}

// applySendSuccess 写发送成功：仅当日志仍为 pending 时置 sent、记 provider 与消息 ID，并累计活动发送计数。
func (s *Service) applySendSuccess(ctx context.Context, tx *gorm.DB, logID, campaignID uint64, provider, msgID string, at time.Time) error {
	logFields := map[string]any{
		"status":   mailmodel.LogStatusSent,
		"sent_at":  at,
		"provider": provider,
	}
	if strings.TrimSpace(msgID) != "" {
		logFields["provider_msg_id"] = msgID
	}
	affected, uerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, logFields)
	if uerr != nil {
		return uerr
	}
	if affected == 1 && campaignID > 0 {
		return s.m.IncrCampaignCountsTx(ctx, tx, campaignID, 1, 0)
	}
	return nil
}

// applySendFailure 写发送失败：临时错误累计重试次数；永久错误仅在日志仍为 pending 时落 failed 并累计活动失败，
// 其中硬退信才写抑制并置联系人退信，软退信（邮箱满 / 内容拒绝）不归咎收件人。
func (s *Service) applySendFailure(ctx context.Context, tx *gorm.DB, logID, campaignID uint64, to, kind, msg string, outcome DeliveredOutcome, at time.Time) error {
	if !outcome.Permanent {
		affected, uerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
			"error_kind": kind, "error_message": trimText(msg),
		})
		if uerr != nil {
			return uerr
		}
		if affected == 1 {
			return s.m.IncrLogRetryTx(ctx, tx, logID)
		}
		return nil
	}
	affected, uerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
		"status": mailmodel.LogStatusFailed, "error_kind": kind, "error_message": trimText(msg),
	})
	if uerr != nil {
		return uerr
	}
	if affected != 1 {
		return nil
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

// MarkLogEnqueueFailed 在入队失败时条件把 pending 日志固化为 failed，并按实际迁移累计活动失败计数。
func (s *Service) MarkLogEnqueueFailed(ctx context.Context, logID, campaignID uint64, msg string) error {
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		affected, uerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
			"status": mailmodel.LogStatusFailed, "error_kind": "enqueue", "error_message": msg,
		})
		if uerr != nil {
			return uerr
		}
		if affected == 1 && campaignID > 0 {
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
		id, err := s.writeLog(ctx, req, mailmodel.LogStatusSuppressed, "", nil)
		if err != nil {
			return nil, err
		}
		return &maildto.SendResult{LogID: id, To: to, Suppressed: true}, nil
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

	if purpose == SendPurposeMarketing {
		acc, err := s.m.GetAccount(ctx, accountID)
		if err != nil {
			return nil, err
		}
		if acc.Purpose != mailmodel.AccountPurposeMarketing || acc.Status != mailmodel.AccountStatusEnabled {
			return nil, mailenums.Err(mailenums.ErrAccountDisabled)
		}
	}
	tpl, err := s.lookupTemplateWithFallback(ctx, req.TemplateKey, req.Locale)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrTemplateNotFound)
	}

	htmlSrc, textSrc := bodyOf(tpl)
	// 正式发送用宽松渲染：缺变量留空并记日志，不阻断发信（计划书 M6-T2）。
	subject, html, text, missing, rerr := RenderTemplateLenient(messageSubject(req.Subject, tpl.Subject), htmlSrc, textSrc, req.Vars)
	if rerr != nil {
		return nil, rerr
	}
	if len(missing) > 0 {
		logger.Scene("mail").With("template", req.TemplateKey).With("missing", missing).
			Warn("模板渲染缺少变量，已按空值处理")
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
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if uerr := s.m.UpdateLogResult(cleanupCtx, logID, map[string]any{
			"status": mailmodel.LogStatusFailed, "error_kind": "prepare", "error_message": err.Error(),
		}); uerr != nil {
			logger.Scene("mail").With("log_id", logID).With("origin_err", err).Error(uerr, "准备发送失败后回写日志失败")
		}
		return nil, err
	}
	if queue.IsInited() {
		if qerr := s.enqueueOutbound(in, logID); qerr != nil {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if uerr := s.MarkLogEnqueueFailed(cleanupCtx, logID, in.CampaignID, qerr.Error()); uerr != nil {
				logger.Scene("mail").With("log_id", logID).With("origin_err", qerr).Error(uerr, "入队失败后回写日志失败")
			}
			return nil, qerr
		}
		return &maildto.SendResult{LogID: logID, To: to, Queued: true}, nil
	}
	// 营销口径在同步兜底下不绕过限速与风控：事务邮件不受营销限速约束。
	if in.Purpose == SendPurposeMarketing {
		if wait, rerr := s.acquireMarketingSlot(ctx, in, logID); rerr != nil {
			return nil, rerr
		} else if wait > 0 {
			// 无队列时无法延迟重投：明确报错而不静默丢弃，操作者可改用队列或稍后再试。
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if uerr := s.MarkLogEnqueueFailed(cleanupCtx, logID, in.CampaignID, "限速：需要等待 "+wait.String()); uerr != nil {
				logger.Scene("mail").With("log_id", logID).Error(uerr, "限速拒发后回写日志失败")
			}
			return nil, errRateLimited
		}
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

// lookupTemplateWithFallback 按三级回退取模板：指定语言 → 项目默认语言 → 通用（locale 空）。
func (s *Service) lookupTemplateWithFallback(ctx context.Context, key, locale string) (*mailmodel.MailTemplateEntity, error) {
	k := strings.TrimSpace(key)
	l := strings.TrimSpace(locale)
	cacheKey := k + "\x00" + l + "\x00" + i18n.GetDefaultLang()
	loader := func(loadCtx context.Context) (*mailmodel.MailTemplateEntity, error) {
		tried := map[string]bool{}
		for _, loc := range []string{l, i18n.GetDefaultLang(), ""} {
			if tried[loc] {
				continue
			}
			tried[loc] = true
			if tpl, err := s.m.GetTemplate(loadCtx, k, loc); err == nil {
				return tpl, nil
			}
		}
		return nil, cache.ErrNotFound
	}
	var (
		found *mailmodel.MailTemplateEntity
		err   error
	)
	if s.templateCache == nil {
		found, err = loader(ctx)
	} else {
		found, err = s.templateCache.Remember(ctx, cacheKey, loader)
	}
	if errors.Is(err, cache.ErrNotFound) || found == nil {
		return nil, mailenums.Err(mailenums.ErrTemplateNotFound)
	}
	if err != nil {
		return nil, err
	}
	return found, nil
}

// campaignAudienceCondition 取活动对应的编译条件：segment_id 指向的分群条件。
// 没有分群视为「全部已订阅」，与原 target_tags 留空语义一致。
func (s *Service) campaignAudienceCondition(ctx context.Context, c *mailmodel.MailCampaignEntity) (*SegmentCondition, error) {
	if c == nil || c.SegmentID == nil || *c.SegmentID == 0 {
		return &SegmentCondition{}, nil
	}
	seg, err := s.m.GetSegment(ctx, *c.SegmentID)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrSegmentNotFound)
	}
	raw, merr := json.Marshal(seg.ConditionJSON)
	if merr != nil {
		return nil, merr
	}
	return CompileSegmentCondition(raw)
}
