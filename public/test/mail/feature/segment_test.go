package feature

import (
	"context"
	"errors"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/facing"
)

func seedSegmentContacts(t *testing.T, f *fixture) {
	t.Helper()
	ctx := context.Background()
	rows := []struct {
		email  string
		status string
		tags   []string
	}{
		{"vip1@example.com", mailmodel.ContactStatusSubscribed, []string{"vip"}},
		{"vip2@example.com", mailmodel.ContactStatusSubscribed, []string{"vip", "cn"}},
		{"plain@example.com", mailmodel.ContactStatusSubscribed, nil},
		{"pending@example.com", mailmodel.ContactStatusPending, []string{"vip"}},
	}
	for _, r := range rows {
		if err := f.m.CreateContact(ctx, &mailmodel.MailContactEntity{
			Email: r.email, Source: mailmodel.ContactSourceImport, Status: r.status,
			Tags: mailmodel.StringArray(r.tags),
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSegmentPreviewCounts 校验条件树预览人数（只算已订阅）。
func TestSegmentPreviewCounts(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	seedSegmentContacts(t, f)
	ctx := context.Background()

	// vip 标签 + 已订阅 → 2 人（pending 的 vip 不算）。
	res, err := f.svc.PreviewSegment(ctx, &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(`{"field":"tags","cmp":"contains","value":"vip"}`),
	})
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if res.Total != 2 {
		t.Fatalf("vip 已订阅人数应为 2，实际 %d", res.Total)
	}

	// 按属性过滤。
	res, err = f.svc.PreviewSegment(ctx, &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(`{"field":"source","cmp":"eq","value":"import"}`),
	})
	if err != nil || res.Total != 3 {
		t.Fatalf("import 已订阅人数应为 3，实际 %+v err=%v", res, err)
	}

	// 注入尝试必须被拒。
	if _, err := f.svc.PreviewSegment(ctx, &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(`{"field":"status; DROP TABLE mail_contacts","cmp":"eq","value":"x"}`),
	}); err == nil {
		t.Fatal("恶意字段必须被拒绝")
	}
}

// TestSaveSegmentValidatesAndLists 校验分群保存（条件非法整条拒绝）与列表。
func TestSaveSegmentValidatesAndLists(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if _, err := f.svc.SaveSegment(ctx, &maildto.SaveSegmentReq{
		Name:          "非法分群",
		ConditionJSON: []byte(`{"field":"event.reply","cmp":"eq","value":"x"}`),
	}); err == nil {
		t.Fatal("非法条件必须拒绝保存")
	}
	item, err := f.svc.SaveSegment(ctx, &maildto.SaveSegmentReq{
		Name:          "VIP 分群",
		ConditionJSON: []byte(`{"field":"tags","cmp":"contains","value":"vip"}`),
	})
	if err != nil {
		t.Fatalf("保存分群失败: %v", err)
	}
	if item.ID == 0 {
		t.Fatal("应返回分群 id")
	}
	list, err := f.svc.ListSegments(ctx, "")
	if err != nil || len(list) != 1 {
		t.Fatalf("分群列表应有 1 条，实际 %d err=%v", len(list), err)
	}
	if err := f.svc.DeleteSegment(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
}

// TestCampaignUsesSegmentAudience 校验活动按 segment_id 选人（替代 target_tags）。
func TestCampaignUsesSegmentAudience(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	seedSegmentContacts(t, f)
	ctx := context.Background()

	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "news@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "seg_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	seg, err := f.svc.SaveSegment(ctx, &maildto.SaveSegmentReq{
		Name:          "VIP",
		ConditionJSON: []byte(`{"field":"tags","cmp":"contains","value":"vip"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "分群活动", AccountID: acc.ID, TemplateID: tpl.ID, SegmentID: seg.ID, Subject: "s",
	})
	if err != nil {
		t.Fatalf("建活动失败: %v", err)
	}
	if item.SegmentID != seg.ID {
		t.Fatalf("活动应绑定分群 %d，实际 %d", seg.ID, item.SegmentID)
	}
	enableFeatureQueue(t)
	start, err := f.svc.StartCampaign(ctx, &maildto.StartCampaignReq{CampaignID: item.ID})
	if err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	if start.Total != 2 {
		t.Fatalf("分群已订阅人数应为 2，实际 %d", start.Total)
	}
}

func TestMailSegmentBatchRejectsMissingWithoutDeletion(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	segment, err := f.svc.SaveSegment(ctx, &maildto.SaveSegmentReq{
		Name: "批量测试", ConditionJSON: []byte(`{"field":"tags","cmp":"contains","value":"vip"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.DeleteSegments(ctx, &maildto.DeleteIDsReq{IDs: []uint64{segment.ID, 999999}})
	var blocked facing.BlockedError
	if !errors.As(err, &blocked) || len(blocked.BlockedItems()) != 1 || blocked.BlockedItems()[0].ID != "999999" {
		t.Fatalf("混合批次应定位不存在的分群：%v", err)
	}
	if _, err := f.svc.GetSegment(ctx, segment.ID); err != nil {
		t.Fatalf("有效分群不应被删除：%v", err)
	}
	if n, err := f.svc.DeleteSegments(ctx, &maildto.DeleteIDsReq{IDs: []uint64{segment.ID}}); err != nil || n != 1 {
		t.Fatalf("合法批次应删除一条分群：%d，%v", n, err)
	}
}

func TestGetSegmentPreservesReadFailure(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	_, err := f.svc.GetSegment(t.Context(), 999999)
	if status, _ := facing.StatusOf(err); status != 404 {
		t.Fatalf("不存在的分群应返回 404，实际 %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.svc.GetSegment(ctx, 999999); !errors.Is(err, context.Canceled) {
		t.Fatalf("读取中断应保留原错误，实际 %v", err)
	}
}
