package feature

import (
	"strings"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/queue"
)

func localMailAccount(t *testing.T, f *fixture, purpose string) *maildto.AccountItem {
	t.Helper()
	acc, err := f.svc.CreateAccount(t.Context(), &maildto.SaveAccountReq{Name: "测试账号", Purpose: purpose, FromEmail: "sender@example.org", Host: "127.0.0.1", Port: 1, Password: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	return acc
}

func TestMailSeedBodiesAndPausedDefault(t *testing.T) {
	f := newAccountFixture(t)
	ctx := t.Context()
	q := queue.UseMemory(t)
	old := localMailAccount(t, f, mailmodel.AccountPurposeTransactional)
	if err := f.m.PauseAccount(ctx, old.ID, "test", time.Now()); err != nil {
		t.Fatal(err)
	}
	active := localMailAccount(t, f, mailmodel.AccountPurposeTransactional)
	if active.IsDefault {
		t.Fatal("暂停账号仍占默认位置")
	}
	rows, err := f.m.ListTemplates(ctx, "")
	if err != nil || len(rows) == 0 {
		t.Fatal(err)
	}
	count := 0
	for _, row := range rows {
		if !row.IsSystem {
			continue
		}
		count++
		vars := map[string]any{"confirmUrl": "https://example.org/confirm?x=1&y=2", "listName": "A&B"}
		if _, err = f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{TemplateKey: row.TemplateKey, Locale: row.Locale, To: "recipient@example.org", Vars: vars}); err != nil {
			t.Fatalf("%s: %v", row.TemplateKey, err)
		}
		recs := q.Records()
		if len(recs) != count {
			t.Fatalf("模板 %s 未入队", row.TemplateKey)
		}
		var msg mailservice.MailSendPayload
		if err = json.Unmarshal(recs[count-1].Payload, &msg); err != nil || msg.AccountID != active.ID || strings.TrimSpace(msg.HTML) == "" || strings.TrimSpace(msg.Text) == "" {
			t.Fatalf("模板 %s %v %+v", row.TemplateKey, err, msg)
		}
		if row.TemplateKey == "optin_confirm" && (!strings.Contains(msg.HTML, "https://example.org/confirm?x=1&amp;y=2") || !strings.Contains(msg.Text, "https://example.org/confirm?x=1&y=2")) {
			t.Fatal(msg)
		}
	}
	if count < 5 {
		t.Fatal(count)
	}
}

func TestMailResubscribePreservesHardSuppression(t *testing.T) {
	f := newAccountFixture(t)
	ctx := t.Context()
	queue.UseMemory(t)
	list, err := f.svc.SaveList(ctx, &maildto.SaveListReq{Name: "测试", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{mailmodel.SuppressionReasonHardBounce, mailmodel.SuppressionReasonComplaint, mailmodel.SuppressionReasonManual} {
		email := reason + "@example.org"
		if _, err = subscribeWithCaptcha(t, f, email, list.ID); err != nil {
			t.Fatal(err)
		}
		if err = f.svc.UnsubscribeAll(ctx, email, "test"); err != nil {
			t.Fatal(err)
		}
		if reason != mailmodel.SuppressionReasonManual {
			if err = f.m.AddSuppression(ctx, &mailmodel.MailSuppressionEntity{Email: strings.ToUpper(email), Reason: reason}); err != nil {
				t.Fatal(err)
			}
			if err = f.svc.UnsubscribeAll(ctx, email, "again"); err != nil {
				t.Fatal(err)
			}
			got, err := f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{TemplateKey: "welcome", To: email})
			if err != nil || !got.Suppressed {
				t.Fatalf("%s %v %+v", reason, err, got)
			}
		} else {
			if err = f.m.AddSuppression(ctx, &mailmodel.MailSuppressionEntity{Email: mailmodel.HashEmailForSuppression(email), Reason: reason}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = subscribeWithCaptcha(t, f, email, list.ID); err == nil {
			t.Fatal("重订阅不应解除强抑制")
		}
		row, err := f.m.GetContactByEmail(ctx, email)
		if err != nil || row.Status == mailmodel.ContactStatusSubscribed {
			t.Fatal(row, err)
		}
		member, err := f.m.GetListMember(ctx, list.ID, row.ID)
		if err != nil || member.Status != mailmodel.ListMemberStatusUnsubscribed {
			t.Fatal(member, err)
		}
	}
}

func TestMailReactivationRequiresCurrentConsent(t *testing.T) {
	ctx := t.Context()
	f := newAccountFixture(t)
	queue.UseMemory(t)
	const email = "again@example.org"
	for _, mode := range []string{"single", "double", "preference", "admin"} {
		list, err := f.svc.SaveList(ctx, &maildto.SaveListReq{Name: mode, IsPublic: true, DoubleOptIn: mode == "double"})
		if err != nil {
			t.Fatal(err)
		}
		if mode == "single" {
			if _, err = subscribeWithCaptcha(t, f, email, list.ID); err != nil {
				t.Fatal(err)
			}
		}
		row, err := f.m.GetContactByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if err = f.svc.UnsubscribeAll(ctx, email, "test"); err != nil {
			t.Fatal(err)
		}
		switch mode {
		case "single", "double":
			if _, err = subscribeWithCaptcha(t, f, email, list.ID); err != nil {
				t.Fatal(err)
			}
			if mode == "double" {
				if blocked, err := f.m.IsSuppressed(ctx, email); err != nil || !blocked {
					t.Fatal("未确认就移除了抑制")
				}
				token, err := f.svc.SignTrackToken(maildto.TrackPayload{ContactID: row.ID, CampaignID: list.ID, Purpose: maildto.TrackPurposeOptIn})
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.svc.ConfirmDoubleOptIn(ctx, token); err != nil {
					t.Fatal(err)
				}
				if _, err = f.svc.ConfirmDoubleOptIn(ctx, token); err == nil {
					t.Fatal("重复确认不得覆盖当前状态")
				}
			}
		case "preference":
			token, err := f.svc.SignTrackToken(maildto.TrackPayload{ContactID: row.ID, Purpose: maildto.TrackPurposePreference})
			if err != nil {
				t.Fatal(err)
			}
			if err = f.svc.UpdatePreferences(ctx, token, []uint64{list.ID}, "save"); err != nil {
				t.Fatal(err)
			}
		case "admin":
			if err = f.svc.UpdateContactStatus(ctx, &maildto.UpdateContactStatusReq{ID: row.ID, Status: mailmodel.ContactStatusSubscribed, Note: "consent"}); err != nil {
				t.Fatal(err)
			}
		}
		if blocked, err := f.m.IsSuppressed(ctx, email); err != nil || blocked {
			t.Fatal(mode, err)
		}
		row, err = f.m.GetContact(ctx, row.ID)
		if err != nil || row.Status != mailmodel.ContactStatusSubscribed {
			t.Fatal(row, err)
		}
	}
}

func TestAutomationMarketingAndDeferredSuppression(t *testing.T) {
	f := newAccountFixture(t)
	ctx := t.Context()
	t.Setenv("WP_SITE_BASE_URL", "https://example.org")
	q := queue.UseMemory(t)
	localMailAccount(t, f, mailmodel.AccountPurposeTransactional)
	acc := localMailAccount(t, f, mailmodel.AccountPurposeMarketing)
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{TemplateKey: "auto_policy", Subject: "默认", BodyHTML: "<p>{{.name}}</p>", BodyText: "{{.name}}"}); err != nil {
		t.Fatal(err)
	}
	name := "<b>A&B</b>"
	contact := &mailmodel.MailContactEntity{Email: "policy@example.org", Name: &name, Status: mailmodel.ContactStatusSubscribed, Source: mailmodel.ContactSourceImport}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	id := seedAutomation(t, f, "营销", "n1", []map[string]any{newNode("n1", "trigger", nil, "n2"), newNode("n2", "email", map[string]any{"template_key": "auto_policy", "subject": "Hello {{.name}}"}, "n3"), newNode("n3", "end", nil, "")}, mailmodel.TriggerManual)
	if _, err := f.svc.StartRun(ctx, id, contact.ID, mailmodel.TriggerManual); err != nil {
		t.Fatal(err)
	}
	run, err := f.m.ActiveRun(ctx, id, contact.ID)
	if err != nil {
		t.Fatal(err)
	}
	q.Reset()
	if err = f.svc.RunAutomation(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if q.Count(mailservice.TaskMailSend) != 1 {
		t.Fatal(q.Records())
	}
	var msg mailservice.MailSendPayload
	if err = json.Unmarshal(q.Records()[0].Payload, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.AccountID != acc.ID || msg.Purpose != "marketing" || msg.Subject != "Hello "+name || !strings.Contains(msg.HTML, "&lt;b&gt;A&amp;B") || !strings.Contains(msg.HTML, "/_t/u/") || !strings.Contains(msg.Text, "/_t/u/") || msg.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Fatalf("%+v", msg)
	}
	if err = f.svc.UnsubscribeAll(ctx, contact.Email, "test"); err != nil {
		t.Fatal(err)
	}
	f.svc.RegisterSendTaskHandlers()
	if err = q.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	row, err := f.m.GetLog(ctx, msg.LogID)
	if err != nil || row.Status != mailmodel.LogStatusSuppressed {
		t.Fatal(row, err)
	}
}

func TestMailResumeOnlyPausedAccount(t *testing.T) {
	f := newAccountFixture(t)
	ctx := t.Context()
	account := localMailAccount(t, f, mailmodel.AccountPurposeTransactional)
	if err := f.svc.ResumeAccount(ctx, account.ID); err == nil {
		t.Fatal("正常账号不能恢复")
	}
	if err := f.m.PauseAccount(ctx, account.ID, "测试暂停", time.Now()); err != nil {
		t.Fatal(err)
	}
	row, err := f.svc.GetAccount(ctx, account.ID)
	if err != nil || !row.CanResume {
		t.Fatalf("暂停账号应可恢复 %v", err)
	}
	if err := f.svc.ResumeAccount(ctx, account.ID); err != nil {
		t.Fatal(err)
	}
	if changed, err := f.m.ResumeAccount(ctx, account.ID, time.Now()); err != nil || changed {
		t.Fatalf("并发过期恢复不能重复更新 %v", err)
	}
	row, err = f.svc.GetAccount(ctx, account.ID)
	if err != nil || row.CanResume || row.Status != mailmodel.AccountStatusEnabled || row.PauseReason != "" {
		t.Fatalf("恢复后状态错误 %+v %v", row, err)
	}
}
