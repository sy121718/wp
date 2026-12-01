package feature

import (
	"context"
	"sync"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
)

// TestClaimScheduledCampaignIsExclusive 并发两个调度器抢同一到点活动：只有一个抢到。
func TestClaimScheduledCampaignIsExclusive(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "news@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	}); err != nil {
		t.Fatal(err)
	}
	tpls, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "sch_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	accs, _ := f.svc.ListAccounts(ctx, mailmodel.AccountPurposeMarketing)
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "定时活动", AccountID: accs[0].ID, TemplateID: tpls.ID, Subject: "s",
	})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Minute)
	if err = f.svc.ScheduleCampaign(ctx, item.ID, past); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	claimed := map[uint64]int{}
	now := time.Now()
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids, cerr := f.m.ClaimScheduledCampaigns(ctx, now, 10)
			if cerr != nil {
				t.Errorf("抢占失败: %v", cerr)
				return
			}
			mu.Lock()
			for _, id := range ids {
				claimed[id]++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if claimed[item.ID] != 1 {
		t.Fatalf("同一活动应只被一个调度器抢到，实际 %d 次", claimed[item.ID])
	}
	row, _ := f.m.GetCampaign(ctx, item.ID)
	if row.Status != mailmodel.CampaignStatusSending {
		t.Fatalf("抢占后状态应为 sending，实际 %s", row.Status)
	}
}

// TestCancelScheduleReturnsToDraft 取消定时只允许 scheduled → draft。
func TestCancelScheduleReturnsToDraft(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "news@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	}); err != nil {
		t.Fatal(err)
	}
	tpls, _ := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "sch2_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	})
	accs, _ := f.svc.ListAccounts(ctx, mailmodel.AccountPurposeMarketing)
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "取消活动", AccountID: accs[0].ID, TemplateID: tpls.ID, Subject: "s",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.svc.ScheduleCampaign(ctx, item.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	row, _ := f.m.GetCampaign(ctx, item.ID)
	if row.Status != mailmodel.CampaignStatusScheduled {
		t.Fatalf("应为 scheduled，实际 %s", row.Status)
	}
	if err = f.svc.CancelSchedule(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	row, _ = f.m.GetCampaign(ctx, item.ID)
	if row.Status != mailmodel.CampaignStatusDraft {
		t.Fatalf("取消后应为 draft，实际 %s", row.Status)
	}
	if row.ScheduledAt != nil {
		t.Fatal("取消后 scheduled_at 应清空")
	}
}
