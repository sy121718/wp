package provider

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	json "go_wp/pkg/jsonx"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSESSendHTTPSuccess(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/email/outbound-emails" {
			t.Fatalf("路径错误: %s", r.URL.Path)
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=") {
			t.Fatal("缺少 SigV4 Authorization 头")
		}
		gotBody, _ = ioReadAll(r)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"MessageId":"ses-msg-1"}`))
	}))
	defer srv.Close()

	sender, err := NewSESSender(SESConfig{
		Region: "us-east-1", AccessKey: "AK", SecretKey: "SK",
		From: Address{Email: "news@example.com"}, Endpoint: srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	sender.SetClock(func() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) })
	// httptest 监听 127.0.0.1，默认客户端的安全拨号会拒绝私网；测试注入 srv.Client()。
	sender.SetHTTPClient(srv.Client())
	res, err := sender.Send(context.Background(), &Message{
		To: []Address{{Email: "a@b.com"}}, Subject: "hi", HTML: "<p>x</p>",
		Headers: map[string]string{"List-Unsubscribe": "<https://x/u>"},
	})
	if err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	if res.MessageID != "ses-msg-1" {
		t.Fatalf("消息 ID 解析错误: %q", res.MessageID)
	}
	if !strings.Contains(string(gotBody), "List-Unsubscribe") {
		t.Fatalf("正文未包含自定义头: %s", gotBody)
	}
}

func TestSESSendClassifiesErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   Kind
	}{
		{429, `{"__type":"Throttling"}`, KindTemporary},
		{500, `{"__type":"InternalError"}`, KindTemporary},
		{403, `{"__type":"AccessDenied"}`, KindConfiguration},
		{400, `{"__type":"MessageRejected","message":"bad"}`, KindPermanent},
	}
	for _, tc := range cases {
		t.Run(tc.body, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			sender, _ := NewSESSender(SESConfig{Region: "us-east-1", AccessKey: "AK", SecretKey: "SK",
				From: Address{Email: "x@y.com"}, Endpoint: srv.URL})
			sender.SetHTTPClient(srv.Client())
			_, err := sender.Send(context.Background(), &Message{To: []Address{{Email: "a@b.com"}}, Subject: "s"})
			srv.Close()
			e := AsError("ses", err)
			if e == nil || e.Kind != tc.want {
				t.Fatalf("kind 期望 %s，实际 %v", tc.want, e)
			}
		})
	}
}

func TestSESParsesDeliveryBounceComplaint(t *testing.T) {
	samples := []struct {
		name     string
		body     string
		wantType EventType
		wantBnc  BounceClass
		wantEmai string
	}{
		{"delivered", `{"eventType":"Delivery","mail":{"messageId":"m1","timestamp":"2026-12-02T00:00:00Z","destination":["a@b.com"]}}`,
			EventDelivered, BounceNone, "a@b.com"},
		{"bounce-permanent", `{"eventType":"Bounce","mail":{"messageId":"m2","timestamp":"2026-12-02T00:00:00Z","destination":["bad@b.com"]},"bounce":{"bounceType":"Permanent","bounceSubType":"General","bouncedRecipients":[{"emailAddress":"bad@b.com"}]}}`,
			EventBounce, BounceHard, "bad@b.com"},
		{"bounce-transient", `{"eventType":"Bounce","mail":{"messageId":"m3","timestamp":"2026-12-02T00:00:00Z","destination":["t@b.com"]},"bounce":{"bounceType":"Transient","bounceSubType":"MailboxFull","bouncedRecipients":[{"emailAddress":"t@b.com"}]}}`,
			EventBounce, BounceSoftIgnore, "t@b.com"},
		{"bounce-transient-general", `{"eventType":"Bounce","mail":{"messageId":"m3b","timestamp":"2026-12-02T00:00:00Z","destination":["g@b.com"]},"bounce":{"bounceType":"Transient","bounceSubType":"General","bouncedRecipients":[{"emailAddress":"g@b.com"}]}}`,
			EventBounce, BounceSoftCount, "g@b.com"},
		{"bounce-content", `{"eventType":"Bounce","mail":{"messageId":"m4","timestamp":"2026-12-02T00:00:00Z","destination":["c@b.com"]},"bounce":{"bounceType":"Permanent","bounceSubType":"ContentRejected","bouncedRecipients":[{"emailAddress":"c@b.com"}]}}`,
			EventBounce, BounceSoftIgnore, "c@b.com"},
		{"complaint", `{"eventType":"Complaint","mail":{"messageId":"m5","timestamp":"2026-12-02T00:00:00Z","destination":["p@b.com"]},"complaint":{"complainedRecipients":[{"emailAddress":"p@b.com"}]}}`,
			EventComplaint, BounceNone, "p@b.com"},
	}
	for _, s := range samples {
		t.Run(s.name, func(t *testing.T) {
			evs, err := ParseSESEvents([]byte(s.body))
			if err != nil {
				t.Fatal(err)
			}
			if len(evs) == 0 {
				t.Fatal("应解析出至少一个事件")
			}
			if evs[0].Type != s.wantType {
				t.Fatalf("类型: want %s got %s", s.wantType, evs[0].Type)
			}
			if evs[0].BounceClass != s.wantBnc {
				t.Fatalf("退信分类: want %s got %s", s.wantBnc, evs[0].BounceClass)
			}
			if evs[0].Email != s.wantEmai {
				t.Fatalf("邮箱: want %s got %s", s.wantEmai, evs[0].Email)
			}
		})
	}
}

func TestSESParseSNSWrapper(t *testing.T) {
	inner := `{"eventType":"Delivery","mail":{"messageId":"m9","timestamp":"2026-12-02T00:00:00Z","destination":["x@y.com"]}}`
	env, _ := json.Marshal(map[string]string{"Type": "Notification", "Message": inner})
	evs, err := ParseSESEvents(env)
	if err != nil || len(evs) != 1 || evs[0].Type != EventDelivered {
		t.Fatalf("SNS 包装解析失败: %v %+v", err, evs)
	}
}

func TestSESVerifyHMAC(t *testing.T) {
	body := []byte(`{"eventType":"Delivery"}`)
	secret := "wh-secret"
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(http.MethodPost, "/webhooks/mail/tok", strings.NewReader(string(body)))
	req.Header.Set("X-Wp-Mail-Signature", sig)
	if err := VerifyHMAC(req, body, secret); err != nil {
		t.Fatalf("合法签名应通过: %v", err)
	}
	req.Header.Set("X-Wp-Mail-Signature", "deadbeef")
	if err := VerifyHMAC(req, body, secret); err == nil {
		t.Fatal("错误签名应失败")
	}
	if err := VerifyHMAC(req, body, ""); err == nil {
		t.Fatal("缺少密钥应失败")
	}
}

func TestSESVerifyHMACWithTimestamp(t *testing.T) {
	body := []byte(`{"eventType":"Delivery"}`)
	secret := "wh-secret"
	sign := func(msg []byte) string {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(msg)
		return hex.EncodeToString(mac.Sum(nil))
	}

	nowTS := strconv.FormatInt(time.Now().Unix(), 10)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/mail/tok", strings.NewReader(string(body)))
	req.Header.Set("X-Wp-Mail-Timestamp", nowTS)
	req.Header.Set("X-Wp-Mail-Signature", sign([]byte(nowTS+"."+string(body))))
	if err := VerifyHMAC(req, body, secret); err != nil {
		t.Fatalf("合法时间戳+签名应通过: %v", err)
	}

	// 携带时间戳时，仅签 body 的旧签名必须拒绝。
	reqBodyOnly := httptest.NewRequest(http.MethodPost, "/webhooks/mail/tok", strings.NewReader(string(body)))
	reqBodyOnly.Header.Set("X-Wp-Mail-Timestamp", nowTS)
	reqBodyOnly.Header.Set("X-Wp-Mail-Signature", sign(body))
	if err := VerifyHMAC(reqBodyOnly, body, secret); err == nil {
		t.Fatal("携带时间戳时仅签 body 应被拒绝")
	}

	// 过期时间戳（>5m）必须拒绝。
	oldTS := strconv.FormatInt(time.Now().Add(-6*time.Minute).Unix(), 10)
	reqOld := httptest.NewRequest(http.MethodPost, "/webhooks/mail/tok", strings.NewReader(string(body)))
	reqOld.Header.Set("X-Wp-Mail-Timestamp", oldTS)
	reqOld.Header.Set("X-Wp-Mail-Signature", sign([]byte(oldTS+"."+string(body))))
	if err := VerifyHMAC(reqOld, body, secret); err == nil {
		t.Fatal("过期时间戳应被拒绝")
	}

	// 未来超窗时间戳（>5m）必须拒绝。
	futureTS := strconv.FormatInt(time.Now().Add(6*time.Minute).Unix(), 10)
	reqFuture := httptest.NewRequest(http.MethodPost, "/webhooks/mail/tok", strings.NewReader(string(body)))
	reqFuture.Header.Set("X-Wp-Mail-Timestamp", futureTS)
	reqFuture.Header.Set("X-Wp-Mail-Signature", sign([]byte(futureTS+"."+string(body))))
	if err := VerifyHMAC(reqFuture, body, secret); err == nil {
		t.Fatal("超前时间戳应被拒绝")
	}

	// 非法时间戳格式必须拒绝。
	reqBad := httptest.NewRequest(http.MethodPost, "/webhooks/mail/tok", strings.NewReader(string(body)))
	reqBad.Header.Set("X-Wp-Mail-Timestamp", "not-a-timestamp")
	reqBad.Header.Set("X-Wp-Mail-Signature", sign([]byte("not-a-timestamp."+string(body))))
	if err := VerifyHMAC(reqBad, body, secret); err == nil {
		t.Fatal("非法时间戳格式应被拒绝")
	}
}

func TestSESNotConfigured(t *testing.T) {
	if _, err := NewSESSender(SESConfig{Region: "us-east-1"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("缺凭据应返回 ErrNotConfigured，实际 %v", err)
	}
}

func ioReadAll(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}

// TestSESBounceClassSamples 覆盖 ≥10 例真实退信子类型样本。
func TestSESBounceClassSamples(t *testing.T) {
	cases := []struct {
		bounceType, subType string
		want                BounceClass
	}{
		{"Permanent", "General", BounceHard},
		{"Permanent", "NoEmail", BounceHard},
		{"Permanent", "Suppressed", BounceHard},
		{"Transient", "General", BounceSoftCount},
		{"Transient", "MailboxFull", BounceSoftIgnore},
		{"Transient", "MessageTooLarge", BounceSoftIgnore},
		{"Permanent", "MailboxFull", BounceSoftIgnore},
		{"Permanent", "ContentRejected", BounceSoftIgnore},
		{"Permanent", "AttachmentRejected", BounceSoftIgnore},
		{"Permanent", "FailedInitialValidation", BounceSoftIgnore},
		{"Transient", "SpamDetected", BounceSoftIgnore},
		{"Permanent", "MessageTooLarge", BounceSoftIgnore},
	}
	for _, c := range cases {
		if got := sesBounceClass(c.bounceType, c.subType); got != c.want {
			t.Fatalf("%s/%s: want %s got %s", c.bounceType, c.subType, c.want, got)
		}
	}
}

// TestSNSVerifyWithCert 用本地生成的 RSA 证书验签 SNS 通知，覆盖通过/篡改/证书主机越权。
func TestSNSVerifyWithCert(t *testing.T) {
	key, certPEM := makeTestCert(t)
	env := &SNSEnvelope{
		Type: "Notification", MessageID: "m1", TopicArn: "arn:aws:sns:us-east-1:123456789012:topic",
		Message: `{"eventType":"Delivery"}`, Timestamp: "2026-12-02T00:00:00.000Z",
		SignatureVersion: "2", SigningCertURL: "https://sns.us-east-1.amazonaws.com/cert.pem",
	}
	canonical := buildSNSCanonicalString(env)
	digest := sha256.Sum256([]byte(canonical))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	env.Signature = base64.StdEncoding.EncodeToString(sig)

	v := NewSNSVerifier()
	v.Fetch = func(_ context.Context, _ string) ([]byte, error) { return certPEM, nil }
	if err := v.VerifySNS(env, env.TopicArn); err != nil {
		t.Fatalf("合法 SNS 签名应通过: %v", err)
	}

	for _, topic := range []string{"", "arn:aws:sns:us-east-1:123456789012:other"} {
		if err := v.VerifySNS(env, topic); err == nil {
			t.Fatal("有效签名不能替代主题归属")
		}
	}
	tampered := *env
	tampered.Message = `{"eventType":"Bounce"}`
	if err := v.VerifySNS(&tampered, env.TopicArn); err == nil {
		t.Fatal("篡改 Message 后验签应失败")
	}

	evil := *env
	evil.SigningCertURL = "https://evil.example.com/cert.pem"
	if err := v.VerifySNS(&evil, env.TopicArn); err == nil {
		t.Fatal("非 amazonaws.com 证书主机应被拒绝")
	}

	// 证书须在有效期内：把 NotBefore 推到未来应被拒。
	expiredKey, expiredPEM := makeTestCertWithWindow(t, time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))
	_ = expiredKey
	expiredEnv := *env
	expiredEnv.SigningCertURL = "https://sns.us-east-1.amazonaws.com/cert.pem"
	vexp := NewSNSVerifier()
	vexp.Fetch = func(_ context.Context, _ string) ([]byte, error) { return expiredPEM, nil }
	if err := vexp.VerifySNS(&expiredEnv, env.TopicArn); err == nil {
		t.Fatal("未生效证书应被拒绝")
	}

	// 高危绕过：S3 桶主机含 sns 但不是 SNS 官方证书主机，必须拒绝。
	s3 := *env
	s3.SigningCertURL = "https://evil-sns.s3.amazonaws.com/cert.pem"
	if err := v.VerifySNS(&s3, env.TopicArn); err == nil {
		t.Fatal("S3 桶主机不得被当作 SNS 证书主机")
	}
}

func makeTestCertWithWindow(t *testing.T, notBefore, notAfter time.Time) (*rsa.PrivateKey, []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "sns-test-window"},
		NotBefore: notBefore, NotAfter: notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func makeTestCert(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "sns-test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
