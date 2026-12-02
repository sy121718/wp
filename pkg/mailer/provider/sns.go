package provider

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// SNSEnvelope 是 SNS 回调的通用外壳（Notification / SubscriptionConfirmation / UnsubscribeConfirmation）。
type SNSEnvelope struct {
	Type             string `json:"Type"`
	MessageID        string `json:"MessageId"`
	TopicArn         string `json:"TopicArn"`
	Message          string `json:"Message"`
	Timestamp        string `json:"Timestamp"`
	SignatureVersion string `json:"SignatureVersion"`
	Signature        string `json:"Signature"`
	SigningCertURL   string `json:"SigningCertURL"`
	SubscribeURL     string `json:"SubscribeURL"`
	Token            string `json:"Token"`
}

// SNSCertFetcher 拉取 SNS 签名证书的 PEM；可由测试注入。
type SNSCertFetcher func(ctx context.Context, certURL string) ([]byte, error)

// SNSVerifier 以真实 SNS 证书验签（SignatureVersion 1=SHA1，2=SHA256）。
type SNSVerifier struct {
	// AllowedHosts 是允许拉取证书的主机（默认 sns.<region>.amazonaws.com 及其变体）。
	AllowedHosts []string
	// Fetch 拉证书；默认走 net/http（限 3 秒）。
	Fetch  SNSCertFetcher
	client *http.Client
}

// NewSNSVerifier 构造默认验签器：只允许 amazonaws.com 的 SNS 证书地址。
func NewSNSVerifier() *SNSVerifier {
	return &SNSVerifier{client: &http.Client{Timeout: 3 * time.Second}}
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
func (v *SNSVerifier) VerifySNS(env *SNSEnvelope) error {
	if env == nil || strings.TrimSpace(env.Signature) == "" || strings.TrimSpace(env.SigningCertURL) == "" {
		return errors.New("SNS 消息缺少签名或证书地址")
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
	switch env.SignatureVersion {
	case "1":
		digest := sha1.Sum([]byte(canonical))
		return rsa.VerifyPKCS1v15(pub, crypto.SHA1, digest[:], sig)
	case "", "2":
		digest := sha256.Sum256([]byte(canonical))
		return rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig)
	}
	return fmt.Errorf("不支持的 SNS 签名版本: %s", env.SignatureVersion)
}

// checkCertURL 只允许 https://sns.<host>/… 且主机以 .amazonaws.com 结尾。
func (v *SNSVerifier) checkCertURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" {
		return errors.New("SNS 证书地址必须为 https")
	}
	host := strings.ToLower(u.Hostname())
	allowed := v.AllowedHosts
	if len(allowed) == 0 {
		if !strings.HasSuffix(host, ".amazonaws.com") || !strings.Contains(host, "sns") {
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
	client := v.client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	resp, err := client.Get(certURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("证书响应状态 %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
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

// IsSubscriptionConfirmation 判断是否 SNS 订阅确认，返回需要 GET 的 SubscribeURL。
func IsSubscriptionConfirmation(env *SNSEnvelope) (string, bool) {
	if env == nil || !strings.EqualFold(env.Type, "SubscriptionConfirmation") {
		return "", false
	}
	return strings.TrimSpace(env.SubscribeURL), true
}
