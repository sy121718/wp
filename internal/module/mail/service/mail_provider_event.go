package mailservice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/httpclient"
	"go_wp/pkg/mailer/provider"
	"go_wp/pkg/queue"
)

const TaskMailProviderEvent = "mail:provider_event"

// ProviderEventPayload 是入站事件异步落库的队列载荷：只带已解析事实，不带原始验签材料。
type ProviderEventPayload struct {
	AccountID  uint64 `json:"account_id"`
	Provider   string `json:"provider"`
	EventType  string `json:"event_type"`
	Email      string `json:"email"`
	MsgID      string `json:"msg_id"`
	Bounce     string `json:"bounce"`
	Reason     string `json:"reason"`
	RawPayload string `json:"raw_payload"`
}

var providerEventTask = queue.NewTask(TaskMailProviderEvent, queue.WithQueue("default"), queue.WithMaxRetry(3))

// AccountByWebhookToken 按随机不可猜的 webhook_token 定位账号。
func (s *Service) AccountByWebhookToken(ctx context.Context, token string) (*maildto.MailAccountWebhook, error) {
	acc, err := s.m.AccountByWebhookToken(ctx, strings.TrimSpace(token))
	if err != nil {
		return nil, err
	}
	key, cfg := s.decryptConfigSecret(acc)
	var topic string
	if cfg != nil && provider.ValidSNSTopic(cfg.SNSTopicARN, cfg.Region) {
		topic = cfg.SNSTopicARN
	}
	return &maildto.MailAccountWebhook{
		SNSTopicARN: topic, ID: acc.ID, Provider: acc.Provider, WebhookKey: key, FromEmail: acc.FromEmail,
	}, nil
}

// IngestProviderEvent 验签并解析一次回调；验签失败直接报错不落库，成功则入队异步处理。
func (s *Service) IngestProviderEvent(ctx context.Context, account *maildto.MailAccountWebhook, headers *http.Request, body []byte) error {
	if account == nil || account.ID == 0 || headers == nil {
		return errors.New("账号不存在")
	}
	parser, err := s.eventParserFor(account)
	if err != nil {
		return err
	}
	if verr := parser.Verify(headers, body, account.WebhookKey); verr != nil {
		return verr
	}
	// SNS 订阅确认：验签通过后直接 GET SubscribeURL 完成确认，不落业务事件。
	if env, perr := provider.ParseSNSEnvelope(body); perr == nil && account.Provider == "ses" {
		if env.Type == "UnsubscribeConfirmation" {
			return nil
		}
		if subURL, isSub := provider.IsSubscriptionConfirmation(env); isSub {
			return s.confirmSNSSubscription(ctx, subURL)
		}
	}
	events, perr := parser.Parse(body)
	if perr != nil {
		return perr
	}
	if len(events) == 0 {
		return nil
	}
	for _, ev := range events {
		if strings.TrimSpace(ev.Email) == "" || strings.TrimSpace(ev.ProviderMsgID) == "" {
			return errors.New("回调缺少投递身份")
		}
	}
	raw := strings.ToValidUTF8(truncate(string(body), 8000), "")
	for _, ev := range events {
		p := ProviderEventPayload{
			AccountID:  account.ID,
			Provider:   account.Provider,
			EventType:  string(ev.Type),
			Email:      strings.TrimSpace(ev.Email),
			MsgID:      ev.ProviderMsgID,
			Bounce:     string(ev.BounceClass),
			Reason:     ev.Reason,
			RawPayload: raw,
		}
		if queue.IsInited() {
			if qerr := providerEventTask.Enqueue(p); qerr != nil {
				return qerr
			}
			continue
		}
		// 无队列时同步处理：保证单机部署也能落库。
		if herr := s.handleProviderEvent(ctx, p); herr != nil {
			return herr
		}
	}
	return nil
}

// RegisterProviderEventHandler 登记入站事件队列处理器，复用本服务实例。
func (s *Service) RegisterProviderEventHandler() {
	queue.Register(TaskMailProviderEvent, func(ctx context.Context, raw []byte) error {
		var p ProviderEventPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		return s.handleProviderEvent(ctx, p)
	})
}

// handleProviderEvent 幂等落库并驱动日志/联系人状态。
func (s *Service) handleProviderEvent(ctx context.Context, p ProviderEventPayload) error {
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		// 先核对本账号实际投递记录，再允许修改全局联系人、抑制和活动。
		logRow, err := s.m.FirstLogForUpdate(ctx, tx, p.AccountID, p.Provider, p.MsgID, p.Email)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		seen, err := s.m.HasProviderEventTx(ctx, tx, p.AccountID, p.Provider, p.MsgID, p.EventType, p.Email)
		if err != nil || seen {
			return err
		}
		// 供应商原 ID 可能跨账号、跨收件人重复，建立与上面相同作用域的定长唯一键。
		id := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s\x00%s", p.AccountID, p.MsgID, p.EventType, strings.ToLower(p.Email))))
		inserted, err := s.m.InsertProviderEventTx(ctx, tx, &mailmodel.MailProviderEventEntity{
			AccountID:       p.AccountID,
			Provider:        p.Provider,
			ProviderEventID: hex.EncodeToString(id[:]),
			EventType:       p.EventType,
			Email:           p.Email,
			ProviderMsgID:   strPtr(p.MsgID),
			BounceClass:     strPtr(p.Bounce),
			Reason:          strPtr(p.Reason),
			RawPayload:      strPtr(p.RawPayload),
		})
		if err != nil {
			return err
		}
		// 重复推送：唯一约束命中，不重复处理。
		if !inserted {
			return nil
		}
		switch p.EventType {
		case string(provider.EventDelivered):
			return s.applyDeliveredTx(ctx, tx, logRow)
		case string(provider.EventBounce):
			return s.applyBounceTx(ctx, tx, p, logRow)
		case string(provider.EventComplaint):
			return s.applyComplaintTx(ctx, tx, p, logRow)
		}
		return nil
	})
}

func (s *Service) applyDeliveredTx(ctx context.Context, tx *gorm.DB, row *mailmodel.MailLogEntity) error {
	if row.Status != mailmodel.LogStatusSent {
		return nil
	}
	return s.m.UpdateLogResultTx(ctx, tx, row.ID, map[string]any{"status": mailmodel.LogStatusDelivered, "delivered_at": time.Now()})
}

func (s *Service) recordProviderCampaignEventTx(ctx context.Context, tx *gorm.DB, logRow *mailmodel.MailLogEntity, email, eventType string) error {
	if logRow == nil || logRow.CampaignID == nil || *logRow.CampaignID == 0 {
		return nil
	}
	var contactID uint64
	if logRow.ContactID != nil && *logRow.ContactID > 0 {
		contactID = *logRow.ContactID
	} else if c, err := s.m.GetContactByEmailTx(ctx, tx, email); err == nil && c != nil {
		contactID = c.ID
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if contactID == 0 {
		return nil
	}
	return s.m.CreateEventTx(ctx, tx, &mailmodel.MailCampaignEventEntity{
		CampaignID: *logRow.CampaignID,
		ContactID:  contactID,
		EventType:  eventType,
		IsBot:      false,
	})
}

func (s *Service) applyBounceTx(ctx context.Context, tx *gorm.DB, p ProviderEventPayload, logRow *mailmodel.MailLogEntity) error {
	now := time.Now()
	cls := p.Bounce
	if logRow != nil {
		if uerr := s.m.UpdateLogResultTx(ctx, tx, logRow.ID, map[string]any{
			"status": mailmodel.LogStatusFailed, "error_kind": "bounce", "error_message": trimText(p.Reason),
		}); uerr != nil {
			return uerr
		}
		if logRow.CampaignID != nil {
			if cerr := s.m.IncrCampaignCountsTx(ctx, tx, *logRow.CampaignID, 0, 1); cerr != nil {
				return cerr
			}
		}
		if eerr := s.recordProviderCampaignEventTx(ctx, tx, logRow, p.Email, mailmodel.EventTypeBounce); eerr != nil {
			return eerr
		}
	}
	switch provider.BounceClass(cls) {
	case provider.BounceHard:
		if aerr := s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
			Email: p.Email, Reason: mailmodel.SuppressionReasonHardBounce, Source: strPtr("webhook"),
		}); aerr != nil {
			return aerr
		}
		return s.m.UpdateContactStatusByEmailTx(ctx, tx, p.Email, mailmodel.ContactStatusBounced, now)
	case provider.BounceSoftIgnore:
		// 邮箱满/内容拒绝不归咎收件人：只记事件，不改联系人。
		return nil
	default:
		// SoftCount：累计软退信，7 天内 ≥3 次转 bounced 并写抑制。
		return s.m.BumpSoftBounceTx(ctx, tx, p.Email, now)
	}
}

func (s *Service) applyComplaintTx(ctx context.Context, tx *gorm.DB, p ProviderEventPayload, logRow *mailmodel.MailLogEntity) error {
	now := time.Now()
	if eerr := s.recordProviderCampaignEventTx(ctx, tx, logRow, p.Email, mailmodel.EventTypeComplaint); eerr != nil {
		return eerr
	}
	if aerr := s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
		Email: p.Email, Reason: mailmodel.SuppressionReasonComplaint, Source: strPtr("webhook"),
	}); aerr != nil {
		return aerr
	}
	if uerr := s.m.UpdateContactStatusByEmailTx(ctx, tx, p.Email, mailmodel.ContactStatusComplained, now); uerr != nil {
		return uerr
	}
	// 停止该联系人正在运行的自动化流程（投诉即退出）。
	contact, cerr := s.m.GetContactByEmailTx(ctx, tx, p.Email)
	if cerr != nil && !errors.Is(cerr, gorm.ErrRecordNotFound) {
		return cerr
	}
	if contact != nil {
		if serr := s.m.StopRunsOfContactTx(ctx, tx, contact.ID, now); serr != nil {
			return serr
		}
	}
	return nil
}

// eventParserFor 按账号用途返回对应投递商的回调解析器。
func (s *Service) eventParserFor(account *maildto.MailAccountWebhook) (provider.EventParser, error) {
	switch strings.ToLower(strings.TrimSpace(account.Provider)) {
	case "ses":
		return &sesEventParser{topic: account.SNSTopicARN, verifier: provider.NewSNSVerifier()}, nil
	case "", "smtp":
		return &smtpEventParser{}, nil
	}
	return nil, errors.New("该发信账号不支持入站回调")
}

// sesEventParser 适配投递商包里的 SES 验签与解析（不需要发送配置）。
// SNS 原生回调与账号 HMAC 直投独立验证，SNS 失败不能降级到直投。
type sesEventParser struct {
	topic    string
	verifier *provider.SNSVerifier
}

func (p sesEventParser) Verify(r *http.Request, body []byte, secret string) error {
	env, err := provider.ParseSNSEnvelope(body)
	if err != nil {
		return err
	}
	if env.Signature != "" || env.TopicArn != "" || env.SignatureVersion != "" || env.SigningCertURL != "" || env.SubscribeURL != "" || env.Token != "" || env.Type != "" && env.Type != "Notification" {
		return p.verifier.VerifySNS(env, p.topic)
	}
	return provider.VerifyHMAC(r, body, secret)
}
func (sesEventParser) Parse(body []byte) ([]provider.Event, error) {
	return provider.ParseSESEvents(body)
}

// smtpEventParser 是 SMTP 的占位解析器：仅校验 webhook 密钥的 HMAC，解析不产出事件。
// SMTP 没有厂商回调；保留它是为了纯 SMTP 部署也能收到外部巡检探针并返回明确 401/200。
type smtpEventParser struct{}

func (smtpEventParser) Verify(r *http.Request, body []byte, secret string) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("webhook 密钥未配置")
	}
	return provider.VerifyHMAC(r, body, secret)
}
func (smtpEventParser) Parse(body []byte) ([]provider.Event, error) { return nil, nil }

// NewWebhookToken 生成随机不可猜的 webhook token（32 字节 hex）。
func NewWebhookToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func truncate(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n]
}

// confirmSNSSubscription 完成 SNS 订阅确认：GET SubscribeURL。
// 只允许 https 且主机为 amazonaws.com（防 SSRF），限 3 秒。
func (s *Service) confirmSNSSubscription(ctx context.Context, subscribeURL string) error {
	// 复用与证书同一套严格主机校验：只允许 sns.<region>.amazonaws.com(.cn)，拒绝 S3 桶等伪造主机。
	if err := provider.VerifySNSHost(subscribeURL); err != nil {
		return errors.New("SNS 订阅确认地址不被信任")
	}
	u, err := url.Parse(strings.TrimSpace(subscribeURL))
	if err != nil {
		return errors.New("SNS 订阅确认地址不合法")
	}
	client := s.webhookClient
	if client == nil {
		client = &http.Client{
			Timeout:   3 * time.Second,
			Transport: httpclient.NewSafeTransport(false, 3*time.Second),
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if rerr != nil {
		return rerr
	}
	resp, derr := client.Do(req)
	if derr != nil {
		return derr
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errors.New("SNS 订阅确认失败")
	}
	return nil
}
