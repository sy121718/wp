package provider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// sesRegionRe 严格匹配 AWS 区域格式（如 us-east-1、cn-north-1、us-gov-west-1），
// 防止通过 Region 注入路径或主机名把 SigV4 凭据外发到第三方域名。
var sesRegionRe = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-\d+$`)

// IsValidSESRegion 校验 AWS SES 区域标识符格式。
func IsValidSESRegion(region string) bool {
	return sesRegionRe.MatchString(strings.TrimSpace(region))
}

// SESConfig 是 AWS SES v2 的发信配置（只有 HTTP API，不依赖 AWS SDK）。
type SESConfig struct {
	Region    string
	AccessKey string
	SecretKey string
	From      Address
	// Endpoint 可指向本地 httptest 模拟服务；留空使用官方区域端点。
	Endpoint string
	// Timeout 单次请求超时。
	Timeout time.Duration
}

// SESSender 通过 SES v2 SendEmail API 发送邮件，并用 SigV4 签名。
type SESSender struct {
	cfg    SESConfig
	client *http.Client
	now    func() time.Time
}

// NewSESSender 校验并构造 SES 发信器；缺少区域或凭据时返回 ErrNotConfigured。
func NewSESSender(cfg SESConfig) (*SESSender, error) {
	cfg.Region = strings.TrimSpace(cfg.Region)
	if cfg.Region == "" || strings.TrimSpace(cfg.AccessKey) == "" ||
		strings.TrimSpace(cfg.SecretKey) == "" || strings.TrimSpace(cfg.From.Email) == "" {
		return nil, ErrNotConfigured
	}
	if !IsValidSESRegion(cfg.Region) {
		return nil, &Error{Kind: KindConfiguration, Provider: "ses", Message: "SES 区域格式非法"}
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 20 * time.Second
	}
	if strings.TrimSpace(cfg.Endpoint) == "" {
		cfg.Endpoint = "https://email." + cfg.Region + ".amazonaws.com"
	}
	return &SESSender{
		cfg: cfg,
		client: &http.Client{
			Timeout: cfg.Timeout,
			// 默认客户端走安全拨号且禁止重定向，防止 SigV4 签名头随 3xx 外泄。
			Transport: httpclient.NewSafeTransport(false, cfg.Timeout),
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now: time.Now,
	}, nil
}

// SetHTTPClient 供测试注入（httptest 的 127.0.0.1 会被安全拨号拦下，测试注入 srv.Client()）。
// 默认客户端已带安全拨号，注入会整体覆盖客户端（连同 Transport、超时与代理策略）。
func (s *SESSender) SetHTTPClient(c *http.Client) {
	if c != nil {
		s.client = c
	}
}

// SetClock 供测试注入固定时钟，签名可复现。
func (s *SESSender) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

func (s *SESSender) Name() string { return "ses" }

// Send 调用 SES v2 SendEmail。
func (s *SESSender) Send(ctx context.Context, msg *Message) (res *Result, err error) {
	if msg == nil || len(msg.Recipients()) == 0 {
		return nil, &Error{Kind: KindConfiguration, Provider: "ses", Message: "邮件内容或收件人为空"}
	}
	from := msg.From
	if strings.TrimSpace(from.Email) == "" {
		from = s.cfg.From
	}
	payload := s.buildPayload(msg, from)
	body, merr := json.Marshal(payload)
	if merr != nil {
		return nil, &Error{Kind: KindConfiguration, Provider: "ses", Message: "构造请求体失败", Err: merr}
	}
	endpoint := strings.TrimRight(s.cfg.Endpoint, "/") + "/v2/email/outbound-emails"
	req, rerr := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if rerr != nil {
		return nil, &Error{Kind: KindConfiguration, Provider: "ses", Message: "构造请求失败", Err: rerr}
	}
	req.Header.Set("Content-Type", "application/json")
	s.sign(req, body)

	resp, derr := s.client.Do(req)
	if derr != nil {
		return nil, &Error{Kind: KindTemporary, Provider: "ses", Message: "连接 SES 失败", Err: derr}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		var out struct {
			MessageID string `json:"MessageId"`
		}
		_ = json.Unmarshal(raw, &out)
		return &Result{Provider: "ses", MessageID: out.MessageID, Accepted: msg.Recipients()}, nil
	}
	if rerr != nil {
		return nil, &Error{
			Kind:     KindTemporary,
			Provider: "ses",
			Message:  fmt.Sprintf("读取 SES 错误响应失败 (HTTP %d)", resp.StatusCode),
			Err:      rerr,
		}
	}
	return nil, classifySESError(resp.StatusCode, raw)
}

const sesWebhookTimestampWindow = 5 * time.Minute

// VerifyHMAC 校验 SES 回调（以 SNS 转发）的 HMAC 签名：
// secret 是后台配置的 webhook 密钥，签名头 X-Wp-Mail-Signature。
// 可选带 X-Wp-Mail-Timestamp（Unix 秒）：若携带则强制校验 ±5 分钟窗口，并将 ts+"."+body 纳入 HMAC；
// 未携带时保留原 body 签名口径，避免破坏既有外部回调方。
func VerifyHMAC(r *http.Request, body []byte, secret string) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("webhook 密钥未配置")
	}
	got := strings.TrimSpace(r.Header.Get("X-Wp-Mail-Signature"))
	if got == "" {
		return errors.New("缺少签名头")
	}
	ts := strings.TrimSpace(r.Header.Get("X-Wp-Mail-Timestamp"))
	mac := hmac.New(sha256.New, []byte(secret))
	if ts != "" {
		sec, err := strconv.ParseInt(ts, 10, 64)
		if err != nil {
			return errors.New("时间戳格式非法")
		}
		skew := time.Since(time.Unix(sec, 0))
		if skew > sesWebhookTimestampWindow || skew < -sesWebhookTimestampWindow {
			return errors.New("时间戳超出允许窗口")
		}
		mac.Write([]byte(ts))
		mac.Write([]byte("."))
	}
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(got)), []byte(want)) {
		return errors.New("签名校验失败")
	}
	return nil
}

func (s *SESSender) sign(req *http.Request, body []byte) {
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)

	signedHeaders := "content-type;host;x-amz-date"
	canonicalHeaders := "content-type:" + req.Header.Get("Content-Type") + "\n" +
		"host:" + req.Host + "\n" +
		"x-amz-date:" + amzDate + "\n"
	payloadHash := hexSHA256(body)
	canonicalRequest := strings.Join([]string{
		http.MethodPost,
		"/v2/email/outbound-emails",
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := dateStamp + "/" + s.cfg.Region + "/ses/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hexSHA256([]byte(canonicalRequest)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+s.cfg.SecretKey), dateStamp)
	kRegion := hmacSHA256(kDate, s.cfg.Region)
	kService := hmacSHA256(kRegion, "ses")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.cfg.AccessKey, scope, signedHeaders, signature))
}

func (s *SESSender) buildPayload(msg *Message, from Address) map[string]any {
	body := map[string]any{}
	if strings.TrimSpace(msg.HTML) != "" {
		body["Html"] = map[string]any{"Data": msg.HTML, "Charset": "UTF-8"}
	}
	if strings.TrimSpace(msg.Text) != "" {
		body["Text"] = map[string]any{"Data": msg.Text, "Charset": "UTF-8"}
	}
	if len(body) == 0 {
		body["Text"] = map[string]any{"Data": "", "Charset": "UTF-8"}
	}
	dest := map[string]any{}
	if to := addressesOf(msg.To); len(to) > 0 {
		dest["ToAddresses"] = to
	}
	if cc := addressesOf(msg.Cc); len(cc) > 0 {
		dest["CcAddresses"] = cc
	}
	if bcc := addressesOf(msg.Bcc); len(bcc) > 0 {
		dest["BccAddresses"] = bcc
	}
	headers := make([]map[string]string, 0, len(msg.Headers))
	keys := make([]string, 0, len(msg.Headers))
	for k := range msg.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		headers = append(headers, map[string]string{"Name": k, "Value": msg.Headers[k]})
	}
	out := map[string]any{
		"FromEmailAddress": from.String(),
		"Destination":      dest,
		"Content": map[string]any{
			"Simple": map[string]any{
				"Subject": map[string]any{"Data": msg.Subject, "Charset": "UTF-8"},
				"Body":    body,
				"Headers": headers,
			},
		},
	}
	if msg.ReplyTo != nil && strings.TrimSpace(msg.ReplyTo.Email) != "" {
		out["ReplyToAddresses"] = []string{msg.ReplyTo.String()}
	}
	return out
}

// ParseSESEvents 解析 SES 通过 SNS 转发的回调：支持 SNS 包装（Message 字段是 SES 事件 JSON）
// 与直投的事件 JSON。
func ParseSESEvents(body []byte) ([]Event, error) {
	var env struct {
		Type    string `json:"Type"`
		Message string `json:"Message"`
	}
	if err := json.Unmarshal(body, &env); err == nil && strings.TrimSpace(env.Message) != "" &&
		strings.EqualFold(env.Type, "Notification") {
		return parseSESNotification([]byte(env.Message))
	}
	return parseSESNotification(body)
}

func parseSESNotification(body []byte) ([]Event, error) {
	var payload struct {
		EventType string `json:"eventType"`
		Mail      struct {
			MessageID     string `json:"messageId"`
			Timestamp     string `json:"timestamp"`
			CommonHeaders struct {
				To []string `json:"To"`
			} `json:"commonHeaders"`
			Destination []string `json:"destination"`
		} `json:"mail"`
		Bounce struct {
			BounceType        string `json:"bounceType"`
			BounceSubType     string `json:"bounceSubType"`
			BouncedRecipients []struct {
				EmailAddress string `json:"emailAddress"`
			} `json:"bouncedRecipients"`
		} `json:"bounce"`
		Complaint struct {
			ComplainedRecipients []struct {
				EmailAddress string `json:"emailAddress"`
			} `json:"complainedRecipients"`
		} `json:"complaint"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("SES 事件解析失败: %w", err)
	}
	at := parseSESTime(payload.Mail.Timestamp)
	eventType := strings.ToLower(strings.TrimSpace(payload.EventType))
	msgID := payload.Mail.MessageID
	switch eventType {
	case "delivery", "delivered":
		to := payload.Mail.Destination
		if len(to) == 0 {
			to = payload.Mail.CommonHeaders.To
		}
		out := make([]Event, 0, len(to))
		for _, addr := range to {
			out = append(out, Event{Type: EventDelivered, Email: addr, ProviderMsgID: msgID,
				At: at, RawKind: eventType, EventID: msgID})
		}
		return out, nil
	case "bounce":
		cls := sesBounceClass(payload.Bounce.BounceType, payload.Bounce.BounceSubType)
		out := make([]Event, 0, len(payload.Bounce.BouncedRecipients))
		for _, r := range payload.Bounce.BouncedRecipients {
			out = append(out, Event{Type: EventBounce, Email: r.EmailAddress, ProviderMsgID: msgID,
				At: at, BounceClass: cls, Reason: payload.Bounce.BounceSubType,
				RawKind: eventType, EventID: msgID + "|bounce|" + r.EmailAddress})
		}
		return out, nil
	case "complaint":
		out := make([]Event, 0, len(payload.Complaint.ComplainedRecipients))
		for _, r := range payload.Complaint.ComplainedRecipients {
			out = append(out, Event{Type: EventComplaint, Email: r.EmailAddress, ProviderMsgID: msgID,
				At: at, RawKind: eventType, EventID: msgID + "|complaint|" + r.EmailAddress})
		}
		return out, nil
	}
	// 未识别事件不落库（例如 Open/Click，由本站自己的追踪端点负责）。
	return nil, nil
}

// sesBounceClass 把 SES 的永久/瞬时与子类型映射到三分类：
// Permanent 且收件人不存在类 → hard；Permanent 内容/策略拒绝 → soft_ignore；
// Transient → soft_count。
func sesBounceClass(bounceType, subType string) BounceClass {
	t := strings.ToLower(strings.TrimSpace(bounceType))
	st := strings.ToLower(strings.TrimSpace(subType))
	// 不归咎收件人的软退信（邮箱满、内容/附件过大、策略拒绝）统一 SoftIgnore，
	// 无论 SES 归为 Permanent 还是 Transient。
	switch st {
	case "mailboxfull", "messagetoolarge", "contentrejected", "attachmentrejected",
		"failedinitialvalidation", "spamdetected", "viraldetected", "policyrejected":
		return BounceSoftIgnore
	}
	if t == "permanent" {
		switch st {
		case "general", "":
			// 常见于邮箱不存在但未细分，按 hard 处理。
			return BounceHard
		case "suppressed", "noemail", "invalid recipient", "nosuchuser", "invalidrecipient":
			return BounceHard
		}
		return BounceHard
	}
	return BounceSoftCount
}

// classifySESError 把 SES 的 HTTP 状态与错误码映射到统一 Kind。
func classifySESError(status int, body []byte) error {
	var out struct {
		Type    string `json:"__type"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &out)
	code := out.Type
	if code == "" {
		code = strings.TrimSpace(string(body))
	}
	kind := KindTemporary
	switch {
	case status == http.StatusTooManyRequests:
		kind = KindTemporary
	case status >= 500:
		kind = KindTemporary
	case status == http.StatusForbidden || status == http.StatusUnauthorized:
		kind = KindConfiguration
	case status >= 400:
		// 400 多为参数/收件人非法：MessageRejected 属于永久拒绝，其余（缺字段）是配置问题。
		if strings.Contains(strings.ToLower(code), "messagerejected") {
			kind = KindPermanent
		} else {
			kind = KindConfiguration
		}
	}
	return &Error{Kind: kind, Provider: "ses", Code: fmt.Sprint(status), Message: code + ": " + out.Message}
}

func addressesOf(list []Address) []string {
	out := make([]string, 0, len(list))
	for _, a := range list {
		if addr := strings.TrimSpace(a.Email); addr != "" {
			out = append(out, addr)
		}
	}
	return out
}

func hexSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func parseSESTime(raw string) time.Time {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	return time.Now()
}
