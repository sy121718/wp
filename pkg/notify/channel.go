package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/mailer"
	"go_wp/pkg/httpclient/ssrf"
)

// ErrChannelUnavailable 表示通道缺少投递依赖（例如邮件发送器尚未配置）。
var ErrChannelUnavailable = errors.New("notify: 通道未就绪")

// ErrWebhookBlocked 表示 webhook 目标地址被出站安全策略拒绝。
//
// 覆盖私网、环回、链路本地与云元数据地址，以及重定向到这些地址的跳转；
// 判定用 errors.Is，底层原因是 ssrf.ErrForbidden。
var ErrWebhookBlocked = errors.New("notify: webhook 目标被安全策略拒绝")

// MailChannel 把通知桥接到 pkg/mailer 的 Sender。
type MailChannel struct {
	sender mailer.Sender
	from   mailer.Address
}

// NewMailChannel 构造邮件通道。sender 为 nil 时通道仍可注册，但 Send 返回 ErrChannelUnavailable。
func NewMailChannel(sender mailer.Sender) *MailChannel {
	return &MailChannel{sender: sender}
}

// WithFrom 设置默认发件人（邮件服务商的 From 通常必须与账号一致）。
func (c *MailChannel) WithFrom(from mailer.Address) *MailChannel {
	if c != nil {
		c.from = from
	}
	return c
}

// Name 实现 Channel。
func (c *MailChannel) Name() string { return ChannelMail }

// Send 把通知投成邮件：主题取 Subject，正文取 Body/HTML，幂等号写进 X-Notification-Id 头。
func (c *MailChannel) Send(ctx context.Context, n Notification) error {
	if c == nil || c.sender == nil {
		return ErrChannelUnavailable
	}
	if len(n.To) == 0 {
		return errors.New("notify: 邮件通道缺少收件人")
	}
	to := make([]mailer.Address, 0, len(n.To))
	for _, addr := range n.To {
		if strings.TrimSpace(addr) != "" {
			to = append(to, mailer.Address{Email: strings.TrimSpace(addr)})
		}
	}
	if len(to) == 0 {
		return errors.New("notify: 邮件通道缺少收件人")
	}

	msg := &mailer.Message{
		From:    c.from,
		To:      to,
		Subject: n.Subject,
		Text:    n.Body,
		HTML:    n.HTML,
		Headers: map[string]string{"X-Notification-Id": n.ID},
	}
	if _, err := mailer.Send(ctx, c.sender, msg); err != nil {
		return fmt.Errorf("notify: 邮件投递失败: %w", err)
	}
	return nil
}

// WebhookChannel 把通知 POST 成 JSON，可选 HMAC 签名。
type WebhookChannel struct {
	url     string
	client  *httpclient.Client
	secret  string
	headers map[string]string
}

// WebhookOption 配置 webhook 通道。
type WebhookOption func(*WebhookChannel)

// WithWebhookClient 注入出站客户端，替换默认的安全基线客户端。
//
// 仅供测试与明确可信的内网部署使用：注入的客户端若放开私网（AllowPrivateNet），
// 就等于由调用方主动放弃 SSRF 防护，默认值不这么做。
func WithWebhookClient(client *httpclient.Client) WebhookOption {
	return func(c *WebhookChannel) {
		if client != nil {
			c.client = client
		}
	}
}

// WithWebhookAllowPrivateNet 在默认安全客户端上放开私网/环回目标。
//
// 仅供测试与明确可信的内网部署使用（例如 webhook 端点确实部署在内网段）。
// 不传这个选项时，指向 127.0.0.0/8、10.0.0.0/8、169.254.169.254 的地址
// 一律在拨号层被拒；选项按传参顺序生效，后应用的选项覆盖先应用的。
func WithWebhookAllowPrivateNet() WebhookOption {
	return func(c *WebhookChannel) { c.client = newWebhookClient(true) }
}

// WithWebhookSecret 用 HMAC-SHA256 对请求体签名，结果写入 X-Notification-Signature。
func WithWebhookSecret(secret string) WebhookOption {
	return func(c *WebhookChannel) { c.secret = secret }
}

// WithWebhookHeader 追加一个固定请求头。
func WithWebhookHeader(key, value string) WebhookOption {
	return func(c *WebhookChannel) {
		if c.headers == nil {
			c.headers = map[string]string{}
		}
		c.headers[key] = value
	}
}

// newWebhookClient 构造 webhook 出站客户端，默认不放行私网（安全默认）。
//
// 拦截发生在 pkg/httpclient 的拨号层：域名先解析成具体 IP、逐个经 pkg/ssrf 校验，
// 然后只拨已校验的 IP，所以 DNS 重绑定拿不到未校验的目标；重定向每一跳都在
// CheckRedirect 里重新校验，跳到内网同样被拒。
func newWebhookClient(allowPrivate bool) *httpclient.Client {
	return httpclient.New(httpclient.Config{
		Timeout:         10 * time.Second,
		AllowPrivateNet: allowPrivate,
		// webhook 是非幂等 POST，重试只会重复投递，因此显式只发一次。
		Retry: httpclient.RetryPolicy{MaxAttempts: 1},
	})
}

// NewWebhookChannel 构造 webhook 通道，出站默认走带 SSRF 防护的客户端。
func NewWebhookChannel(url string, opts ...WebhookOption) *WebhookChannel {
	c := &WebhookChannel{
		url:    strings.TrimSpace(url),
		client: newWebhookClient(false),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Name 实现 Channel。
func (c *WebhookChannel) Name() string { return ChannelWebhook }

// Send 投递 JSON 载荷；非 2xx 视为失败，错误里带上裁剪后的响应片段。
func (c *WebhookChannel) Send(ctx context.Context, n Notification) error {
	if c == nil || c.url == "" || c.client == nil {
		return ErrChannelUnavailable
	}

	payload, err := json.Marshal(struct {
		Notification
		Channel string `json:"channel"`
	}{Notification: n, Channel: ChannelWebhook})
	if err != nil {
		return fmt.Errorf("notify: webhook 载荷编码失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("notify: webhook 请求构造失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Notification-Id", n.ID)
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	if c.secret != "" {
		mac := hmac.New(sha256.New, []byte(c.secret))
		mac.Write(payload)
		req.Header.Set("X-Notification-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}

	resp, err := c.client.Do(ctx, req)
	if err != nil {
		// 安全拦截与网络故障分开归类，调用方可用 errors.Is 判定原因。
		if errors.Is(err, ssrf.ErrForbidden) {
			return fmt.Errorf("%w: %w", ErrWebhookBlocked, err)
		}
		return fmt.Errorf("notify: webhook 投递失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		// 排空以复用连接；失败也无法改变投递结果。
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("notify: webhook 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

// InboxStore 是站内信的落库端口。首期只定义契约，不建后台页面。
type InboxStore interface {
	// Save 把一条通知写入站内信；实现方按 Notification.ID 做幂等去重。
	Save(ctx context.Context, n Notification) error
}

// InboxChannel 把通知写进站内信存储。
type InboxChannel struct {
	store InboxStore
}

// NewInboxChannel 构造站内信通道。
func NewInboxChannel(store InboxStore) *InboxChannel {
	return &InboxChannel{store: store}
}

// Name 实现 Channel。
func (c *InboxChannel) Name() string { return ChannelInbox }

// Send 把通知交给 InboxStore。
func (c *InboxChannel) Send(ctx context.Context, n Notification) error {
	if c == nil || c.store == nil {
		return ErrChannelUnavailable
	}
	if err := c.store.Save(ctx, n); err != nil {
		return fmt.Errorf("notify: 站内信写入失败: %w", err)
	}
	return nil
}
