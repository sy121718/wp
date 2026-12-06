package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/mailer"
	"go_wp/pkg/httpclient/ssrf"
)

// TestSendAccountsPerChannel 邮件成功、webhook 失败时，结果按通道精确记账。
func TestSendAccountsPerChannel(t *testing.T) {
	mailChannel := NewNamedMemoryChannel(ChannelMail)
	webhookChannel := NewNamedMemoryChannel(ChannelWebhook)
	webhookChannel.Fail(errors.New("端点 502"))

	d := New(mailChannel, webhookChannel)
	msg := Message{Subject: "订单已支付", Body: "订单 o-1 已支付", To: []string{"buyer@example.com"}}

	result := d.Send(context.Background(), msg)
	if result.OK() {
		t.Fatal("存在失败通道时整体不应记为成功")
	}
	if result.ChannelResults[ChannelMail] != nil {
		t.Fatalf("邮件通道应成功, got=%v", result.ChannelResults[ChannelMail])
	}
	if result.ChannelResults[ChannelWebhook] == nil {
		t.Fatal("webhook 通道应记录失败")
	}
	if failed := result.Failed(); len(failed) != 1 || failed[0] != ChannelWebhook {
		t.Fatalf("失败通道应为 [webhook], got=%v", failed)
	}
	if result.Err() == nil {
		t.Fatal("失败汇总不应为空")
	}
	if mailChannel.Count() != 1 {
		t.Fatalf("成功通道应收到 1 条, got=%d", mailChannel.Count())
	}
	if webhookChannel.Count() != 0 {
		t.Fatalf("失败通道不应记录通知, got=%d", webhookChannel.Count())
	}
	if result.NotificationID == "" {
		t.Fatal("结果必须带确定性通知号")
	}
}

// TestRetryFailedOnlyResendsFailedChannel 只重试失败通道，成功通道不重复发送，ID 保持一致。
func TestRetryFailedOnlyResendsFailedChannel(t *testing.T) {
	mailChannel := NewNamedMemoryChannel(ChannelMail)
	webhookChannel := NewNamedMemoryChannel(ChannelWebhook)
	webhookChannel.Fail(errors.New("端点 502"))

	d := New(mailChannel, webhookChannel)
	msg := Message{Subject: "库存告警", Body: "SKU-9 低于阈值"}

	first := d.Send(context.Background(), msg)
	webhookChannel.Fail(nil) // 端点恢复

	second := d.RetryFailed(context.Background(), msg, first)
	if !second.OK() {
		t.Fatalf("重试后应全部成功, got=%v", second.ChannelResults)
	}
	if second.NotificationID != first.NotificationID {
		t.Fatalf("重试必须沿用同一通知号: %s != %s", second.NotificationID, first.NotificationID)
	}
	if mailChannel.Count() != 1 {
		t.Fatalf("成功的邮件通道不应被重发, got=%d", mailChannel.Count())
	}
	if webhookChannel.Count() != 1 {
		t.Fatalf("失败通道应被重试一次, got=%d", webhookChannel.Count())
	}

	last, _ := webhookChannel.Last()
	if last.ID != first.NotificationID {
		t.Fatalf("重试投递的通知号应与首次一致: %s != %s", last.ID, first.NotificationID)
	}
}

// TestNotificationIDIsDeterministic 通知号由内容派生，显式 ID 优先。
func TestNotificationIDIsDeterministic(t *testing.T) {
	a := NotificationID(Message{Subject: "s", Body: "b", To: []string{"x@y.z"}})
	b := NotificationID(Message{Subject: "s", Body: "b", To: []string{"x@y.z"}})
	c := NotificationID(Message{Subject: "s", Body: "b2", To: []string{"x@y.z"}})
	if a != b {
		t.Fatalf("同一内容应派生出同一通知号: %s != %s", a, b)
	}
	if a == c {
		t.Fatal("内容不同应派生出不同通知号")
	}
	if got := NotificationID(Message{ID: "biz-42", Body: "b"}); got != "biz-42" {
		t.Fatalf("显式 ID 应优先, got=%s", got)
	}
}

// TestMailChannelBridgesMailer 邮件通道真实走 pkg/mailer（内存发送器）。
func TestMailChannelBridgesMailer(t *testing.T) {
	sender := mailer.NewMemorySender()
	channel := NewMailChannel(sender).WithFrom(mailer.Address{Email: "noreply@example.com"})

	d := New(channel)
	result := d.Send(context.Background(), Message{
		Subject: "欢迎",
		Body:    "正文",
		To:      []string{"user@example.com"},
	})
	if !result.OK() {
		t.Fatalf("邮件应投递成功: %v", result.Err())
	}
	if sender.Count() != 1 {
		t.Fatalf("内存发送器应收到 1 封, got=%d", sender.Count())
	}
	sent, _ := sender.Last()
	if sent.Subject != "欢迎" || sent.Text != "正文" {
		t.Fatalf("邮件内容不符: %+v", sent)
	}
	if sent.Headers["X-Notification-Id"] != result.NotificationID {
		t.Fatalf("邮件应带幂等通知号头, got=%q", sent.Headers["X-Notification-Id"])
	}
}

// TestMailChannelWithoutRecipients 缺收件人是该通道的失败，不影响其他通道。
func TestMailChannelWithoutRecipients(t *testing.T) {
	d := New(NewMailChannel(mailer.NewMemorySender()), NewNamedMemoryChannel(ChannelInbox))
	result := d.Send(context.Background(), Message{Subject: "无收件人", Body: "b"})
	if result.ChannelResults[ChannelMail] == nil {
		t.Fatal("缺收件人应记为邮件通道失败")
	}
	if result.ChannelResults[ChannelInbox] != nil {
		t.Fatal("站内信通道不受邮件失败影响")
	}
}

// TestWebhookChannelPostsSignedJSON 投递 JSON 载荷并带 HMAC 签名。
func TestWebhookChannelPostsSignedJSON(t *testing.T) {
	const secret = "s3cr3t"
	var (
		gotHeader string
		gotSig    string
		gotBody   map[string]any
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Notification-Id")
		gotSig = r.Header.Get("X-Notification-Signature")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)

		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(raw)
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if gotSig != want {
			t.Errorf("签名不符: got=%s want=%s", gotSig, want)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// 本地环回桩服务：显式放开私网，仅测试用。
	d := New(NewWebhookChannel(server.URL, WithWebhookSecret(secret), WithWebhookAllowPrivateNet()))
	result := d.Send(context.Background(), Message{Subject: "事件", Body: "内容", Data: map[string]any{"order": "o-1"}})
	if !result.OK() {
		t.Fatalf("webhook 应投递成功: %v", result.Err())
	}
	if gotHeader != result.NotificationID {
		t.Fatalf("请求头通知号不符: %s != %s", gotHeader, result.NotificationID)
	}
	if gotBody["id"] != result.NotificationID || gotBody["channel"] != ChannelWebhook {
		t.Fatalf("载荷不符: %+v", gotBody)
	}
}

// TestWebhookChannelNon2xxFails 非 2xx 记为通道失败并带状态码。
func TestWebhookChannelNon2xxFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer server.Close()

	// 本地环回桩服务：显式放开私网，仅测试用。
	d := New(NewWebhookChannel(server.URL, WithWebhookAllowPrivateNet()))
	result := d.Send(context.Background(), Message{Subject: "s", Body: "b"})
	err := result.ChannelResults[ChannelWebhook]
	if err == nil {
		t.Fatal("502 应记为失败")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("错误应带状态码与响应片段, got=%v", err)
	}
}

// TestInboxChannelDedupesByID 站内信按通知号幂等落库。
func TestInboxChannelDedupesByID(t *testing.T) {
	inbox := NewMemoryInbox()
	d := New(NewInboxChannel(inbox))
	msg := Message{Subject: "提醒", Body: "b"}

	first := d.Send(context.Background(), msg)
	second := d.Send(context.Background(), msg)
	if !first.OK() || !second.OK() {
		t.Fatalf("站内信应成功: %v / %v", first.Err(), second.Err())
	}
	if first.NotificationID != second.NotificationID {
		t.Fatal("同一内容应得到同一通知号")
	}
	if inbox.Count() != 1 {
		t.Fatalf("同一通知号只应落一条, got=%d", inbox.Count())
	}
}

// TestChannelPanicIsolated 通道 panic 只影响自己，其他通道照常投递。
func TestChannelPanicIsolated(t *testing.T) {
	d := New(panicChannel{}, NewNamedMemoryChannel(ChannelMail))
	result := d.Send(context.Background(), Message{Subject: "s", Body: "b"})
	if result.ChannelResults["panic"] == nil {
		t.Fatal("panic 通道应记为失败")
	}
	if result.ChannelResults[ChannelMail] != nil {
		t.Fatal("其他通道不应被 panic 连坐")
	}
}

// TestSendWithoutChannels 无通道时返回空结果而不是 panic。
func TestSendWithoutChannels(t *testing.T) {
	d := New()
	result := d.Send(context.Background(), Message{Subject: "s"})
	if len(result.ChannelResults) != 0 || result.NotificationID == "" {
		t.Fatalf("无通道结果不符: %+v", result)
	}
}

// TestConcurrentSendIsRaceFree 并发发送与注册必须无竞态。
func TestConcurrentSendIsRaceFree(t *testing.T) {
	d := New(NewNamedMemoryChannel(ChannelMail))
	var wg sync.WaitGroup
	var okCount atomic.Int64
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := d.Send(context.Background(), Message{Subject: "s", Body: string(rune('a' + i%26))})
			if r.OK() {
				okCount.Add(1)
			}
			d.Register(NewNamedMemoryChannel(ChannelWebhook))
		}(i)
	}
	wg.Wait()
	if okCount.Load() != 64 {
		t.Fatalf("并发发送应全部成功, got=%d", okCount.Load())
	}
	if channels := d.Channels(); len(channels) != 2 {
		t.Fatalf("重复注册同名通道不应膨胀通道表, got=%v", channels)
	}
}

// TestFixedClockRecordsSentAt 注入时钟后 SentAt 可确定。
func TestFixedClockRecordsSentAt(t *testing.T) {
	fixed := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	d := NewWithOptions([]Option{WithClock(func() time.Time { return fixed })}, NewNamedMemoryChannel(ChannelMail))
	result := d.Send(context.Background(), Message{Subject: "s"})
	if !result.SentAt.Equal(fixed) {
		t.Fatalf("SentAt 应为注入时刻, got=%v", result.SentAt)
	}
}

// TestWebhookChannelDefaultRejectsPrivateTargets 默认配置下环回、私网与云元数据地址在拨号层被拒。
func TestWebhookChannelDefaultRejectsPrivateTargets(t *testing.T) {
	cases := map[string]string{
		"环回":   "http://127.0.0.1:18080/hook",
		"私网":   "http://10.1.2.3/hook",
		"云元数据": "http://169.254.169.254/latest/meta-data/",
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			d := New(NewWebhookChannel(target))
			start := time.Now()
			result := d.Send(context.Background(), Message{Subject: "s", Body: "b"})

			err := result.ChannelResults[ChannelWebhook]
			if err == nil {
				t.Fatalf("%s 在默认配置下应被拒", target)
			}
			if !errors.Is(err, ErrWebhookBlocked) {
				t.Fatalf("错误应归属安全拦截, got=%v", err)
			}
			if !errors.Is(err, ssrf.ErrForbidden) {
				t.Fatalf("错误应可穿透到 ssrf.ErrForbidden, got=%v", err)
			}
			t.Logf("%s 被拦: %v", target, err)
			if elapsed := time.Since(start); elapsed > 5*time.Second {
				t.Fatalf("拦截应在拨号阶段立即发生, 实际耗时 %s", elapsed)
			}
		})
	}
}

// TestWebhookChannelPublicTargetDelivers 可注入替身模拟公网端点，载荷、请求头与签名照旧投递。
func TestWebhookChannelPublicTargetDelivers(t *testing.T) {
	const secret = "s3cr3t"
	mux := http.NewServeMux()
	mux.HandleFunc("/hook", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	fake := httpclient.NewFakeClient(mux)
	defer fake.Close()

	d := New(NewWebhookChannel(fake.URL("/hook"), WithWebhookClient(fake.Client), WithWebhookSecret(secret)))
	result := d.Send(context.Background(), Message{Subject: "事件", Body: "内容"})
	if !result.OK() {
		t.Fatalf("公网替身应投递成功: %v", result.Err())
	}
	if fake.Count() != 1 {
		t.Fatalf("应恰好投递一次, got=%d", fake.Count())
	}
	got, ok := fake.LastRequest()
	if !ok {
		t.Fatal("替身应记录到出站请求")
	}
	if got.Method != http.MethodPost || got.URL != fake.URL("/hook") {
		t.Fatalf("投递形状不符: %s %s", got.Method, got.URL)
	}
	if ct := got.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type 不符: %s", ct)
	}
	if sig := got.Header.Get("X-Notification-Signature"); !strings.HasPrefix(sig, "sha256=") {
		t.Fatalf("缺签名头: %q", sig)
	}
}

// TestWebhookChannelRejectsRedirectToPrivate 首跳公网、302 指向内网时，每一跳重定向都重新校验。
func TestWebhookChannelRejectsRedirectToPrivate(t *testing.T) {
	client := httpclient.New(httpclient.Config{
		Timeout:   5 * time.Second,
		Transport: redirectTransport{location: "http://127.0.0.1:18080/steal"},
	})
	d := New(NewWebhookChannel("http://203.0.113.10/hook", WithWebhookClient(client)))
	result := d.Send(context.Background(), Message{Subject: "s", Body: "b"})

	err := result.ChannelResults[ChannelWebhook]
	if err == nil {
		t.Fatal("重定向到内网应被拒")
	}
	if !errors.Is(err, ErrWebhookBlocked) || !errors.Is(err, ssrf.ErrForbidden) {
		t.Fatalf("错误应穿透到 ssrf.ErrForbidden, got=%v", err)
	}
	t.Logf("重定向被拦: %v", err)
}

// redirectTransport 用固定 302 模拟「首跳公网」，全程不出网。
type redirectTransport struct{ location string }

func (t redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "203.0.113.10" {
		return nil, errors.New("测试传输只服务首跳公网地址")
	}
	return &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": []string{t.location}},
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}, nil
}

type panicChannel struct{}

func (panicChannel) Name() string { return "panic" }

func (panicChannel) Send(context.Context, Notification) error { panic("通道内部崩溃") }
