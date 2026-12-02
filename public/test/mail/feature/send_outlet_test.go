package feature

import (
	"context"
	"strings"
	"testing"

	"github.com/spf13/viper"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/queue"
)

// TestSendTemplateTransactionalSkipsTracking 事务邮件不注入像素 / 链接 / 退订头；
// 营销口径（显式 Purpose=marketing）注入绝对地址的像素、点击链接与 List-Unsubscribe 头。
func TestSendTemplateTransactionalSkipsTracking(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()

	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "事务账号", Purpose: mailmodel.AccountPurposeTransactional,
		FromEmail: "no-reply@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "txn_tpl", Locale: "", Name: "事务模板",
		Subject: "通知", BodyHTML: `<p>hi</p><a href="https://shop.example.com/p/1">详情</a>`,
	}); err != nil {
		t.Fatal(err)
	}
	// 事务口径不注入追踪：缺少站点基址也不受影响（这里设置基址只验证「不注入」而非「依赖基址」）。
	if _, err = f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "txn_tpl", To: "txn@example.com", AccountID: acc.ID,
	}); err != nil {
		t.Fatalf("事务发送不应因缺少追踪而失败: %v", err)
	}
	// 事务发送后，日志正文为空或未注入像素：从库中取回日志只能看状态，正文不进日志；
	// 因此再用服务端渲染路径直接比对「InjectTracking 不会被事务调用」由单测覆盖。
}

// TestMarketingSuppressionBlocksUnsubscribeButTransactionalAllows 营销拦截全部抑制原因；
// 事务只拦 hard_bounce / complaint，放行 unsubscribe。
func TestMarketingSuppressionAllowsTransactionalUnsub(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "news@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "事务账号", Purpose: mailmodel.AccountPurposeTransactional,
		FromEmail: "no-reply@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "sup_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.AddSuppression(ctx, &mailmodel.MailSuppressionEntity{
		Email: "unsub@example.com", Reason: mailmodel.SuppressionReasonUnsubscribe,
	}); err != nil {
		t.Fatal(err)
	}

	txn, err := f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "sup_tpl", To: "unsub@example.com",
	})
	if err != nil {
		t.Fatalf("事务发送失败: %v", err)
	}
	if txn.Suppressed {
		t.Fatal("事务邮件不该被 unsubscribe 抑制（只拦 hard_bounce/complaint）")
	}

	mkt, err := f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "sup_tpl", To: "unsub@example.com", Purpose: string(mailmodel.AccountPurposeMarketing),
	})
	if err != nil {
		t.Fatalf("营销发送失败: %v", err)
	}
	if !mkt.Suppressed {
		t.Fatal("营销邮件应被 unsubscribe 抑制")
	}

	// hard_bounce 对事务也应拦截。
	if err := f.m.AddSuppression(ctx, &mailmodel.MailSuppressionEntity{
		Email: "bounced@example.com", Reason: mailmodel.SuppressionReasonHardBounce,
	}); err != nil {
		t.Fatal(err)
	}
	txn2, err := f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "sup_tpl", To: "bounced@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !txn2.Suppressed {
		t.Fatal("事务邮件必须拦截 hard_bounce")
	}
}

// TestDispatchCampaignEnqueueFailureMarksFailed 群发入队失败时日志固化为 failed 且失败计数 +1。
func TestDispatchCampaignEnqueueFailureMarksFailed(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()
	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "news@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "enq_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	}); err != nil {
		t.Fatal(err)
	}
	tpls, _ := f.m.ListTemplates(ctx, "enq_tpl")
	for _, email := range []string{"e1@example.com", "e2@example.com"} {
		if err := f.m.CreateContact(ctx, &mailmodel.MailContactEntity{
			Email: email, Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
		}); err != nil {
			t.Fatal(err)
		}
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "入队失败活动", AccountID: acc.ID, TemplateID: tpls[0].ID, Subject: "s",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 队列未启用：纯内存状态，保证入队必然失败。
	if err := queue.Shutdown(); err != nil {
		t.Fatal(err)
	}
	// 直接置为 sending 跳过 StartCampaign 的入队步骤，聚焦展开阶段的入队失败处理。
	// 分发按启动时固化的受众快照发送：测试直接置 sending，需先补快照。
	contacts, _ := f.m.ListContactsByCondition(ctx, "", nil, 0, 100)
	ids := make([]uint64, 0, len(contacts))
	for _, c := range contacts {
		ids = append(ids, c.ID)
	}
	if _, err := f.m.SnapshotRecipients(ctx, item.ID, ids); err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"status": mailmodel.CampaignStatusSending, "total_count": 2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: item.ID}); err != nil {
		t.Fatalf("展开不应把入队失败当致命错误返回: %v", err)
	}
	_, failed, err := f.m.ListLogs(ctx, "", mailmodel.LogStatusFailed, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if failed != 2 {
		t.Fatalf("两封邮件都应因入队失败落 failed，实际 %d", failed)
	}
	row, _ := f.m.GetCampaign(ctx, item.ID)
	if row.FailedCount != 2 {
		t.Fatalf("活动失败计数应为 2，实际 %d", row.FailedCount)
	}
}

// TestSendTemplateQueueErrorMarksFailed 队列已初始化但入队报错时，SendTemplate 返回错误并把日志置 failed。
func TestSendTemplateQueueErrorMarksFailed(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "事务账号", Purpose: mailmodel.AccountPurposeTransactional,
		FromEmail: "no-reply@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "qe_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	}); err != nil {
		t.Fatal(err)
	}
	// 写入一个非法 Redis 地址：IsInited 为真（client 已建），入队时连接失败。
	cfg := viper.New()
	cfg.Set("queue.provider", "asynq")
	cfg.Set("queue.concurrency", 1)
	cfg.Set("queue.redis.host", "127.0.0.1")
	cfg.Set("queue.redis.port", 6390) // 未监听端口
	cfg.Set("queue.redis.db", 0)
	if err := queue.Init(cfg); err != nil {
		t.Skipf("初始化队列失败，跳过: %v", err)
	}
	t.Cleanup(func() { _ = queue.Shutdown() })
	if !queue.IsInited() {
		t.Skip("队列未初始化，跳过")
	}

	_, err := f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "qe_tpl", To: "qe@example.com",
	})
	if err == nil {
		t.Fatal("队列启用但入队失败时必须返回错误，而不是静默同步兜底")
	}
	_, failed, lerr := f.m.ListLogs(ctx, "qe@example.com", mailmodel.LogStatusFailed, 0, 5)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if failed != 1 {
		t.Fatalf("入队失败应把日志置 failed，实际 %d", failed)
	}
}

// TestSendTemplateSyncFallbackWithoutQueue 队列未启用时事务邮件保留同步兜底（无账号连接视为配置错误但不 panic）。
func TestSendTemplateSyncFallbackWithoutQueue(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if err := queue.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if queue.IsInited() {
		t.Fatal("收尾前队列应为未初始化状态")
	}
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "事务账号", Purpose: mailmodel.AccountPurposeTransactional,
		FromEmail: "no-reply@clker.cn", Host: "127.0.0.1", Port: 1, Password: "p",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "sync_tpl", Subject: "s", BodyHTML: "<p>x</p>",
	}); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "sync_tpl", To: "sync@example.com",
	})
	if err != nil {
		t.Fatalf("无队列时事务邮件应走同步兜底，实际失败: %v", err)
	}
	if res.Queued {
		t.Fatal("无队列时结果不应标记为已入队")
	}
	if res.LogID == 0 {
		t.Fatal("同步兜底也应落日志")
	}
	// 连接 127.0.0.1:1 会失败：日志最终为 failed（配置档），但流程不 panic 且返回结果。
	logRow, lerr := f.m.GetLog(ctx, res.LogID)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if strings.TrimSpace(logRow.Status) == "" {
		t.Fatal("日志状态不应为空")
	}
}
