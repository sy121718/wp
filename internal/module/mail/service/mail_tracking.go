package mailservice

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	json "go_wp/pkg/jsonx"
	stdhtml "html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/seo"
)

const (
	TrackOpenPath        = "/_t/o/"
	TrackClickPath       = "/_t/c/"
	TrackUnsubscribePath = "/_t/u/"
)

const trackTokenMaxAge = 180 * 24 * time.Hour

func (s *Service) SignTrackToken(p maildto.TrackPayload) (string, error) {
	return s.SignTrackTokenWithTTL(p, trackTokenMaxAge)
}

// SignTrackTokenWithTTL 签发指定有效期的 token（double opt-in 确认用 24h）。
func (s *Service) SignTrackTokenWithTTL(p maildto.TrackPayload, ttl time.Duration) (string, error) {
	if strings.TrimSpace(s.cipherSecret) == "" {
		return "", errors.New("未配置加密密钥，无法签发追踪 token")
	}
	if ttl <= 0 {
		ttl = trackTokenMaxAge
	}
	parts := []string{
		strconv.FormatUint(p.LogID, 10),
		strconv.FormatUint(p.CampaignID, 10),
		strconv.FormatUint(p.ContactID, 10),
		strconv.FormatInt(time.Now().Add(ttl).Unix(), 10),
	}
	if purpose := strings.TrimSpace(p.Purpose); purpose != "" {
		// purpose 参与签名（以段形式附加），用 URL 无关字符避免与 URL 段冲突。
		parts = append(parts, "p="+purpose)
	}
	payload := strings.Join(parts, ":")
	if p.URL != "" {
		payload += ":" + p.URL
	}
	b64 := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return b64 + "." + s.trackSignature(b64), nil
}

func (s *Service) ParseTrackToken(token string) (p maildto.TrackPayload, err error) {
	if strings.TrimSpace(s.cipherSecret) == "" {
		return p, errors.New("未配置加密密钥，无法校验追踪 token")
	}
	dot := strings.LastIndex(token, ".")
	if dot <= 0 {
		return p, errors.New("追踪 token 格式不正确")
	}
	b64, sig := token[:dot], token[dot+1:]
	if !hmac.Equal([]byte(sig), []byte(s.trackSignature(b64))) {
		return p, errors.New("追踪 token 签名校验失败")
	}
	raw, derr := base64.RawURLEncoding.DecodeString(b64)
	if derr != nil {
		return p, errors.New("追踪 token 解码失败")
	}
	// 载荷段：log:campaign:contact:exp[:p=用途][:URL]。URL 自身含冒号，只按前 5 段切，剩余全算 URL。
	segs := strings.SplitN(string(raw), ":", 5)
	if len(segs) < 4 {
		return p, errors.New("追踪 token 载荷不完整")
	}
	p.LogID, _ = strconv.ParseUint(segs[0], 10, 64)
	p.CampaignID, _ = strconv.ParseUint(segs[1], 10, 64)
	p.ContactID, _ = strconv.ParseUint(segs[2], 10, 64)
	exp, _ := strconv.ParseInt(segs[3], 10, 64)
	if exp > 0 && time.Now().Unix() > exp {
		return p, errors.New("追踪链接已过期")
	}
	if len(segs) >= 5 {
		rest := segs[4]
		if strings.HasPrefix(rest, "p=") {
			// 用途段后紧跟 URL（如果有）：按首个 ":" 切开。
			if i := strings.Index(rest, ":"); i >= 0 {
				p.Purpose = strings.TrimPrefix(rest[:i], "p=")
				p.URL = rest[i+1:]
			} else {
				p.Purpose = strings.TrimPrefix(rest, "p=")
			}
		} else {
			p.URL = rest
		}
	}
	return p, nil
}

func (s *Service) trackSignature(b64 string) string {
	mac := hmac.New(sha256.New, []byte(s.cipherSecret))
	mac.Write([]byte(b64))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))[:22]
}

// assertTrackPurpose 校验 token 载荷的用途；不匹配按无效链接处理。
func assertTrackPurpose(p maildto.TrackPayload, want string) error {
	if strings.TrimSpace(p.Purpose) != want {
		return errors.New("追踪 token 用途不正确")
	}
	return nil
}

// InjectTracking 把正文中的可追踪外链改写为绝对点击地址，并在 </body> 前插入打开像素。
// 输出地址以 pkg/seo.SiteBaseURL() 为基址；基址缺失时返回明确错误，而不是输出相对路径。
func (s *Service) InjectTracking(html string, p maildto.TrackPayload) (string, error) {
	if strings.TrimSpace(html) == "" {
		return html, nil
	}
	if s.renderer == nil {
		return "", errors.New("邮件渲染端口未接线")
	}
	base, err := trackingBaseURL()
	if err != nil {
		return "", err
	}
	out, err := s.rewriteLinks(html, p, base)
	if err != nil {
		return "", err
	}

	open, oerr := s.SignTrackToken(maildto.TrackPayload{
		LogID: p.LogID, CampaignID: p.CampaignID, ContactID: p.ContactID, Purpose: maildto.TrackPurposeOpen,
	})
	if oerr != nil {
		return "", oerr
	}
	pixel, err := s.renderer.TrackingPixel(base + TrackOpenPath + open + ".gif")
	if err != nil {
		return "", err
	}
	return s.insertBeforeBodyEnd(out, pixel), nil
}

// trackingBaseURL 读取进程级站点基址；缺失时给出可定位的业务错误。
func trackingBaseURL() (string, error) {
	base := seo.SiteBaseURL()
	if base == "" {
		return "", mailenums.Err(mailenums.ErrNoSiteBaseURL)
	}
	return base, nil
}

// insertBeforeBodyEnd 在大小写不敏感的 </body> 前插入片段；没有 </body> 时追加末尾。
func (s *Service) insertBeforeBodyEnd(html, snippet string) string {
	if s.renderer == nil {
		return html + snippet
	}
	if idx := s.renderer.BodyEndIndex(html); idx >= 0 {
		return html[:idx] + snippet + html[idx:]
	}
	return html + snippet
}

// hrefAttrRe 匹配 href 属性：双引号、单引号、无引号均支持，大小写不敏感。
// 只用于定位属性，不解析整篇 HTML。
var hrefAttrRe = regexp.MustCompile(`(?i)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>"']+))`)

func (s *Service) rewriteLinks(html string, p maildto.TrackPayload, base string) (string, error) {
	var b strings.Builder
	last := 0
	for _, m := range hrefAttrRe.FindAllStringSubmatchIndex(html, -1) {
		// m[0]:m[1] 是整个属性，m[2]:m[3] / m[4]:m[5] / m[6]:m[7] 是三种引号形式的值。
		var raw string
		switch {
		case m[2] >= 0:
			raw = html[m[2]:m[3]]
		case m[4] >= 0:
			raw = html[m[4]:m[5]]
		case m[6] >= 0:
			raw = html[m[6]:m[7]]
		}
		raw = stdhtml.UnescapeString(raw)
		if !shouldTrackLink(raw) {
			continue
		}
		token, err := s.SignTrackToken(maildto.TrackPayload{
			LogID: p.LogID, CampaignID: p.CampaignID, ContactID: p.ContactID,
			Purpose: maildto.TrackPurposeClick, URL: raw,
		})
		if err != nil {
			return "", err
		}
		b.WriteString(html[last:m[0]])
		switch {
		case m[2] >= 0:
			b.WriteString(`href="` + base + TrackClickPath + token + `"`)
		case m[4] >= 0:
			b.WriteString(`href='` + base + TrackClickPath + token + `'`)
		default:
			b.WriteString(`href=` + base + TrackClickPath + token)
		}
		last = m[1]
	}
	b.WriteString(html[last:])
	return b.String(), nil
}

// shouldTrackLink 判断一条 href 是否值得改写：
// 只追踪 http/https 外链；跳过非网页协议、锚点、模板占位，
// 以及已经指向本站追踪端点的相对或绝对地址（防止退订链接被改写为点击追踪）。
func shouldTrackLink(href string) bool {
	h := strings.TrimSpace(href)
	if h == "" || strings.HasPrefix(h, "#") || strings.Contains(h, "{") {
		return false
	}
	low := strings.ToLower(h)
	for _, skip := range []string{"mailto:", "tel:", "sms:", "cid:"} {
		if strings.HasPrefix(low, skip) {
			return false
		}
	}
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		return false
	}
	if isTrackingPath(low) {
		return false
	}
	if u, err := url.Parse(low); err == nil && isTrackingPath(u.Path) {
		return false
	}
	return true
}

func isTrackingPath(p string) bool {
	return strings.HasPrefix(p, TrackClickPath) ||
		strings.HasPrefix(p, TrackOpenPath) ||
		strings.HasPrefix(p, TrackUnsubscribePath)
}

// RecordOpenEvent 记一次打开事件（像素打点）；事件类型归服务，控制器只说语义。
func (s *Service) RecordOpenEvent(ctx context.Context, p maildto.TrackPayload, ip, ua string) {
	s.RecordTrackEvent(ctx, p, mailmodel.EventTypeOpen, ip, ua)
}

// RecordClickEvent 记一次点击事件。
func (s *Service) RecordClickEvent(ctx context.Context, p maildto.TrackPayload, ip, ua string) {
	s.RecordTrackEvent(ctx, p, mailmodel.EventTypeClick, ip, ua)
}

func (s *Service) RecordTrackEvent(_ context.Context, p maildto.TrackPayload, eventType, ip, ua string) {
	if !queue.IsInited() {
		return
	}
	if err := trackTask.Enqueue(TrackEventPayload{
		CampaignID: p.CampaignID, ContactID: p.ContactID, LogID: p.LogID,
		EventType: eventType, URL: p.URL, IP: ip, UserAgent: ua,
	}); err != nil {
		logger.Scene("mail").
			With("campaign_id", p.CampaignID).
			With("contact_id", p.ContactID).
			With("log_id", p.LogID).
			With("event_type", eventType).
			With("err", err).
			Warn("追踪事件入队失败")
	}
}

func (s *Service) UnsubscribeByToken(ctx context.Context, token, ip, ua string) (email string, err error) {
	p, err := s.ParseTrackToken(token)
	if err != nil {
		return "", err
	}
	if err := assertTrackPurpose(p, maildto.TrackPurposeUnsubscribe); err != nil {
		return "", err
	}
	var contact *mailmodel.MailContactEntity
	if p.ContactID > 0 {
		contact, err = s.m.GetContact(ctx, p.ContactID)
		if err != nil {
			return "", errors.New("联系人不存在")
		}
	}
	now := time.Now()
	if contact == nil {
		var recipient string
		if p.LogID > 0 {
			if logRow, lerr := s.m.GetLog(ctx, p.LogID); lerr == nil && logRow != nil {
				recipient = strings.TrimSpace(logRow.ToEmail)
			}
		}
		if recipient == "" {
			return "", errors.New("退订链接缺少联系人信息")
		}
		var unsubContactID uint64
		if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			if aerr := s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
				Email: recipient, Reason: mailmodel.SuppressionReasonUnsubscribe, Source: strPtr("email"),
			}); aerr != nil {
				return aerr
			}
			if uerr := s.m.UpdateContactStatusByEmailTx(ctx, tx, recipient, mailmodel.ContactStatusUnsubscribed, now); uerr != nil {
				return uerr
			}
			if ct, cerr := s.m.GetContactByEmailTx(ctx, tx, recipient); cerr == nil && ct != nil {
				unsubContactID = ct.ID
				return s.m.UpdateListMembersStatusByContactTx(ctx, tx, ct.ID, mailmodel.ListMemberStatusUnsubscribed, now)
			} else if cerr != nil && !errors.Is(cerr, gorm.ErrRecordNotFound) {
				return cerr
			}
			return nil
		}); uerr != nil {
			return "", uerr
		}
		if unsubContactID > 0 {
			p.ContactID = unsubContactID
		}
		s.RecordTrackEvent(ctx, p, mailmodel.EventTypeUnsubscribe, ip, ua)
		if unsubContactID > 0 {
			s.OnContactUnsubscribed(ctx, unsubContactID)
		}
		return recipient, nil
	}

	if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpdateContactFieldsTx(ctx, tx, contact.ID, map[string]any{
			"status": mailmodel.ContactStatusUnsubscribed, "update_time": now,
		}); uerr != nil {
			return uerr
		}
		if err := s.m.UpdateListMembersStatusByContactTx(ctx, tx, contact.ID, mailmodel.ListMemberStatusUnsubscribed, now); err != nil {
			return err
		}
		return s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
			Email: contact.Email, Reason: mailmodel.SuppressionReasonUnsubscribe, Source: strPtr("email"),
		})
	}); uerr != nil {
		return "", uerr
	}

	s.RecordTrackEvent(ctx, p, mailmodel.EventTypeUnsubscribe, ip, ua)
	// 真实退订入口触发 contact_unsubscribed 自动化（失败不影响退订本身）。
	s.OnContactUnsubscribed(ctx, contact.ID)
	return contact.Email, nil
}

const TaskMailTrackEvent = "mail:track_event"

type TrackEventPayload struct {
	CampaignID uint64 `json:"campaign_id"`
	ContactID  uint64 `json:"contact_id"`
	LogID      uint64 `json:"log_id"`
	EventType  string `json:"event_type"`
	URL        string `json:"url"`
	IP         string `json:"ip"`
	UserAgent  string `json:"user_agent"`
}

var trackTask = queue.NewTask(TaskMailTrackEvent, queue.WithQueue("default"), queue.WithMaxRetry(2))

// RegisterTrackTaskHandler 登记追踪事件处理器，复用本服务实例。
func (s *Service) RegisterTrackTaskHandler() {
	queue.Register(TaskMailTrackEvent, s.handleTrackEvent)
}

func (s *Service) handleTrackEvent(ctx context.Context, raw []byte) error {
	{
		var p TrackEventPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		if p.ContactID == 0 || strings.TrimSpace(p.EventType) == "" {
			return nil
		}
		m := s.m
		e := &mailmodel.MailCampaignEventEntity{
			CampaignID: p.CampaignID,
			ContactID:  p.ContactID,
			EventType:  p.EventType,
		}
		if strings.TrimSpace(p.URL) != "" {
			u := p.URL
			e.URL = &u
		}
		if strings.TrimSpace(p.IP) != "" {
			ip := p.IP
			e.IP = &ip
		}
		if ua := p.UserAgent; ua != "" {
			if len(ua) > 255 {
				ua = ua[:255]
			}
			e.UserAgent = &ua
		}
		// 机器人过滤：打开看 UA；点击看 UA 或「发出后 3 秒内」。
		switch p.EventType {
		case mailmodel.EventTypeOpen:
			e.IsBot = IsBotOpen(p.UserAgent)
		case mailmodel.EventTypeClick:
			e.IsBot = IsBotClick(p.UserAgent, secondsSinceSent(ctx, m, p.LogID))
		}

		if err := m.Transaction(ctx, func(tx *gorm.DB) error {
			if cerr := m.CreateEventTx(ctx, tx, e); cerr != nil {
				return cerr
			}
			// 机器人事件不更新联系人活跃度，也不触发自动化：代理预取不应把联系人推向画像。
			if e.IsBot {
				return nil
			}
			return m.UpdateContactFieldsTx(ctx, tx, p.ContactID, map[string]any{"last_activity_at": time.Now()})
		}); err != nil {
			return err
		}
		if e.IsBot {
			return nil
		}
		// A/B：事件到达时按日志上的变体归属回填 open/click 计数（按联系人定位，不信任请求参数）。
		if p.CampaignID > 0 && (p.EventType == mailmodel.EventTypeOpen || p.EventType == mailmodel.EventTypeClick) {
			if berr := m.BumpVariantOpenClick(ctx, p.CampaignID, p.ContactID, p.EventType); berr != nil {
				logger.Scene("mail").With("campaign_id", p.CampaignID).With("contact_id", p.ContactID).
					Error(berr, "A/B 变体计数回填失败（事件已落库）")
			}
		}

		svc := s
		switch p.EventType {
		case mailmodel.EventTypeOpen:
			svc.OnEmailOpened(ctx, p.ContactID)
		case mailmodel.EventTypeClick:
			svc.OnEmailClicked(ctx, p.ContactID)
		}
		return nil
	}
}

// secondsSinceSent 返回日志发送时刻距今秒数；未知时返回 -1（点击机器人判定只看 UA）。
func secondsSinceSent(ctx context.Context, m *mailmodel.MailModel, logID uint64) int64 {
	if logID == 0 {
		return -1
	}
	if ctx == nil {
		ctx = context.Background()
	}
	row, err := m.GetLog(ctx, logID)
	if err != nil || row.SentAt == nil {
		return -1
	}
	return int64(time.Since(*row.SentAt).Seconds())
}
