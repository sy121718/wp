package provider

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// SNSEnvelope 是 SNS 回调的通用外壳（Notification / SubscriptionConfirmation / UnsubscribeConfirmation）。
type SNSEnvelope struct {
	Type             string `json:"Type"`
	MessageID        string `json:"MessageId"`
	TopicArn         string `json:"TopicArn"`
	Message          string `json:"Message"`
	Timestamp        string `json:"Timestamp"`
	Subject          string `json:"Subject"`
	SignatureVersion string `json:"SignatureVersion"`
	Signature        string `json:"Signature"`
	SigningCertURL   string `json:"SigningCertURL"`
	SubscribeURL     string `json:"SubscribeURL"`
	Token            string `json:"Token"`
}

// SNSCertFetcher 拉取 SNS 签名证书的 PEM；可由测试注入。
type SNSCertFetcher func(ctx context.Context, certURL string) ([]byte, error)

// SNSVerifier 以真实 SNS 证书验签（仅接受 SignatureVersion=2 / SHA-256）。
type SNSVerifier struct {
	// AllowedHosts 是允许拉取证书的主机（默认 sns.<region>.amazonaws.com 及其变体）。
	AllowedHosts []string
	// Fetch 拉证书；默认走 net/http（限 3 秒）。
	Fetch       SNSCertFetcher
	client      *http.Client
	certCacheMu sync.RWMutex
	certCache   map[string][]byte
}

// NewSNSVerifier 构造默认验签器：只允许 amazonaws.com 的 SNS 证书地址。
func NewSNSVerifier() *SNSVerifier {
	return &SNSVerifier{client: &http.Client{
		Timeout: 3 * time.Second,
		// 证书只在 amazonaws.com 上，默认走安全拨号（拒绝私网、不走环境变量代理）。
		Transport: httpclient.NewSafeTransport(false, 3*time.Second),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// ParseSNSEnvelope 解析 SNS 外壳。
func ParseSNSEnvelope(body []byte) (*SNSEnvelope, error) {
	env := &SNSEnvelope{}
	if err := json.Unmarshal(body, env); err != nil {
		return nil, fmt.Errorf("SNS 外壳解析失败: %w", err)
	}
	return env, nil
}

// VerifySNS 对 SNS 消息按规范串与证书验签；证书地址必须是 https 的 amazonaws.com SNS 地址。
func (v *SNSVerifier) VerifySNS(env *SNSEnvelope, expectedTopic string) error {
	if env == nil || strings.TrimSpace(env.Signature) == "" || strings.TrimSpace(env.SigningCertURL) == "" {
		return errors.New("SNS 消息缺少签名或证书地址")
	}
	if expectedTopic == "" || env.TopicArn != expectedTopic || env.SignatureVersion != "2" || env.MessageID == "" || env.Message == "" || env.Timestamp == "" {
		return errors.New("SNS 回调身份不匹配")
	}
	switch env.Type {
	case "Notification":
	case "SubscriptionConfirmation", "UnsubscribeConfirmation":
		if env.SubscribeURL == "" || env.Token == "" {
			return errors.New("SNS 确认参数缺失")
		}
	default:
		return errors.New("SNS 回调类型无效")
	}
	if err := v.checkCertURL(env.SigningCertURL); err != nil {
		return err
	}
	pemBytes, err := v.fetchCert(env.SigningCertURL)
	if err != nil {
		return fmt.Errorf("拉取 SNS 证书失败: %w", err)
	}
	pub, err := parseCertPublicKey(pemBytes)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(env.Signature)
	if err != nil {
		return errors.New("SNS 签名不是合法 base64")
	}
	canonical := buildSNSCanonicalString(env)
	digest := sha256.Sum256([]byte(canonical))
	return rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig)
}

// snsCertHostRe 只允许 SNS 官方证书主机：sns.<region>.amazonaws.com(.cn)。
// 不能只判「后缀 amazonaws.com 且含 sns」—— 攻击者可注册 S3 桶 evil-sns.s3.amazonaws.com 放自签证书。
var snsCertHostRe = regexp.MustCompile(`^sns\.[a-z0-9-]+\.amazonaws\.com(\.cn)?$`)

// checkCertURL 只允许 https 的 SNS 官方证书主机；要求端口为空/443 且路径以 .pem 结尾。
func (v *SNSVerifier) checkCertURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return errors.New("SNS 证书地址必须为 https")
	}
	if p := u.Port(); p != "" && p != "443" {
		return errors.New("SNS 证书地址端口不合法")
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), ".pem") {
		return errors.New("SNS 证书地址路径必须以 .pem 结尾")
	}
	host := strings.ToLower(u.Hostname())
	allowed := v.AllowedHosts
	if len(allowed) == 0 {
		if !snsCertHostRe.MatchString(host) {
			return fmt.Errorf("SNS 证书地址主机不被信任: %s", host)
		}
		return nil
	}
	for _, h := range allowed {
		if host == strings.ToLower(h) {
			return nil
		}
	}
	return fmt.Errorf("SNS 证书地址主机不在白名单: %s", host)
}

func (v *SNSVerifier) fetchCert(certURL string) ([]byte, error) {
	if v.Fetch != nil {
		return v.Fetch(context.Background(), certURL)
	}
	v.certCacheMu.RLock()
	if cached, ok := v.certCache[certURL]; ok {
		v.certCacheMu.RUnlock()
		return cached, nil
	}
	v.certCacheMu.RUnlock()

	client := v.client
	if client == nil {
		client = &http.Client{
			Timeout: 3 * time.Second,
			// 与默认构造同一策略：安全拨号 + 不跟随重定向。
			Transport: httpclient.NewSafeTransport(false, 3*time.Second),
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	resp, err := client.Get(certURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("证书响应状态 %d", resp.StatusCode)
	}
	pemBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	v.certCacheMu.Lock()
	if v.certCache == nil || len(v.certCache) >= 64 {
		v.certCache = make(map[string][]byte)
	}
	v.certCache[certURL] = pemBytes
	v.certCacheMu.Unlock()
	return pemBytes, nil
}

func parseCertPublicKey(pemBytes []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("证书 PEM 解析失败")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return nil, errors.New("SNS 证书不在有效期内")
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("SNS 证书公钥不是 RSA")
	}
	return pub, nil
}

// buildSNSCanonicalString 按 AWS 规范拼「字段名+值+\n」，Notification 与确认类字段集合不同。
func buildSNSCanonicalString(env *SNSEnvelope) string {
	pairs := map[string]string{}
	env.Type = strings.TrimSpace(env.Type)
	switch strings.ToLower(env.Type) {
	case "notification":
		pairs = map[string]string{
			"Message": env.Message, "MessageId": env.MessageID, "Timestamp": env.Timestamp,
			"TopicArn": env.TopicArn, "Type": env.Type,
		}
		// 真实 SNS 通知可能带 Subject；AWS 规范要求 Subject 非空时参与签名串。
		if strings.TrimSpace(env.Subject) != "" {
			pairs["Subject"] = env.Subject
		}
	case "subscriptionconfirmation", "unsubscribeconfirmation":
		pairs = map[string]string{
			"Message": env.Message, "MessageId": env.MessageID, "SubscribeURL": env.SubscribeURL,
			"Timestamp": env.Timestamp, "Token": env.Token, "TopicArn": env.TopicArn, "Type": env.Type,
		}
	default:
		pairs = map[string]string{
			"Message": env.Message, "MessageId": env.MessageID, "Timestamp": env.Timestamp,
			"TopicArn": env.TopicArn, "Type": env.Type,
		}
	}
	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString("\n")
		b.WriteString(pairs[k])
		b.WriteString("\n")
	}
	return b.String()
}

// VerifySNSHost 是供服务层复用的同一套严格主机校验（订阅确认 URL 用）。
func VerifySNSHost(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return errors.New("不是合法的 https 地址")
	}
	if p := u.Port(); p != "" && p != "443" {
		return errors.New("端口不合法")
	}
	if !snsCertHostRe.MatchString(strings.ToLower(u.Hostname())) {
		return fmt.Errorf("主机不被信任: %s", u.Hostname())
	}
	return nil
}

// IsSubscriptionConfirmation 判断是否 SNS 订阅确认，返回需要 GET 的 SubscribeURL。
func IsSubscriptionConfirmation(env *SNSEnvelope) (string, bool) {
	if env == nil || !strings.EqualFold(env.Type, "SubscriptionConfirmation") {
		return "", false
	}
	return strings.TrimSpace(env.SubscribeURL), true
}

var snsTopicPattern = regexp.MustCompile(`^arn:(aws|aws-cn|aws-us-gov):sns:([a-z0-9-]+):[0-9]{12}:[A-Za-z0-9_-]{1,256}$`)

// ValidSNSTopic 仅接受本账号 SES 区域对应分区的标准 SNS 主题。
func ValidSNSTopic(arn, region string) bool {
	match := snsTopicPattern.FindStringSubmatch(arn)
	if match == nil || !IsValidSESRegion(region) || match[2] != region {
		return false
	}
	switch {
	case strings.HasPrefix(region, "cn-"):
		return match[1] == "aws-cn"
	case strings.HasPrefix(region, "us-gov-"):
		return match[1] == "aws-us-gov"
	default:
		return match[1] == "aws"
	}
}
