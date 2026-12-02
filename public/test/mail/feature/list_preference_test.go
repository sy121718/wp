package feature

import (
	"context"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/captcha"
)

// subscribeWithCaptcha 走真实验证码：公共订阅入口要求验证码一次性校验通过。
func subscribeWithCaptcha(t *testing.T, f *fixture, email string, listID uint64) (*maildto.SubscribeResp, error) {
	t.Helper()
	id, code := captcha.Get().Generate()
	return f.svc.Subscribe(context.Background(), &maildto.SubscribeReq{
		Email: email, ListID: listID, CaptchaID: id, Captcha: code,
	})
}

// TestSubscribeDoubleOptInFlow 校验 double opt-in：pending → 确认 → active。
func TestSubscribeDoubleOptInFlow(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	list, err := f.svc.SaveList(ctx, &maildto.SaveListReq{
		Name: "确认列表", DoubleOptIn: true, IsPublic: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := subscribeWithCaptcha(t, f, "opt@example.com", list.ID)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	if res.Status != mailmodel.ListMemberStatusPending {
		t.Fatalf("double opt-in 订阅应为 pending，实际 %s", res.Status)
	}
	contact, err := f.m.GetContactByEmail(ctx, "opt@example.com")
	if err != nil {
		t.Fatal(err)
	}
	member, err := f.m.GetListMember(ctx, list.ID, contact.ID)
	if err != nil {
		t.Fatal(err)
	}
	if member.Status != mailmodel.ListMemberStatusPending {
		t.Fatalf("成员状态应为 pending，实际 %s", member.Status)
	}

	// 确认 token：ContactID=contact, CampaignID=list。
	token, err := f.svc.SignTrackTokenWithTTL(maildto.TrackPayload{ContactID: contact.ID, CampaignID: list.ID, Purpose: "optin"}, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ConfirmDoubleOptIn(ctx, token); err != nil {
		t.Fatalf("确认失败: %v", err)
	}
	member, _ = f.m.GetListMember(ctx, list.ID, contact.ID)
	if member.Status != mailmodel.ListMemberStatusActive {
		t.Fatalf("确认后成员应为 active，实际 %s", member.Status)
	}
}

// TestSubscribeSingleOptInImmediate 校验非 double opt-in 直接 active。
func TestSubscribeSingleOptInImmediate(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	list, err := f.svc.SaveList(ctx, &maildto.SaveListReq{Name: "普通列表", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	res, err := subscribeWithCaptcha(t, f, "now@example.com", list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != mailmodel.ListMemberStatusActive {
		t.Fatalf("普通订阅应直接 active，实际 %s", res.Status)
	}
}

// TestPreferenceCenterUnsubscribeAll 校验偏好中心全部退订 → 状态 + 抑制。
func TestPreferenceCenterUnsubscribeAll(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	list, err := f.svc.SaveList(ctx, &maildto.SaveListReq{Name: "营销列表", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := subscribeWithCaptcha(t, f, "pref@example.com", list.ID); err != nil {
		t.Fatal(err)
	}
	contact, _ := f.m.GetContactByEmail(ctx, "pref@example.com")
	token, err := f.svc.SignTrackToken(maildto.TrackPayload{ContactID: contact.ID, Purpose: maildto.TrackPurposePreference})
	if err != nil {
		t.Fatal(err)
	}
	view, err := f.svc.PreferenceCenter(ctx, token)
	if err != nil {
		t.Fatalf("偏好中心读取失败: %v", err)
	}
	if len(view.Lists) != 1 || view.Lists[0].Status != mailmodel.ListMemberStatusActive {
		t.Fatalf("偏好中心应列出 1 个已订阅列表，实际 %+v", view.Lists)
	}
	if err := f.svc.UpdatePreferences(ctx, token, []uint64{list.ID}, "unsubscribe"); err != nil {
		t.Fatalf("退订失败: %v", err)
	}
	row, _ := f.m.GetContact(ctx, contact.ID)
	if row.Status != mailmodel.ContactStatusUnsubscribed {
		t.Fatalf("全部退订后联系人应为 unsubscribed，实际 %s", row.Status)
	}
	if suppressed, _ := f.m.IsSuppressed(ctx, "pref@example.com"); !suppressed {
		t.Fatal("全部退订必须写抑制名单")
	}
}

// TestGdprExportAndErase 校验导出与彻底删除（删除保留哈希抑制）。
func TestGdprExportAndErase(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	contact := &mailmodel.MailContactEntity{
		Email: "gdpr@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	payload, err := f.svc.ExportContactData(ctx, contact.ID, "1", "tester")
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if len(payload) == 0 {
		t.Fatal("导出内容不应为空")
	}
	if err := f.svc.EraseContactData(ctx, contact.ID, "1", "tester"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := f.m.GetContact(ctx, contact.ID); err == nil {
		t.Fatal("删除后联系人不应还能读到")
	}
	// 删除后不得以明文保留在抑制名单，但按哈希的抑制必须仍然命中：
	// 否则同一地址重新导入后可以再次群发，「彻底删除」的防再发就失效了。
	var plainRows int64
	if err := f.db.WithContext(ctx).Model(&mailmodel.MailSuppressionEntity{}).
		Where("lower(email) = ?", "gdpr@example.com").Count(&plainRows).Error; err != nil {
		t.Fatal(err)
	}
	if plainRows != 0 {
		t.Fatal("抑制名单不应以明文邮箱保留被删除联系人")
	}
	if suppressed, _ := f.m.IsSuppressed(ctx, "gdpr@example.com"); !suppressed {
		t.Fatal("GDPR 删除后同一地址再次导入必须被哈希抑制拦截")
	}
}
