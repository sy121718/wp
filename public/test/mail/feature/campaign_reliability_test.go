package feature

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/queue"
)

type reliabilityEnv struct {
	f        *fixture
	accID    uint64
	tplID    uint64
	campID   uint64
	contacts []*mailmodel.MailContactEntity
	snapIDs  []uint64
}

func setupReliabilityCampaign(t *testing.T, emails []string, abEnabled bool) *reliabilityEnv {
	t.Helper()
	f := newAccountFixture(t)
	if f == nil {
		t.Skip("测试数据库不可用")
	}
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	ctx := context.Background()

	acc, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "可靠性测试账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "rel@example.com", Host: "127.0.0.1", Port: 1, Password: "p",
		RatePerHour: 1000, DailyLimit: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: fmt.Sprintf("rel_tpl_%d", time.Now().UnixNano()),
		Subject:     "基线主题",
		BodyHTML:    "<p>hello {{.email}}</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	contacts := make([]*mailmodel.MailContactEntity, 0, len(emails))
	cids := make([]uint64, 0, len(emails))
	for _, e := range emails {
		c := &mailmodel.MailContactEntity{
			Email: e, Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
		}
		if err := f.m.CreateContact(ctx, c); err != nil {
			t.Fatal(err)
		}
		contacts = append(contacts, c)
		cids = append(cids, c.ID)
	}
	item, err := f.svc.SaveCampaign(ctx, &maildto.SaveCampaignReq{
		Name: "可靠性活动", AccountID: acc.ID, TemplateID: tpl.ID, Subject: "可靠性主题",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.SnapshotRecipients(ctx, item.ID, cids); err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{
		"status":      mailmodel.CampaignStatusSending,
		"total_count": len(cids),
		"started_at":  time.Now(),
	}
	if abEnabled {
		fields["ab_enabled"] = true
		fields["ab_sample_pct"] = 50
		fields["ab_wait_hours"] = 0
		fields["ab_metric"] = "open"
		fields["ab_auto_winner"] = true
	}
	if err := f.m.UpdateCampaignFields(ctx, item.ID, fields); err != nil {
		t.Fatal(err)
	}
	rows, err := f.m.ListSnapshotRecipients(ctx, item.ID, 0, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	snapIDs := make([]uint64, 0, len(rows))
	for _, r := range rows {
		snapIDs = append(snapIDs, r.ID)
	}
	return &reliabilityEnv{
		f:        f,
		accID:    acc.ID,
		tplID:    tpl.ID,
		campID:   item.ID,
		contacts: contacts,
		snapIDs:  snapIDs,
	}
}

func snapshotStatusCounts(t *testing.T, f *fixture, campaignID uint64) map[string]int {
	t.Helper()
	rows, err := f.m.ListSnapshotRecipients(context.Background(), campaignID, 0, nil, 500)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, r := range rows {
		out[r.Status]++
	}
	return out
}

func campaignLogs(t *testing.T, f *fixture, campaignID uint64) []*mailmodel.MailLogEntity {
	t.Helper()
	var logs []*mailmodel.MailLogEntity
	if err := f.db.WithContext(context.Background()).
		Where("campaign_id = ?", campaignID).
		Order("id ASC").
		Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	return logs
}

func useDisabledQueue(t *testing.T) {
	t.Helper()
	if err := queue.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if queue.IsInited() {
		t.Fatal("预期队列处于未初始化状态")
	}
}

// TestCampaignReliabilityInterruptBeforeFirstEnqueue 1. 首封入队前中断恢复（关闭队列与内存队列双测）。
func TestCampaignReliabilityInterruptBeforeFirstEnqueue(t *testing.T) {
	for _, tc := range []struct {
		name      string
		useMemory bool
	}{
		{name: "disabled_queue", useMemory: false},
		{name: "memory_queue", useMemory: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := setupReliabilityCampaign(t, []string{"first1@example.com", "first2@example.com"}, false)
			ctx := context.Background()
			var mem *queue.MemoryQueue
			if tc.useMemory {
				mem = queue.UseMemory(t)
			} else {
				useDisabledQueue(t)
			}

			var injected atomic.Bool
			cbName := "test_fail_before_first_enqueue_" + tc.name
			errInject := errors.New("injected interrupt before first enqueue")
			if err := env.f.db.Callback().Update().Before("gorm:update").Register(cbName, func(tx *gorm.DB) {
				if tx.Statement.Table != "mail_campaign_recipients" {
					return
				}
				if dest, ok := tx.Statement.Dest.(map[string]any); ok {
					// 快照领取与 mail_logs 写入完成后、首封入队前（log_id 回填）注入中断。
					_, hasLogID := dest["log_id"]
					_, hasStatus := dest["status"]
					if hasLogID && !hasStatus && injected.CompareAndSwap(false, true) {
						_ = tx.AddError(errInject)
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = env.f.db.Callback().Update().Remove(cbName) })

			err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID})
			if err == nil || !errors.Is(err, errInject) {
				t.Fatalf("首封入队前中断应返回注入错误，实际 %v", err)
			}
			row, _ := env.f.m.GetCampaign(ctx, env.campID)
			if row.Status == mailmodel.CampaignStatusSent {
				t.Fatal("首封入队前中断后活动绝不可误标 sent")
			}

			// 模拟重试恢复。
			if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID}); err != nil {
				t.Fatalf("重试恢复失败: %v", err)
			}
			row, _ = env.f.m.GetCampaign(ctx, env.campID)
			if row.Status != mailmodel.CampaignStatusSent {
				t.Fatalf("重试恢复后活动应为 sent，实际 %s", row.Status)
			}
			logs := campaignLogs(t, env.f, env.campID)
			if len(logs) != 2 {
				t.Fatalf("应恰好 2 条日志，实际 %d", len(logs))
			}
			if tc.useMemory {
				if got := mem.Count(mailservice.TaskMailSend); got != 2 {
					t.Fatalf("内存队列应恰好入队 2 封，实际 %d", got)
				}
				if counts := snapshotStatusCounts(t, env.f, env.campID); counts["queued"] != 2 {
					t.Fatalf("快照应为 2 条 queued，实际 %v", counts)
				}
			} else {
				if counts := snapshotStatusCounts(t, env.f, env.campID); counts["failed"] != 2 {
					t.Fatalf("关闭队列重试后快照应为 2 条 failed，实际 %v", counts)
				}
				if row.FailedCount != 2 {
					t.Fatalf("关闭队列重试后 failed_count 应为 2，实际 %d", row.FailedCount)
				}
				for _, lg := range logs {
					if lg.Status != mailmodel.LogStatusFailed {
						t.Fatalf("关闭队列日志应为 failed，实际 %+v", lg)
					}
				}
			}
		})
	}
}

// TestCampaignReliabilityInterruptAfterFirstEnqueue 2. 中间一封后中断恢复，仅补发第 2 封。
func TestCampaignReliabilityInterruptAfterFirstEnqueue(t *testing.T) {
	env := setupReliabilityCampaign(t, []string{"mid1@example.com", "mid2@example.com"}, false)
	ctx := context.Background()
	mem := queue.UseMemory(t)

	var enqueuingHits atomic.Int32
	cbName := "test_fail_second_enqueuing"
	errInject := errors.New("injected interrupt before second enqueue")
	if err := env.f.db.Callback().Update().Before("gorm:update").Register(cbName, func(tx *gorm.DB) {
		if tx.Statement.Table != "mail_campaign_recipients" {
			return
		}
		if dest, ok := tx.Statement.Dest.(map[string]any); ok && dest["status"] == "enqueuing" {
			if enqueuingHits.Add(1) == 2 {
				_ = tx.AddError(errInject)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.f.db.Callback().Update().Remove(cbName) })

	err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID})
	if !errors.Is(err, errInject) {
		t.Fatalf("第 2 封前中断应返回注入错误，实际 %v", err)
	}
	if mem.Count(mailservice.TaskMailSend) != 1 {
		t.Fatalf("中断前应已入队 1 封，实际 %d", mem.Count(mailservice.TaskMailSend))
	}
	row, _ := env.f.m.GetCampaign(ctx, env.campID)
	if row.Status == mailmodel.CampaignStatusSent {
		t.Fatal("第 2 封未处理时活动绝不可结束为 sent")
	}

	// 重试恢复：仅补发第 2 封。
	if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID}); err != nil {
		t.Fatalf("重试失败: %v", err)
	}
	if mem.Count(mailservice.TaskMailSend) != 2 {
		t.Fatalf("总计应恰好入队 2 封（第 1 封不可重发），实际 %d", mem.Count(mailservice.TaskMailSend))
	}
	seenLogIDs := map[uint64]int{}
	for _, rec := range mem.Records() {
		var p mailservice.MailSendPayload
		if err := json.Unmarshal(rec.Payload, &p); err != nil {
			t.Fatal(err)
		}
		seenLogIDs[p.LogID]++
	}
	if len(seenLogIDs) != 2 {
		t.Fatalf("两封任务应指向 2 个不同的 log_id，实际 %v", seenLogIDs)
	}
	if logs := campaignLogs(t, env.f, env.campID); len(logs) != 2 {
		t.Fatalf("应恰好 2 条日志，实际 %d", len(logs))
	}
	row, _ = env.f.m.GetCampaign(ctx, env.campID)
	if row.Status != mailmodel.CampaignStatusSent {
		t.Fatalf("恢复后活动应为 sent，实际 %s", row.Status)
	}
}

// TestCampaignReliabilityReconcileEnqueuing 3. 投递成功但回执中断（行留在 enqueuing）恢复核对。
func TestCampaignReliabilityReconcileEnqueuing(t *testing.T) {
	t.Run("log_sent_marks_queued_without_resend", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"rec-sent@example.com"}, false)
		ctx := context.Background()
		mem := queue.UseMemory(t)

		cid := env.campID
		contactID := env.contacts[0].ID
		lg := &mailmodel.MailLogEntity{
			ToEmail: env.contacts[0].Email, Status: mailmodel.LogStatusSent,
			CampaignID: &cid, ContactID: &contactID, DispatchRound: 1,
		}
		if err := env.f.m.CreateLog(ctx, lg); err != nil {
			t.Fatal(err)
		}
		if err := env.f.db.WithContext(ctx).Model(&mailmodel.MailCampaignRecipientEntity{}).
			Where("id = ?", env.snapIDs[0]).
			Updates(map[string]any{"status": "enqueuing", "log_id": lg.ID, "claim_token": "", "claimed_at": nil}).Error; err != nil {
			t.Fatal(err)
		}

		if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID}); err != nil {
			t.Fatalf("恢复核对失败: %v", err)
		}
		if mem.Count(mailservice.TaskMailSend) != 0 {
			t.Fatalf("已 sent 的 enqueuing 行不可重发，实际入队 %d", mem.Count(mailservice.TaskMailSend))
		}
		if counts := snapshotStatusCounts(t, env.f, env.campID); counts["queued"] != 1 {
			t.Fatalf("应核对迁移为 queued，实际 %v", counts)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.Status != mailmodel.CampaignStatusSent {
			t.Fatalf("核对完成后活动应可结束为 sent，实际 %s", row.Status)
		}
	})

	t.Run("log_pending_non_tx_marks_uncertain_blocks_sent", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"rec-pend@example.com"}, false)
		ctx := context.Background()
		mem := queue.UseMemory(t)

		cid := env.campID
		contactID := env.contacts[0].ID
		lg := &mailmodel.MailLogEntity{
			ToEmail: env.contacts[0].Email, Status: mailmodel.LogStatusPending,
			CampaignID: &cid, ContactID: &contactID, DispatchRound: 1,
		}
		if err := env.f.m.CreateLog(ctx, lg); err != nil {
			t.Fatal(err)
		}
		if err := env.f.db.WithContext(ctx).Model(&mailmodel.MailCampaignRecipientEntity{}).
			Where("id = ?", env.snapIDs[0]).
			Updates(map[string]any{"status": "enqueuing", "log_id": lg.ID, "claim_token": "", "claimed_at": nil}).Error; err != nil {
			t.Fatal(err)
		}

		err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID})
		if err == nil {
			t.Fatal("存在 uncertain 行时禁止将活动结束为 sent，应返回错误")
		}
		if mem.Count(mailservice.TaskMailSend) != 0 {
			t.Fatalf("非事务队列无法确认的 enqueuing 行不可重发，实际入队 %d", mem.Count(mailservice.TaskMailSend))
		}
		if counts := snapshotStatusCounts(t, env.f, env.campID); counts["uncertain"] != 1 {
			t.Fatalf("应核对迁移为 uncertain，实际 %v", counts)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.Status == mailmodel.CampaignStatusSent {
			t.Fatal("存在 uncertain 行时活动绝不可变 sent")
		}
		if err := env.f.db.Model(&mailmodel.MailLogEntity{}).Where("id = ?", lg.ID).Update("status", mailmodel.LogStatusSent).Error; err != nil {
			t.Fatal(err)
		}
		if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: cid}); err != nil {
			t.Fatal(err)
		}
		row, err = env.f.m.GetCampaign(ctx, cid)
		if err != nil || row.Status != mailmodel.CampaignStatusSent || snapshotStatusCounts(t, env.f, cid)["queued"] != 1 || mem.Count(mailservice.TaskMailSend) != 0 {
			t.Fatalf("迟到成功必须结案且不重发 %v %v", row, err)
		}

	})
}

// TestCampaignReliabilityPostgresTxOutbox 4. PG 事务队列原子发件箱提交与回滚测试 + enqueuing sys_jobs 核对。
func TestCampaignReliabilityPostgresTxOutbox(t *testing.T) {
	t.Run("atomic_commit", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"pg1@example.com", "pg2@example.com"}, false)
		ctx := context.Background()
		pgQueue := queue.NewPostgresProvider(env.f.db)
		restore := queue.UseProvider(pgQueue)
		t.Cleanup(restore)

		if !queue.SupportsTxEnqueue() {
			t.Fatal("PostgresProvider 应支持事务入队")
		}
		if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID}); err != nil {
			t.Fatalf("PG 事务模式展开失败: %v", err)
		}
		var jobCount int64
		if err := env.f.db.WithContext(ctx).Table("sys_jobs").Where("kind = ?", mailservice.TaskMailSend).Count(&jobCount).Error; err != nil {
			t.Fatal(err)
		}
		if jobCount != 2 {
			t.Fatalf("sys_jobs 应恰好有 2 条 mail:send 任务，实际 %d", jobCount)
		}
		if logs := campaignLogs(t, env.f, env.campID); len(logs) != 2 {
			t.Fatalf("应恰好 2 条日志，实际 %d", len(logs))
		}
		if counts := snapshotStatusCounts(t, env.f, env.campID); counts["queued"] != 2 {
			t.Fatalf("快照应为 2 条 queued，实际 %v", counts)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.Status != mailmodel.CampaignStatusSent {
			t.Fatalf("活动应为 sent，实际 %s", row.Status)
		}
	})

	t.Run("atomic_rollback_no_orphans", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"rb1@example.com", "rb2@example.com"}, false)
		ctx := context.Background()
		pgQueue := queue.NewPostgresProvider(env.f.db)
		restore := queue.UseProvider(pgQueue)
		t.Cleanup(restore)

		var hits atomic.Int32
		cbName := "test_pg_tx_rollback_on_second_queued"
		errInject := errors.New("injected tx rollback on second recipient")
		if err := env.f.db.Callback().Update().Before("gorm:update").Register(cbName, func(tx *gorm.DB) {
			if tx.Statement.Table != "mail_campaign_recipients" {
				return
			}
			if dest, ok := tx.Statement.Dest.(map[string]any); ok && dest["status"] == "queued" {
				if hits.Add(1) == 2 {
					_ = tx.AddError(errInject)
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = env.f.db.Callback().Update().Remove(cbName) })

		err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID})
		if !errors.Is(err, errInject) {
			t.Fatalf("应返回事务回滚注入错误，实际 %v", err)
		}
		var jobCount int64
		if err := env.f.db.WithContext(ctx).Table("sys_jobs").Where("kind = ?", mailservice.TaskMailSend).Count(&jobCount).Error; err != nil {
			t.Fatal(err)
		}
		if jobCount != 0 {
			t.Fatalf("事务回滚后 sys_jobs 不可留孤儿任务，实际 %d", jobCount)
		}
		if logs := campaignLogs(t, env.f, env.campID); len(logs) != 0 {
			t.Fatalf("事务回滚后 mail_logs 不可留孤儿日志，实际 %d", len(logs))
		}
		if counts := snapshotStatusCounts(t, env.f, env.campID); counts["claimed"] != 2 {
			t.Fatalf("事务回滚后快照行仍为 claimed（defer 已清 claim_token），实际 %v", counts)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.Status == mailmodel.CampaignStatusSent {
			t.Fatal("事务回滚后活动绝不可变 sent")
		}
	})

	t.Run("reconcile_enqueuing_finds_sys_jobs", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"sysjob@example.com"}, false)
		ctx := context.Background()
		pgQueue := queue.NewPostgresProvider(env.f.db)
		restore := queue.UseProvider(pgQueue)
		t.Cleanup(restore)

		cid := env.campID
		contactID := env.contacts[0].ID
		lg := &mailmodel.MailLogEntity{
			ToEmail: env.contacts[0].Email, Status: mailmodel.LogStatusPending,
			CampaignID: &cid, ContactID: &contactID, DispatchRound: 1,
		}
		if err := env.f.m.CreateLog(ctx, lg); err != nil {
			t.Fatal(err)
		}
		if err := env.f.db.Transaction(func(tx *gorm.DB) error {
			return queue.EnqueueTx(ctx, tx, mailservice.TaskMailSend, mailservice.MailSendPayload{
				LogID: lg.ID, AccountID: env.accID, Purpose: mailmodel.AccountPurposeMarketing,
				To: env.contacts[0].Email, Subject: "s",
			})
		}); err != nil {
			t.Fatal(err)
		}
		if err := env.f.db.WithContext(ctx).Model(&mailmodel.MailCampaignRecipientEntity{}).
			Where("id = ?", env.snapIDs[0]).
			Updates(map[string]any{"status": "enqueuing", "log_id": lg.ID, "claim_token": "", "claimed_at": nil}).Error; err != nil {
			t.Fatal(err)
		}

		if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID}); err != nil {
			t.Fatalf("PG sys_jobs 核对恢复失败: %v", err)
		}
		var jobCount int64
		if err := env.f.db.WithContext(ctx).Table("sys_jobs").Where("kind = ?", mailservice.TaskMailSend).Count(&jobCount).Error; err != nil {
			t.Fatal(err)
		}
		if jobCount != 1 {
			t.Fatalf("核对命中 sys_jobs 后不可重发，实际 %d", jobCount)
		}
		if counts := snapshotStatusCounts(t, env.f, env.campID); counts["queued"] != 1 {
			t.Fatalf("应核对迁移为 queued，实际 %v", counts)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.Status != mailmodel.CampaignStatusSent {
			t.Fatalf("核对完成后活动应可结束为 sent，实际 %s", row.Status)
		}
	})
}

// TestCampaignReliabilityConcurrentExecutors 5. A02 并发双执行器测试（关闭队列与内存队列双测）。
func TestCampaignReliabilityConcurrentExecutors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		useMemory bool
	}{
		{name: "disabled_queue", useMemory: false},
		{name: "memory_queue", useMemory: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := setupReliabilityCampaign(t, []string{"conc1@example.com", "conc2@example.com"}, false)
			ctx := context.Background()
			var mem *queue.MemoryQueue
			if tc.useMemory {
				mem = queue.UseMemory(t)
			} else {
				useDisabledQueue(t)
			}

			var wg sync.WaitGroup
			errs := make([]error, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					errs[idx] = env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID})
				}(i)
			}
			wg.Wait()

			if errs[0] != nil && errs[1] != nil {
				t.Fatalf("双并发执行器至少应有一方完成或后续重试可完成，实际 errs=%v", errs)
			}
			// 再次调用确保活动收敛（若一方先退出时仍留有对方尚未结束的锁，此处确认最终收敛）。
			if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID}); err != nil {
				t.Fatalf("并发后收尾校验失败: %v", err)
			}

			logs := campaignLogs(t, env.f, env.campID)
			if len(logs) != 2 {
				t.Fatalf("并发双执行器应恰好产出 2 条日志，实际 %d", len(logs))
			}
			row, _ := env.f.m.GetCampaign(ctx, env.campID)
			if row.Status != mailmodel.CampaignStatusSent {
				t.Fatalf("并发收敛后活动应为 sent，实际 %s", row.Status)
			}
			if tc.useMemory {
				if got := mem.Count(mailservice.TaskMailSend); got != 2 {
					t.Fatalf("并发下内存队列应恰好入队 2 封，实际 %d", got)
				}
				if counts := snapshotStatusCounts(t, env.f, env.campID); counts["queued"] != 2 {
					t.Fatalf("快照应为 2 条 queued，实际 %v", counts)
				}
			} else {
				if row.FailedCount != 2 {
					t.Fatalf("并发下关闭队列 failed_count 应恰好为 2，实际 %d", row.FailedCount)
				}
				if counts := snapshotStatusCounts(t, env.f, env.campID); counts["failed"] != 2 {
					t.Fatalf("快照应为 2 条 failed，实际 %v", counts)
				}
			}
		})
	}
}

// TestCampaignReliabilityPartialFailureAndRetryAndIdempotency 6. 部分失败 + 计数写错误恢复 + handleMailSend 重投幂等 + A/B 两阶段。
func TestCampaignReliabilityPartialFailureAndRetryAndIdempotency(t *testing.T) {
	t.Run("partial_failure_and_count_error_recovery", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"sup@example.com", "ok1@example.com", "ok2@example.com"}, false)
		ctx := context.Background()
		if err := env.f.m.AddSuppression(ctx, &mailmodel.MailSuppressionEntity{
			Email: "sup@example.com", Reason: mailmodel.SuppressionReasonUnsubscribe,
		}); err != nil {
			t.Fatal(err)
		}
		// 用关闭队列触发 ok1/ok2 失败，同时注入一次 mail_campaigns 计数写失败。
		useDisabledQueue(t)
		var injected atomic.Bool
		cbName := "test_fail_campaign_count_once"
		errInject := errors.New("injected count update failure")
		if err := env.f.db.Callback().Update().Before("gorm:update").Register(cbName, func(tx *gorm.DB) {
			if tx.Statement.Table != "mail_campaigns" {
				return
			}
			if dest, ok := tx.Statement.Dest.(map[string]any); ok {
				if _, hasFailed := dest["failed_count"]; hasFailed && injected.CompareAndSwap(false, true) {
					_ = tx.AddError(errInject)
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = env.f.db.Callback().Update().Remove(cbName) })

		err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID})
		if !errors.Is(err, errInject) {
			t.Fatalf("计数写失败应上抛错误，实际 %v", err)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.Status == mailmodel.CampaignStatusSent {
			t.Fatal("计数写失败时活动不可误标 sent")
		}

		// 重试恢复：事务回滚保证没有双计。
		if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{CampaignID: env.campID}); err != nil {
			t.Fatalf("重试恢复失败: %v", err)
		}
		row, _ = env.f.m.GetCampaign(ctx, env.campID)
		if row.Status != mailmodel.CampaignStatusSent {
			t.Fatalf("恢复后活动应为 sent，实际 %s", row.Status)
		}
		if row.FailedCount != 2 {
			t.Fatalf("部分失败（1 抑制 + 2 入队失败）failed_count 应恰好为 2，实际 %d", row.FailedCount)
		}
		counts := snapshotStatusCounts(t, env.f, env.campID)
		if counts["suppressed"] != 1 || counts["failed"] != 2 {
			t.Fatalf("快照状态分布不符: %v", counts)
		}
	})

	t.Run("handle_mail_send_redelivery_idempotent_risk_blocked", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"risk@example.com"}, false)
		ctx := context.Background()
		// 设日上限 0 → Wait: 0 表示不限制，先插 1 条今日已发日志 + daily_limit=1 触发风控拦截。
		if err := env.f.m.UpdateAccountFields(ctx, env.accID, map[string]any{"daily_limit": 1}); err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		if err := env.f.m.CreateLog(ctx, &mailmodel.MailLogEntity{
			AccountID: &env.accID, ToEmail: "prior@example.com", Status: mailmodel.LogStatusSent, SentAt: &now,
		}); err != nil {
			t.Fatal(err)
		}
		cid := env.campID
		contactID := env.contacts[0].ID
		lg := &mailmodel.MailLogEntity{
			AccountID: &env.accID, ToEmail: env.contacts[0].Email, Status: mailmodel.LogStatusPending,
			CampaignID: &cid, ContactID: &contactID, DispatchRound: 1,
		}
		if err := env.f.m.CreateLog(ctx, lg); err != nil {
			t.Fatal(err)
		}
		mem := queue.UseMemory(t)
		env.f.svc.RegisterSendTaskHandlers()
		payload := mailservice.MailSendPayload{
			LogID: lg.ID, AccountID: env.accID, Purpose: mailmodel.AccountPurposeMarketing,
			To: env.contacts[0].Email, Subject: "风控测试", HTML: "<p>x</p>",
		}
		if err := mem.Enqueue(mailservice.TaskMailSend, payload); err != nil {
			t.Fatal(err)
		}
		if err := mem.Drain(ctx); err != nil {
			t.Fatalf("首次风控消费失败: %v", err)
		}
		// 强制重投同一 payload（模拟至少一次重投）。
		if err := mem.Enqueue(mailservice.TaskMailSend, payload); err != nil {
			t.Fatal(err)
		}
		if err := mem.Drain(ctx); err != nil {
			t.Fatalf("重投消费失败: %v", err)
		}
		afterLog, _ := env.f.m.GetLog(ctx, lg.ID)
		if afterLog.Status != mailmodel.LogStatusFailed {
			t.Fatalf("风控拦截后日志应为 failed，实际 %s", afterLog.Status)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.FailedCount != 1 {
			t.Fatalf("风控拦截重投不得双计 failed_count，期望 1，实际 %d", row.FailedCount)
		}
	})

	t.Run("handle_mail_send_redelivery_idempotent_success", func(t *testing.T) {
		env := setupReliabilityCampaign(t, []string{"succ@example.com"}, false)
		srv := startFakeSMTP(t)
		ctx := context.Background()
		if err := env.f.m.UpdateAccountFields(ctx, env.accID, map[string]any{
			"host": "127.0.0.1", "port": srv.Port(), "encryption": "none", "password_cipher": nil,
		}); err != nil {
			t.Fatal(err)
		}
		cid := env.campID
		contactID := env.contacts[0].ID
		lg := &mailmodel.MailLogEntity{
			AccountID: &env.accID, ToEmail: env.contacts[0].Email, Status: mailmodel.LogStatusPending,
			CampaignID: &cid, ContactID: &contactID, DispatchRound: 1,
		}
		if err := env.f.m.CreateLog(ctx, lg); err != nil {
			t.Fatal(err)
		}
		in := mailservice.OutboundInput{
			Source: mailservice.SendSourceCampaign, Purpose: mailservice.SendPurposeMarketing,
			AccountID: env.accID, To: env.contacts[0].Email, Subject: "幂等成功", Text: "ok",
			CampaignID: env.campID, ContactID: contactID,
		}
		if _, err := env.f.svc.DeliverSync(ctx, in, lg.ID); err != nil {
			t.Fatalf("首次 DeliverSync 失败: %v", err)
		}
		if _, err := env.f.svc.DeliverSync(ctx, in, lg.ID); err != nil {
			t.Fatalf("二次 DeliverSync 失败: %v", err)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.SentCount != 1 {
			t.Fatalf("重复写成功不得双计 sent_count，期望 1，实际 %d", row.SentCount)
		}
	})

	t.Run("ab_two_phase_exclusive_claim_and_exact_counts", func(t *testing.T) {
		emails := make([]string, 0, 8)
		for i := 0; i < 8; i++ {
			emails = append(emails, fmt.Sprintf("abrel%d@example.com", i))
		}
		env := setupReliabilityCampaign(t, emails, true)
		ctx := context.Background()
		for _, label := range []string{"A", "B"} {
			if err := env.f.m.CreateVariant(ctx, &mailmodel.MailCampaignVariantEntity{
				CampaignID: env.campID, Label: label, Subject: "主题" + label, TemplateID: &env.tplID,
			}); err != nil {
				t.Fatal(err)
			}
		}
		mem := queue.UseMemory(t)
		if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{
			CampaignID: env.campID, Phase: mailservice.CampaignPhaseTestForTest,
		}); err != nil {
			t.Fatalf("A/B test 阶段失败: %v", err)
		}
		row, _ := env.f.m.GetCampaign(ctx, env.campID)
		if row.Status == mailmodel.CampaignStatusSent {
			t.Fatal("A/B test 阶段不得置 sent")
		}
		rows, err := env.f.m.ListSnapshotRecipients(ctx, env.campID, 0, nil, 100)
		if err != nil {
			t.Fatal(err)
		}
		sampleQueued := 0
		pendingLeft := 0
		for _, r := range rows {
			switch r.Status {
			case "queued":
				sampleQueued++
			case "pending":
				pendingLeft++
				if strings.TrimSpace(r.ClaimToken) != "" || r.ClaimedAt != nil {
					t.Fatalf("A/B test 阶段样本外行不得被领取，实际 %+v", r)
				}
			default:
				t.Fatalf("A/B test 阶段出现异常快照状态 %s", r.Status)
			}
		}
		if sampleQueued == 0 || pendingLeft == 0 {
			t.Fatalf("A/B test 阶段应兼有样本与剩余 pending，实际 queued=%d pending=%d", sampleQueued, pendingLeft)
		}
		variants, _ := env.f.m.ListVariants(ctx, env.campID)
		variantSent := 0
		for _, v := range variants {
			variantSent += v.SentCount
		}
		if variantSent != sampleQueued {
			t.Fatalf("变体 sent_count 之和应等于样本 queued 数，期望 %d 实际 %d", sampleQueued, variantSent)
		}

		// 选胜者并执行 full 阶段。
		if _, err := env.f.svc.SelectABWinner(ctx, env.campID); err != nil {
			t.Fatal(err)
		}
		if err := env.f.svc.DispatchCampaign(ctx, mailservice.CampaignDispatchPayload{
			CampaignID: env.campID, Phase: mailservice.CampaignPhaseFullForTest,
		}); err != nil {
			t.Fatalf("A/B full 阶段失败: %v", err)
		}
		if got := mem.Count(mailservice.TaskMailSend); got != len(emails) {
			t.Fatalf("A/B 两阶段总入队数应恰好为 %d，实际 %d", len(emails), got)
		}
		logs := campaignLogs(t, env.f, env.campID)
		if len(logs) != len(emails) {
			t.Fatalf("A/B 两阶段总日志数应恰好为 %d，实际 %d", len(emails), len(logs))
		}
		perContact := map[uint64]int{}
		for _, lg := range logs {
			if lg.DispatchRound != 1 {
				t.Fatalf("预期 dispatch_round=1，实际 %d", lg.DispatchRound)
			}
			perContact[*lg.ContactID]++
		}
		for cid, n := range perContact {
			if n != 1 {
				t.Fatalf("联系人 %d 应恰好 1 条日志，实际 %d", cid, n)
			}
		}
		row, _ = env.f.m.GetCampaign(ctx, env.campID)
		if row.Status != mailmodel.CampaignStatusSent {
			t.Fatalf("A/B full 阶段完成后活动应为 sent，实际 %s", row.Status)
		}
	})
}

// TestResetSnapshotRecipientsIncrementsDispatchRound 验证 ResetSnapshotRecipientsToPending 递增 dispatch_round 并清空领取字段。
func TestResetSnapshotRecipientsIncrementsDispatchRound(t *testing.T) {
	env := setupReliabilityCampaign(t, []string{"round@example.com"}, false)
	ctx := context.Background()
	now := time.Now()
	if err := env.f.db.WithContext(ctx).Model(&mailmodel.MailCampaignRecipientEntity{}).
		Where("id = ?", env.snapIDs[0]).
		Updates(map[string]any{"status": "failed", "claim_token": "stale", "claimed_at": now}).Error; err != nil {
		t.Fatal(err)
	}
	affected, err := env.f.m.ResetSnapshotRecipientsToPending(ctx, env.campID, []string{"failed"})
	if err != nil {
		t.Fatal(err)
	}
	if affected != 1 {
		t.Fatalf("应重置 1 行，实际 %d", affected)
	}
	rows, err := env.f.m.ListSnapshotRecipients(ctx, env.campID, 0, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Status != "pending" || rows[0].DispatchRound != 2 || rows[0].ClaimToken != "" || rows[0].ClaimedAt != nil || rows[0].LogID != nil {
		t.Fatalf("重置后字段不符: %+v", rows)
	}
}

func TestCampaignReliabilityLateReceipts(t *testing.T) {
	ctx := context.Background()
	env := setupReliabilityCampaign(t, []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com"}, true)
	mem := queue.UseMemory(t)
	variant := &mailmodel.MailCampaignVariantEntity{CampaignID: env.campID, Label: "A", Subject: "主题", TemplateID: &env.tplID}
	if err := env.f.m.CreateVariant(ctx, variant); err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{mailmodel.LogStatusDelivered, mailmodel.LogStatusFailed, mailmodel.LogStatusSuppressed, mailmodel.LogStatusSent} {
		c := env.contacts[i]
		log := &mailmodel.MailLogEntity{ToEmail: c.Email, Status: status, CampaignID: &env.campID, ContactID: &c.ID, VariantID: &variant.ID, DispatchRound: 1}
		if err := env.f.m.CreateLog(ctx, log); err != nil {
			t.Fatal(err)
		}
		round := 1
		if i == 3 {
			round = 2
		}
		if err := env.f.db.Model(&mailmodel.MailCampaignRecipientEntity{}).Where("id = ?", env.snapIDs[i]).Updates(map[string]any{"status": "uncertain", "dispatch_round": round, "log_id": log.ID}).Error; err != nil {
			t.Fatal(err)
		}
	}
	ids, err := env.f.m.CampaignIDsWithLateReceipts(ctx, 20)
	if err != nil || len(ids) != 1 || ids[0] != env.campID {
		t.Fatalf("迟到回执扫描 %v %v", ids, err)
	}
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- env.f.svc.ReconcileLateReceipts(ctx) }()
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	counts := snapshotStatusCounts(t, env.f, env.campID)
	for _, status := range []string{"queued", "failed", "suppressed", "uncertain"} {
		if counts[status] != 1 {
			t.Fatalf("旧轮次不得推进当前快照，实际 %v", counts)
		}
	}
	variants, err := env.f.m.ListVariants(ctx, env.campID)
	if err != nil || len(variants) != 1 || variants[0].SentCount != 1 {
		t.Fatalf("变体计数错误 %v %v", variants, err)
	}
	if mem.Count(mailservice.TaskMailSend) != 0 {
		t.Fatal("迟到回执不得触发重发")
	}
}

func TestCampaignReliabilityLookupRetry(t *testing.T) {
	for _, table := range []string{"mail_campaigns", "mail_templates"} {
		t.Run(table, func(t *testing.T) {
			ctx := context.Background()
			env := setupReliabilityCampaign(t, []string{"read@example.com"}, false)
			mem := queue.UseMemory(t)
			forced := errors.New("模拟暂时性读库失败")
			var fired atomic.Bool
			if err := env.f.db.Callback().Query().Before("gorm:query").Register("test:lookup_"+table, func(db *gorm.DB) {
				if db.Statement.Table == table && fired.CompareAndSwap(false, true) {
					db.AddError(forced)
				}
			}); err != nil {
				t.Fatal(err)
			}
			payload := mailservice.CampaignDispatchPayload{CampaignID: env.campID}
			if err := env.f.svc.DispatchCampaign(ctx, payload); !errors.Is(err, forced) {
				t.Fatalf("临时错误未交给队列重试 %v", err)
			}
			if mem.Count(mailservice.TaskMailSend) != 0 {
				t.Fatal("读取失败不得入队")
			}
			for i := 0; i < 2; i++ {
				if err := env.f.svc.DispatchCampaign(ctx, payload); err != nil {
					t.Fatal(err)
				}
			}
			if mem.Count(mailservice.TaskMailSend) != 1 {
				t.Fatal("恢复重试应且仅应入队一次")
			}
		})
	}
}
