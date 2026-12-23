package feature

import (
	"context"
	"go_wp/pkg/queue"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
)

// TestABCampaignDispatchUsesVariantsAndSelectsWinner 校验 A/B 活动按分桶选变体、
// 累计变体入队数，并在到点后选出胜者。
func TestABCampaignDispatchUsesVariantsAndSelectsWinner(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()
	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "news@example.com", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "ab_tpl", Subject: "基线主题", BodyHTML: "<p>hi</p>",
	}); err != nil {
		t.Fatal(err)
	}
	tpls, _ := f.m.ListTemplates(ctx, "ab_tpl")
	tplID := tpls[0].ID
	for _, e := range []string{"ab1@example.com", "ab2@example.com", "ab3@example.com"} {
		if err := f.m.CreateContact(ctx, &mailmodel.MailContactEntity{
			Email: e, Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
		}); err != nil {
			t.Fatal(err)
		}
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "AB 活动", AccountID: acc.ID, TemplateID: tplID, Subject: "AB 主题",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 开启 A/B：100% 样本、两变体、自动选胜者。
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"ab_enabled": true, "ab_sample_pct": 50, "ab_wait_hours": 0, "ab_metric": "open", "ab_auto_winner": true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.CreateVariant(ctx, &mailmodel.MailCampaignVariantEntity{CampaignID: item.ID, Label: "A", Subject: "主题 A", TemplateID: &tplID}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.CreateVariant(ctx, &mailmodel.MailCampaignVariantEntity{CampaignID: item.ID, Label: "B", Subject: "主题 B", TemplateID: &tplID}); err != nil {
		t.Fatal(err)
	}

	contacts, _ := f.m.ListContactsByCondition(ctx, "", nil, 0, 100)
	ids := make([]uint64, 0, len(contacts))
	for _, c := range contacts {
		ids = append(ids, c.ID)
	}
	if _, err := f.m.SnapshotRecipients(ctx, item.ID, ids); err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"status": mailmodel.CampaignStatusSending, "total_count": len(ids), "started_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	queue.UseMemory(t)
	if err := f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: item.ID}); err != nil {
		t.Fatalf("展开失败: %v", err)
	}
	variants, _ := f.m.ListVariants(ctx, item.ID)
	totalSent := 0
	for _, v := range variants {
		totalSent += v.SentCount
	}
	// 样本比例 50%：只有样本内收件人命中变体，入队数应处于 (0, 收件人数] 之间。
	if totalSent == 0 || totalSent > len(ids) {
		t.Fatalf("变体入队数应在 1..%d 之间，实际 %d", len(ids), totalSent)
	}
	// 到点选胜者（wait=0，立即）。
	if _, err := f.svc.SelectABWinner(ctx, item.ID); err != nil {
		t.Fatalf("选胜者失败: %v", err)
	}
	variants, _ = f.m.ListVariants(ctx, item.ID)
	winners := 0
	for _, v := range variants {
		if v.IsWinner {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("应恰好一个变体被标记为胜者，实际 %d", winners)
	}
}
