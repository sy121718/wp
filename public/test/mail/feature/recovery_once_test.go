package feature

import (
	"context"
	"github.com/google/uuid"
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	"strings"
	"testing"
)

func TestRecoveryMailOnceUsesMarketingAndRechecksSuppression(t *testing.T) {
	f := newAccountFixture(t)
	srv := startFakeSMTP(t)
	ctx := context.Background()
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.test")
	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{Name: "隔离营销", Purpose: mailmodel.AccountPurposeMarketing, FromEmail: "marketing@example.com", Host: "127.0.0.1", Port: srv.Port(), Encryption: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{TemplateKey: "recovery-once", Subject: "Recovery {{.name}}", BodyText: "Cart {{.cart_url}}", BodyHTML: "<p>Recover</p>"}); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	in := &mailcontract.RecoveryMailInput{Identity: id, Request: mailcontract.SendTemplateReq{TemplateKey: "recovery-once", To: "buyer@example.com", Vars: map[string]any{"name": "Alice", "cart_url": "https://shop.example.test/cart"}}}
	out, err := f.svc.SendRecoveryEmailOnce(ctx, in)
	if err != nil || out.State != "accepted" {
		t.Fatalf("未真实被fake SMTP接收: %+v %v", out, err)
	}
	raw := srv.LastMessage()
	if !strings.Contains(raw, "List-Unsubscribe:") || !strings.Contains(raw, "recovery-"+id+"@go-wp.invalid") {
		t.Fatalf("营销头或持久身份未发出: %s", raw)
	}
	if err := f.m.AddSuppression(ctx, &mailmodel.MailSuppressionEntity{Email: in.Request.To, Reason: mailmodel.SuppressionReasonUnsubscribe}); err != nil {
		t.Fatal(err)
	}
	in.Identity = uuid.NewString()
	out, err = f.svc.SendRecoveryEmailOnce(ctx, in)
	if err != nil || out.State != "suppressed" || len(srv.Recipients()) != 1 {
		t.Fatalf("退订后仍发信: %+v %v rcpt=%v", out, err, srv.Recipients())
	}
	var log mailmodel.MailLogEntity
	if err := f.db.Where("account_id=?", acc.ID).Take(&log).Error; err != nil || log.Status != mailmodel.LogStatusSent || log.SentAt == nil {
		t.Fatalf("实际邮件日志状态错误: %+v %v", log, err)
	}
}

func TestRecoveryMailUnknownKeepsUnknownLog(t *testing.T) {
	f := newAccountFixture(t)
	srv := startFakeSMTP(t)
	srv.mu.Lock()
	srv.dropAfterData = true
	srv.mu.Unlock()
	ctx := context.Background()
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.test")
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{Name: "隔离未知结果", Purpose: mailmodel.AccountPurposeMarketing, FromEmail: "marketing@example.com", Host: "127.0.0.1", Port: srv.Port(), Encryption: "none"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{TemplateKey: "recovery-unknown", Subject: "Unknown", BodyText: "Isolated test"}); err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.SendRecoveryEmailOnce(ctx, &mailcontract.RecoveryMailInput{Identity: uuid.NewString(), Request: mailcontract.SendTemplateReq{TemplateKey: "recovery-unknown", To: "unknown@example.com"}})
	if err == nil || out.State != "unknown" || out.Retryable {
		t.Fatalf("DATA后断线没有保留未知事实: %+v %v", out, err)
	}
	var log mailmodel.MailLogEntity
	if err := f.db.Where("to_email=?", "unknown@example.com").Take(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.Status != mailmodel.LogStatusUnknown || log.SentAt != nil || log.ErrorKind == nil || *log.ErrorKind != "delivery_unknown" {
		t.Fatalf("邮件日志把未知误写为失败/成功: %+v", log)
	}
}
