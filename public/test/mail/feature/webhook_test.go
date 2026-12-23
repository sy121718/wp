package feature

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/web"
)

func newWebhookRouter(t *testing.T) (*web.Router, *fixture, string, string) {
	t.Helper()
	f := newAccountFixture(t)
	if f == nil {
		return nil, nil, "", ""
	}
	router := web.New(nil)
	h := mailhttp.NewWebhookHandle(f.svc)
	router.POST("/webhooks/mail/:accountToken", h.Receive)

	const webhookKey = "wh-secret"
	ctx := context.Background()
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "SES 账号", Purpose: mailmodel.AccountPurposeMarketing,
		Provider: "ses", FromEmail: "news@clker.cn",
		SESRegion: "us-east-1", SESAccessKey: "AK", SESSecretKey: "SK",
		WebhookKey: webhookKey,
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := f.svc.ListAccounts(ctx, mailmodel.AccountPurposeMarketing)
	acc, err := f.m.GetAccount(ctx, accs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if acc.WebhookToken == nil || *acc.WebhookToken == "" {
		t.Fatal("账号应有 webhook_token")
	}
	return router, f, *acc.WebhookToken, webhookKey
}

func signWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func postWebhook(router *web.Router, token, secret string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/mail/"+token, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Wp-Mail-Signature", signWebhook(secret, body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func seedSentLog(t *testing.T, f *fixture, email, msgID string) *mailmodel.MailLogEntity {
	t.Helper()
	ctx := context.Background()
	if err := f.m.CreateContact(ctx, &mailmodel.MailContactEntity{
		Email: email, Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}); err != nil {
		t.Fatal(err)
	}
	acc, err := f.m.DefaultAccount(ctx, mailmodel.AccountPurposeMarketing)
	if err != nil {
		t.Fatal(err)
	}
	id := msgID
	provider := "ses"
	logRow := &mailmodel.MailLogEntity{
		AccountID: &acc.ID, ToEmail: email, Status: mailmodel.LogStatusSent, Provider: &provider, ProviderMsgID: &id,
	}
	if err := f.m.CreateLog(ctx, logRow); err != nil {
		t.Fatal(err)
	}
	return logRow
}

func sessionBody(eventType, msgID, email string, extra map[string]any) []byte {
	payload := map[string]any{
		"eventType": eventType,
		"mail": map[string]any{
			"messageId": msgID, "timestamp": "2026-12-02T00:00:00Z", "destination": []string{email},
		},
	}
	for k, v := range extra {
		payload[k] = v
	}
	inner, _ := json.Marshal(payload)
	env, _ := json.Marshal(map[string]string{"Type": "Notification", "Message": string(inner)})
	return env
}

func TestWebhookDelivered(t *testing.T) {
	router, f, token, secret := newWebhookRouter(t)
	if router == nil {
		return
	}
	logRow := seedSentLog(t, f, "ok@example.com", "msg-1")
	rec := postWebhook(router, token, secret, sessionBody("Delivery", "msg-1", "ok@example.com", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("投递回调应 200，实际 %d", rec.Code)
	}
	got, _ := f.m.GetLog(context.Background(), logRow.ID)
	if got.Status != mailmodel.LogStatusDelivered {
		t.Fatalf("日志状态应为 delivered，实际 %s", got.Status)
	}
	if got.DeliveredAt == nil {
		t.Fatal("应写 delivered_at")
	}
}

func TestWebhookHardBounce(t *testing.T) {
	router, f, token, secret := newWebhookRouter(t)
	if router == nil {
		return
	}
	seedSentLog(t, f, "bad@example.com", "msg-2")
	body := sessionBody("Bounce", "msg-2", "bad@example.com", map[string]any{
		"bounce": map[string]any{
			"bounceType": "Permanent", "bounceSubType": "General",
			"bouncedRecipients": []map[string]string{{"emailAddress": "bad@example.com"}},
		},
	})
	if rec := postWebhook(router, token, secret, body); rec.Code != http.StatusOK {
		t.Fatalf("退信回调应 200，实际 %d", rec.Code)
	}
	ctx := context.Background()
	contact, _ := f.m.GetContactByEmail(ctx, "bad@example.com")
	if contact.Status != mailmodel.ContactStatusBounced {
		t.Fatalf("硬退信后联系人应为 bounced，实际 %s", contact.Status)
	}
	if suppressed, _ := f.m.IsSuppressed(ctx, "bad@example.com"); !suppressed {
		t.Fatal("硬退信必须写抑制名单")
	}
}

func TestWebhookSoftBounceCounts(t *testing.T) {
	router, f, token, secret := newWebhookRouter(t)
	if router == nil {
		return
	}
	row := seedSentLog(t, f, "soft@example.com", "msg-3-a")
	body := sessionBody("Bounce", "msg-3", "soft@example.com", map[string]any{
		"bounce": map[string]any{
			"bounceType": "Transient", "bounceSubType": "General",
			"bouncedRecipients": []map[string]string{{"emailAddress": "soft@example.com"}},
		},
	})
	for i := 0; i < 3; i++ {
		// 事件 ID 需不同，避免幂等去重把第 2/3 次吞掉：这里直接改 messageId 尾部。
		id := "msg-3-" + string(rune('a'+i))
		if i > 0 {
			row.ID = 0
			row.ProviderMsgID = &id
			if err := f.m.CreateLog(context.Background(), row); err != nil {
				t.Fatal(err)
			}
		}
		b := bytesReplace(body, "msg-3", id)
		if rec := postWebhook(router, token, secret, b); rec.Code != http.StatusOK {
			t.Fatalf("软退信回调应 200，实际 %d", rec.Code)
		}
	}
	contact, _ := f.m.GetContactByEmail(context.Background(), "soft@example.com")
	if contact.Status != mailmodel.ContactStatusBounced {
		t.Fatalf("7 天内 3 次软退信应转 bounced，实际 %s（count=%d）", contact.Status, contact.SoftBounceCnt)
	}
}

func TestWebhookComplaint(t *testing.T) {
	router, f, token, secret := newWebhookRouter(t)
	if router == nil {
		return
	}
	seedSentLog(t, f, "angry@example.com", "msg-4")
	body := sessionBody("Complaint", "msg-4", "angry@example.com", map[string]any{
		"complaint": map[string]any{
			"complainedRecipients": []map[string]string{{"emailAddress": "angry@example.com"}},
		},
	})
	if rec := postWebhook(router, token, secret, body); rec.Code != http.StatusOK {
		t.Fatalf("投诉回调应 200，实际 %d", rec.Code)
	}
	ctx := context.Background()
	contact, _ := f.m.GetContactByEmail(ctx, "angry@example.com")
	if contact.Status != mailmodel.ContactStatusComplained {
		t.Fatalf("投诉后联系人应为 complained，实际 %s", contact.Status)
	}
	if suppressed, _ := f.m.IsSuppressed(ctx, "angry@example.com"); !suppressed {
		t.Fatal("投诉必须写抑制名单")
	}
}

func TestWebhookDuplicatePushIdempotent(t *testing.T) {
	router, f, token, secret := newWebhookRouter(t)
	if router == nil {
		return
	}
	seedSentLog(t, f, "dup@example.com", "msg-5")
	body := sessionBody("Bounce", "msg-5", "dup@example.com", map[string]any{
		"bounce": map[string]any{
			"bounceType": "Permanent", "bounceSubType": "General",
			"bouncedRecipients": []map[string]string{{"emailAddress": "dup@example.com"}},
		},
	})
	for i := 0; i < 2; i++ {
		if rec := postWebhook(router, token, secret, body); rec.Code != http.StatusOK {
			t.Fatalf("第 %d 次推送应 200，实际 %d", i+1, rec.Code)
		}
	}
	var n int64
	if err := f.db.Model(&mailmodel.MailProviderEventEntity{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("重复推送应只落一条事件，实际 %d", n)
	}
}

func TestWebhookBadSignatureRejected(t *testing.T) {
	router, f, token, _ := newWebhookRouter(t)
	if router == nil {
		return
	}
	body := sessionBody("Delivery", "msg-6", "x@example.com", nil)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/mail/"+token, strings.NewReader(string(body)))
	req.Header.Set("X-Wp-Mail-Signature", "deadbeef")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("验签失败应 401，实际 %d", rec.Code)
	}
	var n int64
	if err := f.db.Model(&mailmodel.MailProviderEventEntity{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("验签失败不得写库，实际写了 %d 条", n)
	}
}

func bytesReplace(b []byte, from, to string) []byte {
	return []byte(strings.Replace(string(b), from, to, 1))
}

func TestMailWebhookScopedDelivery(t *testing.T) {
	r, f, token, key := newWebhookRouter(t)
	ctx := context.Background()
	const email = "shared@example.com"
	a := seedSentLog(t, f, email, "same-id")
	b, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{Name: "另一个账号", Purpose: mailmodel.AccountPurposeMarketing, Provider: "ses", FromEmail: "other@example.com", SESRegion: "us-east-1", SESAccessKey: "test", SESSecretKey: "test", WebhookKey: "other"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.m.GetAccount(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	post := func(tok, k string, body []byte) {
		t.Helper()
		rec := postWebhook(r, tok, k, body)
		if rec.Code != 200 {
			t.Fatalf("返回状态 %d", rec.Code)
		}
	}
	post(*other.WebhookToken, "other", sessionBody("Complaint", "same-id", email, map[string]any{"complaint": map[string]any{"complainedRecipients": []map[string]string{{"emailAddress": email}}}}))
	if yes, err := f.m.IsSuppressed(ctx, email); err != nil || yes {
		t.Fatalf("错误账号影响了联系人 %v", err)
	}
	foreign := *a
	foreign.ID = 0
	foreign.AccountID = &other.ID
	if err = f.m.CreateLog(ctx, &foreign); err != nil {
		t.Fatal(err)
	}
	body := sessionBody("Delivery", "same-id", email, nil)
	post(token, key, body)
	row, err := f.m.GetLog(ctx, foreign.ID)
	if err != nil || row.Status != mailmodel.LogStatusSent {
		t.Fatalf("误更新其他账号 %v %+v", err, row)
	}
	post(*other.WebhookToken, "other", body)
	post(token, key, body)
	for _, id := range []uint64{a.ID, foreign.ID} {
		row, err = f.m.GetLog(ctx, id)
		if err != nil || row.Status != mailmodel.LogStatusDelivered {
			t.Fatalf("同消息未按账号更新 %v %+v", err, row)
		}
	}
	var n int64
	if err = f.db.Model(&mailmodel.MailProviderEventEntity{}).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("事件 %d %v", n, err)
	}
}

func TestMailWebhookLegacyAndMultiRecipient(t *testing.T) {
	r, f, token, key := newWebhookRouter(t)
	const id = "common"
	a := seedSentLog(t, f, "a@example.org", id)
	b := seedSentLog(t, f, "b@example.org", id)
	if err := f.db.Create(&mailmodel.MailProviderEventEntity{AccountID: *a.AccountID, Provider: "ses", ProviderEventID: id, EventType: "delivered", Email: a.ToEmail, ProviderMsgID: a.ProviderMsgID}).Error; err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"eventType":"Delivery","mail":{"messageId":"common","destination":["a@example.org","b@example.org"]}}`)
	for i := 0; i < 2; i++ {
		if rec := postWebhook(r, token, key, body); rec.Code != 200 {
			t.Fatal(rec.Code)
		}
	}
	row, err := f.m.GetLog(context.Background(), b.ID)
	if err != nil || row.Status != mailmodel.LogStatusDelivered {
		t.Fatalf("第二收件人未投递 %v %+v", err, row)
	}
	var n int64
	if err = f.db.Model(&mailmodel.MailProviderEventEntity{}).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("事件 %d %v", n, err)
	}
}

func TestMailTopicConfiguration(t *testing.T) {
	r, f, token, key := newWebhookRouter(t)
	ctx := context.Background()
	acc, err := f.svc.AccountByWebhookToken(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	arn := "arn:aws:sns:us-east-1:123456789012:mail"
	req := &maildto.SaveAccountReq{ID: acc.ID, Name: "账号", Provider: "ses", FromEmail: "news@example.org", SNSTopicARN: &arn}
	bad := []byte(`{"Type":"SubscriptionConfirmation","SubscribeURL":"https://example.org/"}`)
	if rec := postWebhook(r, token, key, bad); rec.Code != 401 {
		t.Fatal(rec.Code)
	}
	if _, err = f.svc.UpdateAccount(ctx, req); err != nil {
		t.Fatal(err)
	}
	acc, err = f.svc.AccountByWebhookToken(ctx, token)
	if err != nil || acc.SNSTopicARN != arn || acc.WebhookKey != key {
		t.Fatal("修改主题不应覆盖密钥")
	}
	bad = []byte(`{"Type":"Notification","Signature":"x","Message":"{}","TopicArn":"arn:aws:sns:us-east-1:123456789013:mail"}`)
	if rec := postWebhook(r, token, key, bad); rec.Code != 401 {
		t.Fatal("错误主题即使带正确 HMAC 也不可降级")
	}
	for _, arn = range []string{"arn:aws:sns:us-east-1:1:mail", "arn:aws:sns:us-west-1:123456789012:mail", "arn:aws-cn:sns:us-east-1:123456789012:mail"} {
		if _, err = f.svc.UpdateAccount(ctx, req); err == nil {
			t.Fatal("接受错误主题")
		}
	}
	arn = ""
	if _, err = f.svc.UpdateAccount(ctx, req); err != nil {
		t.Fatal(err)
	}
	acc, err = f.svc.AccountByWebhookToken(ctx, token)
	if err != nil || acc.SNSTopicARN != "" {
		t.Fatal("无法撤销主题")
	}
}
