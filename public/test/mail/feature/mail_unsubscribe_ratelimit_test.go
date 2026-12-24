package feature

import (
	"context"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailrender "go_wp/internal/module/mail/render"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/queue"
)

func TestUnsubscribeByTokenFallsBackToLogRecipient(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	const targetEmail = "fallback-unsub@example.com"
	if err := f.m.CreateContact(ctx, &mailmodel.MailContactEntity{
		Email:  targetEmail,
		Source: mailmodel.ContactSourceImport,
		Status: mailmodel.ContactStatusSubscribed,
	}); err != nil {
		t.Fatal(err)
	}

	logRow := &mailmodel.MailLogEntity{
		ToEmail: targetEmail,
		Status:  mailmodel.LogStatusSent,
	}
	if err := f.m.CreateLog(ctx, logRow); err != nil {
		t.Fatal(err)
	}

	token, err := f.svc.SignTrackToken(maildto.TrackPayload{
		Purpose:   maildto.TrackPurposeUnsubscribe,
		ContactID: 0,
		LogID:     logRow.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	email, err := f.svc.UnsubscribeByToken(ctx, token, "127.0.0.1", "test-ua")
	if err != nil {
		t.Fatalf("UnsubscribeByToken fallback failed: %v", err)
	}
	if email != targetEmail {
		t.Fatalf("expected %q, got %q", targetEmail, email)
	}

	blocked, err := f.m.SuppressedEmailsByPurpose(ctx, []string{targetEmail}, []string{
		mailmodel.SuppressionReasonUnsubscribe,
		mailmodel.SuppressionReasonHardBounce,
		mailmodel.SuppressionReasonComplaint,
		mailmodel.SuppressionReasonManual,
	})
	if err != nil || !blocked[targetEmail] {
		t.Fatalf("expected %s suppressed, got blocked=%v err=%v", targetEmail, blocked, err)
	}
	contact, err := f.m.GetContactByEmail(ctx, targetEmail)
	if err != nil || contact == nil || contact.Status != mailmodel.ContactStatusUnsubscribed {
		t.Fatalf("expected contact status unsubscribed, got %+v err=%v", contact, err)
	}
}

func TestQueuedNonCampaignMarketingSendEnforcesDailyLimit(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	srv := startFakeSMTP(t)
	ctx := context.Background()
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")

	enableWorkerQueue(t, f)
	linkTestSMTPPolicy(mailservice.NewService(f.db, testSecret, mailrender.Renderer{})).RegisterSendTaskHandlers()
	if !queue.IsInited() {
		t.Skip("队列未初始化，跳过")
	}

	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name:       "非活动营销限额账号",
		Purpose:    mailmodel.AccountPurposeMarketing,
		FromEmail:  "mkt@example.com",
		Host:       "127.0.0.1",
		Port:       srv.Port(),
		Encryption: "none",
		Password:   "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateAccountFields(ctx, acc.ID, map[string]any{"daily_limit": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "mkt_limit_tpl",
		Subject:     "Promo {{.Name}}",
		BodyHTML:    "<p>hello</p>",
	}); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	if err := f.m.CreateLog(ctx, &mailmodel.MailLogEntity{
		AccountID: &acc.ID,
		ToEmail:   "prior-sent@example.com",
		Status:    mailmodel.LogStatusSent,
		SentAt:    &now,
	}); err != nil {
		t.Fatal(err)
	}

	res, err := f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "mkt_limit_tpl",
		To:          "blocked-mkt@example.com",
		Vars:        map[string]any{"Name": "Tester"},
		AccountID:   acc.ID,
		Purpose:     string(mailservice.SendPurposeMarketing),
		CampaignID:  0,
	})
	if err != nil {
		t.Fatalf("SendTemplate failed: %v", err)
	}
	if res == nil || !res.Queued || res.LogID == 0 {
		t.Fatalf("expected queued SendResult with LogID, got %+v", res)
	}

	deadline := time.Now().Add(5 * time.Second)
	var finalLog *mailmodel.MailLogEntity
	for time.Now().Before(deadline) {
		got, lerr := f.m.GetLog(ctx, res.LogID)
		if lerr == nil && got != nil && got.Status != mailmodel.LogStatusPending {
			finalLog = got
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if finalLog == nil {
		t.Fatal("worker did not process non-campaign marketing send log within 5s")
	}
	if finalLog.Status != mailmodel.LogStatusFailed || finalLog.ErrorKind == nil || *finalLog.ErrorKind != mailservice.RiskReasonDailyLimit {
		t.Fatalf("expected failed log with ErrorKind=%s, got status=%s error_kind=%v", mailservice.RiskReasonDailyLimit, finalLog.Status, finalLog.ErrorKind)
	}
	if msg := srv.LastMessage(); msg != "" {
		t.Fatalf("expected no SMTP delivery when daily limit exceeded, got %q", msg)
	}
}
