package feature

import (
	"context"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
)

// TestABTestPhaseLeavesRemainderPending A/B 阶段 1 只发样本：
// 样本外收件人保持 pending、活动不得直接置 sent，否则选胜者的补发永远没有受众（第四轮 #9）。
func TestABTestPhaseLeavesRemainderPending(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()
	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "ab2@example.com", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "ab_phase", Subject: "基线", BodyHTML: "<p>hi</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	tplID := tpl.ID
	var ids []uint64
	for _, e := range []string{"ph1@example.com", "ph2@example.com", "ph3@example.com", "ph4@example.com"} {
		c := &mailmodel.MailContactEntity{Email: e, Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed}
		if err := f.m.CreateContact(ctx, c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "AB 两阶段", AccountID: acc.ID, TemplateID: tplID, Subject: "主题",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"ab_enabled": true, "ab_sample_pct": 50, "ab_wait_hours": 0, "ab_metric": "open", "ab_auto_winner": true,
	}); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"A", "B"} {
		if err := f.m.CreateVariant(ctx, &mailmodel.MailCampaignVariantEntity{
			CampaignID: item.ID, Label: label, Subject: "主题" + label, TemplateID: &tplID,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.m.SnapshotRecipients(ctx, item.ID, ids); err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"status": mailmodel.CampaignStatusSending, "total_count": len(ids), "started_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	enableFeatureQueue(t)
	if err := f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{
		CampaignID: item.ID, Phase: mailservice.CampaignPhaseTestForTest,
	}); err != nil {
		t.Fatal(err)
	}
	row, _ := f.m.GetCampaign(ctx, item.ID)
	if row.Status == mailmodel.CampaignStatusSent {
		t.Fatal("A/B 阶段 1 结束后活动不得置 sent（要等选胜者补发）")
	}
	pendingRows, _ := f.m.ListSnapshotRecipients(ctx, item.ID, 0, []string{"pending"}, 100)
	if len(pendingRows) == 0 {
		t.Fatal("A/B 阶段 1 后应仍有 pending 的样本外受众")
	}

	// 选胜者：必须标记胜者并触发补发（队列已启用）。
	if _, err := f.svc.SelectABWinner(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	variants, _ := f.m.ListVariants(ctx, item.ID)
	winners := 0
	for _, v := range variants {
		if v.IsWinner {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("应恰好一个胜者，实际 %d", winners)
	}
}

// TestABVariantCountsBackfilledByEvent 追踪事件必须按日志上的变体归属回填 open/click（第四轮 #9）。
func TestABVariantCountsBackfilledByEvent(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	campaign, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "AB 回填", AccountID: 1, TemplateID: 1, Subject: "s",
	})
	if err != nil {
		t.Fatal(err)
	}
	contact := &mailmodel.MailContactEntity{
		Email: "variant-hit@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	variant := &mailmodel.MailCampaignVariantEntity{CampaignID: campaign.ID, Label: "A", Subject: "A"}
	if err := f.m.CreateVariant(ctx, variant); err != nil {
		t.Fatal(err)
	}
	// 发送日志记录变体归属。
	tplKey := "ab_tpl"
	if err := f.m.CreateLog(ctx, &mailmodel.MailLogEntity{
		ToEmail: contact.Email, Status: mailmodel.LogStatusSent,
		CampaignID: &campaign.ID, ContactID: &contact.ID, VariantID: &variant.ID, TemplateKey: &tplKey,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.BumpVariantOpenClick(ctx, campaign.ID, contact.ID, mailmodel.EventTypeOpen); err != nil {
		t.Fatal(err)
	}
	if err := f.m.BumpVariantOpenClick(ctx, campaign.ID, contact.ID, mailmodel.EventTypeClick); err != nil {
		t.Fatal(err)
	}
	variants, err := f.m.ListVariants(ctx, campaign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(variants) != 1 || variants[0].OpenCount != 1 || variants[0].ClickCount != 1 {
		t.Fatalf("变体 open/click 应按日志归属回填为 1/1，实际 %+v", variants)
	}
}

// TestUnsubscribeTriggersAutomation 真实退订入口（token 退订）必须触发 contact_unsubscribed（第四轮 #10）。
func TestUnsubscribeTriggersAutomation(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	contact := &mailmodel.MailContactEntity{
		Email: "unsub-trigger@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	id := seedAutomationWithParams(t, f, "退订跟进", mailmodel.TriggerContactUnsubscribed, nil)
	token, err := f.svc.SignTrackToken(maildto.TrackPayload{
		ContactID: contact.ID, Purpose: maildto.TrackPurposeUnsubscribe,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UnsubscribeByToken(ctx, token, "", ""); err != nil {
		t.Fatal(err)
	}
	if total := runTotal(t, f, id); total != 1 {
		t.Fatalf("token 退订应触发 1 个自动化实例，实际 %d", total)
	}
}

// TestSegmentJoinScanFiresAutomation 分群加入扫描按水位增量触发 segment_joined（第四轮 #10）。
func TestSegmentJoinScanFiresAutomation(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	seg, err := f.svc.SaveSegment(ctx, &maildto.SaveSegmentReq{
		Name:          "活跃订阅者",
		ConditionJSON: []byte(`{"field":"status","cmp":"eq","value":"subscribed"}`),
	})
	if err != nil {
		t.Fatalf("建分群失败: %v", err)
	}
	id := seedAutomationWithParams(t, f, "入群欢迎", mailmodel.TriggerSegmentJoined,
		map[string]any{"segment_id": seg.ID})
	contact := &mailmodel.MailContactEntity{
		Email: "join-seg@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	fired, err := f.svc.ScanSegmentJoins(ctx, 100)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if fired != 1 {
		t.Fatalf("应触发 1 次分群加入，实际 %d", fired)
	}
	if total := runTotal(t, f, id); total != 1 {
		t.Fatalf("分群加入应启动 1 个自动化实例，实际 %d", total)
	}
	// 水位推进：再扫一次不重复触发。
	if _, err := f.svc.ScanSegmentJoins(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if total := runTotal(t, f, id); total != 1 {
		t.Fatalf("水位推进后不应重复触发，实际 %d", total)
	}
}

// TestABFullPhaseDoesNotResendSample 阶段 2 只补发 pending：样本已 queued 不得重发，
// 且最终活动置 sent（第五轮 #1）。
func TestABFullPhaseDoesNotResendSample(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()
	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "ab3@example.com", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "ab_full", Subject: "基线", BodyHTML: "<p>hi</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	tplID := tpl.ID
	var ids []uint64
	for i := 0; i < 6; i++ {
		c := &mailmodel.MailContactEntity{
			Email:  "full" + string(rune('a'+i)) + "@example.com",
			Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
		}
		if err := f.m.CreateContact(ctx, c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "AB 补发", AccountID: acc.ID, TemplateID: tplID, Subject: "主题",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"ab_enabled": true, "ab_sample_pct": 50, "ab_wait_hours": 0, "ab_metric": "open", "ab_auto_winner": true,
	}); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"A", "B"} {
		if err := f.m.CreateVariant(ctx, &mailmodel.MailCampaignVariantEntity{
			CampaignID: item.ID, Label: label, Subject: "主题" + label, TemplateID: &tplID,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.m.SnapshotRecipients(ctx, item.ID, ids); err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"status": mailmodel.CampaignStatusSending, "total_count": len(ids), "started_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	enableFeatureQueue(t)
	if err := f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{
		CampaignID: item.ID, Phase: mailservice.CampaignPhaseTestForTest,
	}); err != nil {
		t.Fatal(err)
	}
	testQueued, _ := f.m.ListSnapshotRecipients(ctx, item.ID, 0, []string{"queued"}, 100)
	if len(testQueued) == 0 || len(testQueued) >= len(ids) {
		t.Fatalf("阶段 1 应只发部分样本，实际 queued=%d / total=%d", len(testQueued), len(ids))
	}
	testIDs := map[uint64]bool{}
	for _, r := range testQueued {
		testIDs[r.ContactID] = true
	}
	// 阶段 2：胜者已定（直接标记 A 为胜者后补发）。
	variants, _ := f.m.ListVariants(ctx, item.ID)
	if err := f.m.MarkVariantWinner(ctx, item.ID, variants[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{
		CampaignID: item.ID, Phase: mailservice.CampaignPhaseFullForTest,
	}); err != nil {
		t.Fatal(err)
	}
	// 阶段 1 已入队的样本不能多出第二条日志。
	logs, _, err := f.m.ListLogs(ctx, "", "", 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	perContact := map[uint64]int{}
	for _, lg := range logs {
		if lg.ContactID != nil {
			perContact[*lg.ContactID]++
		}
	}
	for cid := range testIDs {
		if perContact[cid] != 1 {
			t.Fatalf("样本收件人 %d 应恰好 1 条日志（阶段 2 不得重发），实际 %d", cid, perContact[cid])
		}
	}
	row, _ := f.m.GetCampaign(ctx, item.ID)
	if row.Status != mailmodel.CampaignStatusSent {
		t.Fatalf("阶段 2 完成后活动应为 sent，实际 %s", row.Status)
	}
}
