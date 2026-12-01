package provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"net/http/httptest"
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
			EventBounce, BounceSoftCount, "t@b.com"},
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

func TestSESNotConfigured(t *testing.T) {
	if _, err := NewSESSender(SESConfig{Region: "us-east-1"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("缺凭据应返回 ErrNotConfigured，实际 %v", err)
	}
}

func ioReadAll(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}
