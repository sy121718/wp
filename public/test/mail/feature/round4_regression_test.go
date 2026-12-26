package feature

import (
	"go_wp/pkg/pagination"
	"context"
	"errors"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/facing"
)

// TestScheduledCampaignSnapshotsAudience 定时活动到点必须落快照再展开：
// 不落快照时展开读到空列表，会把活动直接标 sent（第四轮 #1-1）。
func TestScheduledCampaignSnapshotsAudience(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()
	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "sched@example.com", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "sched_snap", Subject: "s", BodyHTML: "<p>x</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"snap1@example.com", "snap2@example.com"} {
		if err := f.m.CreateContact(ctx, &mailmodel.MailContactEntity{
			Email: e, Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
		}); err != nil {
			t.Fatal(err)
		}
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "定时快照", AccountID: acc.ID, TemplateID: tpl.ID, Subject: "s",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ScheduleCampaign(ctx, item.ID, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	enableFeatureQueue(t)
	if _, err := f.svc.LaunchScheduledCampaigns(ctx, time.Now(), 10); err != nil {
		t.Fatal(err)
	}
	rows, err := f.m.ListSnapshotRecipients(ctx, item.ID, 0, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("定时活动到点应固化 2 条受众快照，实际 %d", len(rows))
	}
}

// TestCampaignDispatchCursorUsesSnapshotRowID 快照游标必须是快照行 id：
// 若用 contact.ID 覆盖，删除/跳过行会让游标倒退或跳页（第四轮 #1-2/1-3）。
func TestCampaignDispatchCursorUsesSnapshotRowID(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()
	acc, _ := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "cursor@example.com", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	tpl, _ := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "cursor_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	})
	var ids []uint64
	for _, e := range []string{"cur1@example.com", "cur2@example.com", "cur3@example.com"} {
		c := &mailmodel.MailContactEntity{Email: e, Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed}
		if err := f.m.CreateContact(ctx, c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	item, _ := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "游标", AccountID: acc.ID, TemplateID: tpl.ID, Subject: "s",
	})
	if _, err := f.m.SnapshotRecipients(ctx, item.ID, ids); err != nil {
		t.Fatal(err)
	}
	// 删除中间联系人：快照行仍在，展开要跳过它并继续往后。
	if _, err := f.m.DeleteContactsByIDsTx(ctx, f.db, []uint64{ids[1]}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"status": mailmodel.CampaignStatusSending, "total_count": len(ids),
	}); err != nil {
		t.Fatal(err)
	}
	enableFeatureQueue(t)
	if err := f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: item.ID}); err != nil {
		t.Fatal(err)
	}
	logs, total, err := f.m.ListLogs(ctx, "", mailmodel.LogStatusPending, pagination.ByPage(1, 20))
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Fatalf("删掉 1 人后其余 2 人仍应入队，实际 pending 日志 %d（%v）", total, logs)
	}
	// 快照行状态必须推进：被删联系人记 skipped，已入队的两条不再是 pending。
	pendingRows, _ := f.m.ListSnapshotRecipients(ctx, item.ID, 0, []string{"pending"}, 10)
	if len(pendingRows) != 0 {
		t.Fatalf("展开后不应残留 pending 行，实际 %+v", pendingRows)
	}
	queuedRows, _ := f.m.ListSnapshotRecipients(ctx, item.ID, 0, []string{"queued"}, 10)
	if len(queuedRows) != 2 {
		t.Fatalf("应有两行快照推进为 queued，实际 %d", len(queuedRows))
	}
	skippedRows, _ := f.m.ListSnapshotRecipients(ctx, item.ID, 0, []string{"skipped"}, 10)
	if len(skippedRows) != 1 || skippedRows[0].ContactID != ids[1] {
		t.Fatalf("被删联系人的快照行应记 skipped，实际 %+v", skippedRows)
	}
}

// TestCampaignRenderMissingVarsLeavesBlank 活动发送缺变量留空，不输出 <no value>（第四轮 #5）。
func TestCampaignRenderMissingVarsLeavesBlank(t *testing.T) {
	subj, html, text, missing, err := mailservice.RenderTemplateLenient(
		"Hi {{.name}}", "<p>{{.name}} / {{.city}}</p>", "{{.name}}", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if subj != "Hi " || html != "<p> / </p>" || text != "" {
		t.Fatalf("缺变量应渲染为空，实际 subj=%q html=%q text=%q", subj, html, text)
	}
	for _, out := range []string{subj, html, text} {
		if containsNoValue(out) {
			t.Fatalf("输出不应包含 <no value>：%q", out)
		}
	}
	if len(missing) != 2 {
		t.Fatalf("应报告 2 个缺失键，实际 %v", missing)
	}
}

func containsNoValue(s string) bool {
	const marker = "<no value>"
	return len(s) >= len(marker) && (indexOf(s, marker) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// TestGDPRHashSuppressionBlocksResend GDPR 删除后同一地址必须被哈希抑制拦截（第四轮 #2）。
func TestGDPRHashSuppressionBlocksResend(t *testing.T) {
	f := newFixture(t, "test-secret")
	if f == nil {
		return
	}
	ctx := context.Background()
	contact := &mailmodel.MailContactEntity{
		Email: "erase-me@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EraseContactData(ctx, contact.ID, "1", "tester"); err != nil {
		t.Fatal(err)
	}
	// 批量抑制查询（活动分发走这条）必须命中哈希行并映射回明文。
	blocked, err := f.m.SuppressedEmailsByPurpose(ctx, []string{"erase-me@example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !blocked["erase-me@example.com"] {
		t.Fatalf("哈希抑制行必须映射回请求的明文邮箱，实际 %v", blocked)
	}
	if suppressed, _ := f.m.IsSuppressed(ctx, "erase-me@example.com"); !suppressed {
		t.Fatal("IsSuppressed 也必须命中哈希抑制")
	}
	// GDPR 删除必须落追加式审计并带操作人，不能只打文本日志。
	var audits []mailmodel.MailGDPRAuditEntity
	if err := f.db.WithContext(ctx).Where("module = ? AND setting_key = ?", "mail", "gdpr.contact_erase").
		Find(&audits).Error; err != nil {
		t.Fatal(err)
	}
	if len(audits) != 1 || audits[0].OperatorID != "1" || audits[0].OperatorName != "tester" {
		t.Fatalf("应有一条带操作人的删除审计，实际 %+v", audits)
	}
}

// TestTokenPurposeCannotBeReused 跨用途 token 互用必须失败（第四轮 #11）。
func TestTokenPurposeCannotBeReused(t *testing.T) {
	f := newFixture(t, "test-secret")
	if f == nil {
		return
	}
	ctx := context.Background()
	contact := &mailmodel.MailContactEntity{
		Email: "purpose@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	openTok, _ := f.svc.SignTrackToken(maildto.TrackPayload{
		LogID: 1, CampaignID: 2, ContactID: contact.ID, Purpose: maildto.TrackPurposeOpen,
	})
	if _, err := f.svc.UnsubscribeByToken(ctx, openTok, "", ""); err == nil {
		t.Fatal("open token 不得用于退订")
	}
	if _, err := f.svc.PreferenceCenter(ctx, openTok); err == nil {
		t.Fatal("open token 不得用于偏好中心")
	}
	prefTok, _ := f.svc.SignTrackToken(maildto.TrackPayload{ContactID: contact.ID, Purpose: maildto.TrackPurposePreference})
	if _, err := f.svc.UnsubscribeByToken(ctx, prefTok, "", ""); err == nil {
		t.Fatal("偏好中心 token 不得用于退订")
	}
	// 正确用途仍然可用。
	unsubTok, _ := f.svc.SignTrackToken(maildto.TrackPayload{ContactID: contact.ID, Purpose: maildto.TrackPurposeUnsubscribe})
	if _, err := f.svc.UnsubscribeByToken(ctx, unsubTok, "", ""); err != nil {
		t.Fatalf("退订 token 应可用: %v", err)
	}
}

// TestPreferenceAddToNewListUpserts 偏好中心勾选此前未加入的列表必须落库（第四轮 #12-1）。
func TestPreferenceAddToNewListUpserts(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	first, _ := f.svc.SaveList(ctx, &maildto.SaveListReq{Name: "列表一", IsPublic: true})
	second, _ := f.svc.SaveList(ctx, &maildto.SaveListReq{Name: "列表二", IsPublic: true})
	if _, err := subscribeWithCaptcha(t, f, "picker@example.com", first.ID); err != nil {
		t.Fatal(err)
	}
	contact, _ := f.m.GetContactByEmail(ctx, "picker@example.com")
	token, _ := f.svc.SignTrackToken(maildto.TrackPayload{ContactID: contact.ID, Purpose: maildto.TrackPurposePreference})
	// 新勾选第二个列表（此前没有成员行）：纯 UPDATE 影响 0 行，必须 Upsert。
	if err := f.svc.UpdatePreferences(ctx, token, []uint64{first.ID, second.ID}, "subscribe"); err != nil {
		t.Fatal(err)
	}
	member, err := f.m.GetListMember(ctx, second.ID, contact.ID)
	if err != nil {
		t.Fatalf("新勾选的列表应有成员行: %v", err)
	}
	if member.Status != mailmodel.ListMemberStatusActive {
		t.Fatalf("新勾选列表成员应为 active，实际 %s", member.Status)
	}
}

// TestSubscribeCaptchaErrorKeepsBusinessCode 公共订阅验证码错误必须保留 mailCaptchaBad 的
// HTTP 状态（400）与可区分文案，不得被压成通用 invalidParam。
func TestSubscribeCaptchaErrorKeepsBusinessCode(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	list, err := f.svc.SaveList(context.Background(), &maildto.SaveListReq{Name: "验证码列表", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	_, serr := f.svc.Subscribe(context.Background(), &maildto.SubscribeReq{
		Email: "nocap@example.com", ListID: list.ID,
	})
	if !errors.Is(serr, mailenums.Err(mailenums.ErrCaptchaInvalid)) {
		t.Fatalf("缺验证码应返回 mailCaptchaBad，实际 %v", serr)
	}
	if status, ok := facing.StatusOf(serr); !ok || status != 400 {
		t.Fatalf("mailCaptchaBad 应声明 400，实际 %v %v", status, ok)
	}
}
