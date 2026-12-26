package feature

import (
	"go_wp/pkg/pagination"
	"context"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailrender "go_wp/internal/module/mail/render"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/queue"
)

// TestQueueWorkerDeliversCampaignMail 启动真实队列 worker，让 DispatchCampaign 展开的投递任务
// 经 worker 消费后真正发出（本地假 SMTP 收下），断言日志由 pending 变为 sent。
func TestQueueWorkerDeliversCampaignMail(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	srv := startFakeSMTP(t)
	ctx := context.Background()
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")

	// 启动队列 worker，并登记投递与展开处理器（用同一 DB）。
	enableWorkerQueue(t, f)
	linkTestSMTPPolicy(mailservice.NewService(f.db, testSecret, mailrender.Renderer{})).RegisterSendTaskHandlers()
	if !queue.IsInited() {
		t.Skip("队列未初始化，跳过")
	}

	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "news@example.com", Host: "127.0.0.1", Port: srv.Port(),
		Encryption: "none", Password: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "q_tpl", Subject: "队列测试", BodyHTML: "<p>hi</p>",
	}); err != nil {
		t.Fatal(err)
	}
	tpls, _ := f.m.ListTemplates(ctx, "q_tpl")
	if err := f.m.CreateContact(ctx, &mailmodel.MailContactEntity{
		Email: "worker@example.com", Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}); err != nil {
		t.Fatal(err)
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "队列活动", AccountID: acc.ID, TemplateID: tpls[0].ID, Subject: "队列测试",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 分发按启动时固化的受众快照发送：测试直接置 sending，需先补快照。
	snapContacts, _ := f.m.ListContactsByCondition(ctx, "", nil, 0, 100)
	snapIDs := make([]uint64, 0, len(snapContacts))
	for _, c := range snapContacts {
		snapIDs = append(snapIDs, c.ID)
	}
	if _, err := f.m.SnapshotRecipients(ctx, item.ID, snapIDs); err != nil {
		t.Fatal(err)
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, map[string]any{
		"status": mailmodel.CampaignStatusSending, "total_count": 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: item.ID}); err != nil {
		t.Fatalf("展开失败: %v", err)
	}

	// 等 worker 消费：最多 10 秒。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if srv.LastMessage() != "" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if srv.LastMessage() == "" {
		t.Fatal("队列 worker 未在 10 秒内把邮件发出")
	}
	if rcpts := srv.Recipients(); len(rcpts) == 0 || rcpts[len(rcpts)-1] != "worker@example.com" {
		t.Fatalf("收件人不符: %v", rcpts)
	}

	deadline = time.Now().Add(5 * time.Second)
	sent := false
	for time.Now().Before(deadline) {
		logs, _, _ := f.m.ListLogs(ctx, "worker@example.com", mailmodel.LogStatusSent, pagination.ByPage(1, 5))
		if len(logs) > 0 {
			sent = true
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !sent {
		t.Fatal("worker 消费后 mail_logs 应落 sent")
	}
}

// enableWorkerQueue 启动 asynq worker（run_worker=true），无 Redis 则跳过。
func enableWorkerQueue(t *testing.T, f *fixture) {
	t.Helper()
	// 独立 Redis DB，避免与同包其它用例互相抢消费或 TaskID 冲突。
	flushQueueTestRedisDB(t, 15)
	if err := queue.Init(queue.Config{
		Provider:    "asynq",
		Concurrency: 1,
		RunWorker:   true,
		Redis:       queue.RedisConfig{Host: "127.0.0.1", Port: 6379, DB: 15},
	}); err != nil {
		t.Skipf("本地 Redis 不可用，跳过队列 worker 用例: %v", err)
	}
	t.Cleanup(func() {
		_ = queue.Shutdown()
		flushQueueTestRedisDB(t, 15)
	})
	_ = f
}
