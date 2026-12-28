package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	cartdto "go_wp/internal/module/cart/dto"
	cartmodel "go_wp/internal/module/cart/model"
	cartservice "go_wp/internal/module/cart/service"
	mailcontract "go_wp/internal/module/mail/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/queue"
	"go_wp/public/test/support"
	"gorm.io/gorm"
	"sync/atomic"
	"testing"
	"time"
)

type sequenceMail struct {
	mailcontract.MailService
	calls atomic.Int32
	send  func(context.Context, *mailcontract.RecoveryMailInput) (mailcontract.NoticeOutcome, error)
}

func (m *sequenceMail) SendRecoveryEmailOnce(ctx context.Context, in *mailcontract.RecoveryMailInput) (mailcontract.NoticeOutcome, error) {
	m.calls.Add(1)
	return m.send(ctx, in)
}
func testRecoverySteps() []cartdto.RecoveryStepConfig {
	return []cartdto.RecoveryStepConfig{{Key: "reminder", Minutes: 0, TemplateKey: "cart_abandoned", Enabled: true}, {Key: "followup", Minutes: 1, TemplateKey: "cart_abandoned", Enabled: true}, {Key: "final", Minutes: 2, TemplateKey: "cart_abandoned", Enabled: true}}
}

type sequenceFixture struct {
	db                      *gorm.DB
	svc                     *cartservice.Service
	model                   *cartmodel.Model
	projects                *projectservice.Service
	mail                    *sequenceMail
	q                       *queue.MemoryQueue
	project, site, snapshot string
}

func newSequenceFixture(t *testing.T) *sequenceFixture {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	pid := uuid.NewString()
	support.SeedProjectRow(t, db, pid, "跟进测试")
	sid := support.ActivateBrowserSite(t, db, pid, "shop.example.test")
	projects := projectservice.NewService(db)
	support.EnableFeatures(t, db, pid, sid, projectcontract.FeatureRecovery)
	if err := projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	mail := &sequenceMail{send: func(_ context.Context, in *mailcontract.RecoveryMailInput) (mailcontract.NoticeOutcome, error) {
		if in.Request.Purpose != "marketing" || in.Request.To != "buyer@example.com" || in.Request.Vars["cart_url"] != "https://shop.example.test/cart" {
			t.Errorf("营销邮件业务事实错误: %+v", in)
		}
		return mailcontract.NoticeOutcome{State: "accepted", ProviderMessageID: "fake-accepted"}, nil
	}}
	svc := cartservice.NewService(nil, nil, nil, "isolated-secret", nil, db, mail, projects)
	svc.LinkModuleSettings(projects)
	svc.LinkSiteDomain(func(context.Context, string, string) (string, error) { return "https://shop.example.test", nil })
	q := queue.UseMemory(t)
	svc.RegisterRecoverySequenceHandler()
	st := &cartdto.CartSettingsResp{TrackingEnabled: true, AbandonAfterMinutes: 5, RecoveryEnabled: true, RecoveryEmailEnabled: true, RecoveryCouponType: "fixed", RecoveryCouponExpireDays: 7, RecoverySteps: testRecoverySteps()}
	if err := svc.SaveCartSettings(context.Background(), pid, st, "1", "test"); err != nil {
		t.Fatal(err)
	}
	snapshot := uuid.NewString()
	model := cartmodel.NewModel(db)
	old := time.Now().UTC().Add(-2 * time.Hour)
	if err := model.UpsertSnapshot(context.Background(), &cartmodel.SnapshotEntity{ID: snapshot, ProjectID: pid, SiteID: sid, VisitorKey: "visitor", Email: "buyer@example.com", Items: []byte(`[{"lineId":"line-a","variantId":"v1","quantity":1,"productName":"Demo"}]`), ItemCount: 1, LineCount: 1, Total: 100, Currency: "USD", Status: "active", LastActiveAt: old, CreateTime: old, UpdateTime: old}); err != nil {
		t.Fatal(err)
	}
	return &sequenceFixture{db, svc, model, projects, mail, q, pid, sid, snapshot}
}
func (f *sequenceFixture) start(t *testing.T) {
	t.Helper()
	if err := f.svc.SendRecoveryEmail(context.Background(), f.project, f.snapshot, 1, "test"); err != nil {
		t.Fatal(err)
	}
}
func (f *sequenceFixture) dispatch(t *testing.T) {
	t.Helper()
	if _, err := f.svc.DispatchRecoverySequences(context.Background(), f.project, 100); err != nil {
		t.Fatal(err)
	}
}
func (f *sequenceFixture) drain(t *testing.T) {
	t.Helper()
	if err := f.q.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func (f *sequenceFixture) run(t *testing.T) cartmodel.RecoveryRun {
	t.Helper()
	var row cartmodel.RecoveryRun
	if err := f.db.Order("create_time DESC").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row
}
func (f *sequenceFixture) steps(t *testing.T) []cartmodel.RecoveryStep {
	t.Helper()
	var rows []cartmodel.RecoveryStep
	if err := f.db.Order("due_at,step_key").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}
func TestRecoverySequenceStepsReplayAndStartupCooldown(t *testing.T) {
	f := newSequenceFixture(t)
	f.start(t)
	f.start(t)
	var count int64
	if err := f.db.Table("cart_recovery_runs").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("重复启动产生新运行: %d %v", count, err)
	}
	for i := range 3 {
		if i > 0 {
			if err := f.db.Exec(`UPDATE cart_recovery_steps SET due_at=now()-interval '1 minute',dispatch_after=now()-interval '1 minute' WHERE state='queued'`).Error; err != nil {
				t.Fatal(err)
			}
		}
		f.dispatch(t)
		records := f.q.Records()
		if len(records) != 1 {
			t.Fatalf("必须按前步accepted逐封执行: step=%d queued=%d", i, len(records))
		}
		f.drain(t)
		if err := f.q.Enqueue(records[0].TaskType, records[0].Payload); err != nil {
			t.Fatal(err)
		}
		f.drain(t)
		if f.mail.calls.Load() != int32(i+1) {
			t.Fatal("重放重复发送")
		}
	}
	if run := f.run(t); run.State != "completed" {
		t.Fatalf("未完成序列: %+v", run)
	}
	for _, step := range f.steps(t) {
		if step.State != "accepted" || step.Round != 1 {
			t.Fatalf("错误步骤事实: %+v", step)
		}
	}
	// 相同访客再次修改购物车：创建新运行但首次受最近接收24小时冷却，不影响已完成本轮三封。
	if err := f.db.Exec(`UPDATE cart_snapshots SET items='[{"lineId":"changed","quantity":2}]',last_active_at=now()-interval '10 minutes' WHERE id=?`, f.snapshot).Error; err != nil {
		t.Fatal(err)
	}
	f.start(t)
	f.dispatch(t)
	if len(f.q.Records()) != 0 {
		t.Fatal("新运行绕过启动冷却")
	}
}
func TestRecoverySequenceCancelsRevisedSourcesAndScope(t *testing.T) {
	for _, change := range []string{"active", "completed", "recovered", "email", "items"} {
		t.Run(change, func(t *testing.T) {
			f := newSequenceFixture(t)
			f.start(t)
			f.dispatch(t)
			switch change {
			case "active":
				f.db.Exec(`UPDATE cart_snapshots SET last_active_at=now() WHERE id=?`, f.snapshot)
			case "completed":
				f.db.Exec(`UPDATE cart_snapshots SET status='completed' WHERE id=?`, f.snapshot)
			case "recovered":
				f.db.Exec(`UPDATE cart_snapshots SET recovered_at=now() WHERE id=?`, f.snapshot)
			case "email":
				f.db.Exec(`UPDATE cart_snapshots SET email='new@example.com' WHERE id=?`, f.snapshot)
			case "items":
				f.db.Exec(`UPDATE cart_snapshots SET items='[{"lineId":"new-line","quantity":2}]' WHERE id=?`, f.snapshot)
			case "config":
				st, err := f.svc.GetCartSettings(context.Background(), f.project)
				if err != nil {
					t.Fatal(err)
				}
				st.RecoverySteps[1].Minutes = 3
				st.RecoverySteps[2].Minutes = 4
				if err = f.svc.SaveCartSettings(context.Background(), f.project, st, "1", "test"); err != nil {
					t.Fatal(err)
				}
			}
			f.drain(t)
			if f.mail.calls.Load() != 0 || f.run(t).State != "cancelled" {
				t.Fatalf("旧轮次继续发送: calls=%d run=%+v", f.mail.calls.Load(), f.run(t))
			}
		})
	}
}
func TestRecoverySequenceUnknownManualAndLateFailure(t *testing.T) {
	f := newSequenceFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	f.mail.send = func(context.Context, *mailcontract.RecoveryMailInput) (mailcontract.NoticeOutcome, error) {
		close(entered)
		<-release
		return mailcontract.NoticeOutcome{State: "failed", FailureKind: "rejected", Retryable: true}, errors.New("late fake 451")
	}
	f.start(t)
	f.dispatch(t)
	done := make(chan error, 1)
	go func() { done <- f.q.Drain(context.Background()) }()
	<-entered
	if err := f.db.Exec(`UPDATE cart_recovery_steps SET started_at=now()-interval '5 minutes' WHERE state='sending'`).Error; err != nil {
		t.Fatal(err)
	}
	f.dispatch(t)
	steps := f.steps(t)
	step := steps[0]
	run := f.run(t)
	if step.State != "unknown" || run.State != "unknown" {
		t.Fatalf("中断未标记未知: %+v %+v", step, run)
	}
	req := &cartdto.CartRecoveryEmailReq{ProjectID: f.project, SnapshotID: f.snapshot, RunID: run.ID, StepID: step.ID, Round: step.Round, Decision: "accepted", Confirmed: true, ReviewNote: "已核对隔离提供方记录"}
	if err := f.svc.SendRecoveryEmailFromForm(context.Background(), req, 1, "test", []projectcontract.ProjectResp{{ID: f.project}}); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	step = f.steps(t)[0]
	if step.State != "accepted" {
		t.Fatalf("迟到失败覆盖人工确认: %+v", step)
	}
	var attempt cartmodel.RecoveryAttempt
	if err := f.db.Take(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	if attempt.State != "accepted" || attempt.Resolution != "accepted" {
		t.Fatalf("尝试未封闭: %+v", attempt)
	}
	if err := f.svc.SendRecoveryEmailFromForm(context.Background(), req, 1, "test", []projectcontract.ProjectResp{{ID: f.project}}); err == nil {
		t.Fatal("重复确认未拒绝")
	}
	if err := f.db.Exec(`UPDATE cart_recovery_steps SET due_at=now()-interval '1 minute',dispatch_after=now()-interval '1 minute' WHERE state='queued'`).Error; err != nil {
		t.Fatal(err)
	}
	f.mail.send = func(context.Context, *mailcontract.RecoveryMailInput) (mailcontract.NoticeOutcome, error) {
		return mailcontract.NoticeOutcome{State: "suppressed", FailureKind: "suppressed"}, nil
	}
	f.dispatch(t)
	f.drain(t)
	if f.run(t).State != "suppressed" {
		t.Fatal("下一封退订后未停止")
	}
	f.dispatch(t)
	if len(f.q.Records()) != 0 {
		t.Fatal("退订后继续后续步骤")
	}
}

func TestRecoverySequenceFutureStepAndScope(t *testing.T) {
	f := newSequenceFixture(t)
	if err := f.db.Exec(`UPDATE cart_snapshots SET last_active_at=now()-interval '5 minutes 10 seconds' WHERE id=?`, f.snapshot).Error; err != nil {
		t.Fatal(err)
	}
	f.start(t)
	steps := f.steps(t)
	run := f.run(t)
	if steps[1].DueAt.Sub(steps[0].DueAt) != time.Minute || steps[2].DueAt.Sub(steps[1].DueAt) != 2*time.Minute {
		t.Fatal("初始计划没有按步骤等待累计")
	}
	f.dispatch(t)
	records := f.q.Records()
	f.q.Reset()
	p2 := uuid.NewString()
	support.SeedProjectRow(t, f.db, p2, "另一工程")
	s2 := support.SeedDefaultSiteRow(t, f.db, p2)
	if err := f.db.Exec(`INSERT INTO sites(project_id,code,name)VALUES(?,'second','另一站点')`, f.project).Error; err != nil {
		t.Fatal(err)
	}
	var sameSite string
	f.db.Raw(`SELECT id FROM sites WHERE project_id=? AND code='second'`, f.project).Scan(&sameSite)
	for _, scope := range [][2]string{{p2, s2}, {f.project, sameSite}} {
		var payload map[string]any
		if err := json.Unmarshal(records[0].Payload, &payload); err != nil {
			t.Fatal(err)
		}
		payload["ProjectID"], payload["SiteID"] = scope[0], scope[1]
		if err := f.q.Enqueue(records[0].TaskType, payload); err != nil {
			t.Fatal(err)
		}
		f.drain(t)
	}
	if f.mail.calls.Load() != 0 {
		t.Fatal("跨工程/同工程跨站任务发信")
	}
	if err := f.q.Enqueue(records[0].TaskType, records[0].Payload); err != nil {
		t.Fatal(err)
	}
	f.drain(t)
	f.dispatch(t)
	if f.mail.calls.Load() != 1 || len(f.q.Records()) != 0 {
		t.Fatal("未来步骤提前执行或跨站任务改变原运行")
	}
	// 伪造未来步骤任务也不能跳过due_at。
	payload := map[string]any{"ProjectID": f.project, "SiteID": f.site, "RunID": run.ID, "StepID": steps[1].ID, "Round": 1}
	if err := f.q.Enqueue("cart.recovery-step", payload); err != nil {
		t.Fatal(err)
	}
	f.drain(t)
	if f.mail.calls.Load() != 1 {
		t.Fatal("未来任务绕过计划时间")
	}
}

// 真实扫描入口复现审查反例：未知首封后改第三步不能产生第二次发送。
func TestRecoverySequenceUnknownSurvivesConfigurationRevision(t *testing.T) {
	f := newSequenceFixture(t)
	ctx := context.Background()
	st, err := f.svc.GetCartSettings(ctx, f.project)
	if err != nil {
		t.Fatal(err)
	}
	st.RecoverySequenceEnabled = true
	if err = f.svc.SaveCartSettings(ctx, f.project, st, "1", "operator"); err != nil {
		t.Fatal(err)
	}
	// 隔离夹具模拟昨天已显式启用，当前购物车属于启用后的新弃购。
	raw, err := f.projects.GetModuleSettings(ctx, f.project, "cart")
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err = json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	settings["recovery_sequence_since"] = time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339Nano)
	raw, err = json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.projects.SaveModuleSettings(ctx, f.project, "cart", raw); err != nil {
		t.Fatal(err)
	}
	f.mail.send = func(context.Context, *mailcontract.RecoveryMailInput) (mailcontract.NoticeOutcome, error) {
		return mailcontract.NoticeOutcome{State: "unknown", FailureKind: "delivery_unknown"}, errors.New("fake EOF after DATA")
	}
	projects, err := f.projects.ListProjectIDs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.RunAbandonedRecovery(ctx, projects)
	f.drain(t)
	original := f.run(t)
	first := f.steps(t)[0]
	st, err = f.svc.GetCartSettings(ctx, f.project)
	if err != nil {
		t.Fatal(err)
	}
	st.RecoverySteps[2].Minutes++
	if err = f.svc.SaveCartSettings(ctx, f.project, st, "1", "operator"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		f.svc.RunAbandonedRecovery(ctx, projects)
		f.drain(t)
	}
	var count int64
	if err = f.db.Table("cart_recovery_runs").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	current := f.run(t)
	if count != 1 || current.ID != original.ID || current.State != "unknown" || f.mail.calls.Load() != 1 || f.steps(t)[0].ID != first.ID {
		t.Fatalf("配置修订越过未知结果: count=%d calls=%d run=%+v", count, f.mail.calls.Load(), current)
	}
	req := &cartdto.CartRecoveryEmailReq{ProjectID: f.project, SnapshotID: f.snapshot, RunID: original.ID, StepID: first.ID, Round: first.Round, Decision: "accepted", Confirmed: true, ReviewNote: "提供方已确认"}
	if err = f.svc.SendRecoveryEmailFromForm(ctx, req, 0, "forged", []projectcontract.ProjectResp{{ID: f.project}}); err == nil {
		t.Fatal("缺操作人可确认未知结果")
	}
	req.ReviewNote = ""
	if err = f.svc.SendRecoveryEmailFromForm(ctx, req, 1, "operator", []projectcontract.ProjectResp{{ID: f.project}}); err == nil {
		t.Fatal("缺核对依据可确认未知结果")
	}
	req.ReviewNote = "提供方消息记录已核对"
	if err = f.svc.SendRecoveryEmailFromForm(ctx, req, 1, "operator", []projectcontract.ProjectResp{{ID: f.project}}); err != nil {
		t.Fatal(err)
	}
	f.svc.RunAbandonedRecovery(ctx, projects)
	f.drain(t)
	if f.mail.calls.Load() != 1 {
		t.Fatal("确认接收后立刻补发后续邮件")
	}
	var attempt cartmodel.RecoveryAttempt
	if err = f.db.Take(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	if attempt.OperatorID != 1 || attempt.ReviewNote != req.ReviewNote || attempt.Resolution != "accepted" {
		t.Fatalf("核对依据未落库: %+v", attempt)
	}
}
func TestRecoverySequenceLegacyConfigurationDoesNotSendHistoricalCarts(t *testing.T) {
	f := newSequenceFixture(t)
	ctx := context.Background()
	raw := []byte(`{"tracking_enabled":true,"abandon_after_minutes":5,"recovery_enabled":true,"recovery_email_enabled":true}`)
	if err := f.projects.SaveModuleSettings(ctx, f.project, "cart", raw); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`UPDATE cart_snapshots SET last_active_at=now()-interval '45 days' WHERE id=?`, f.snapshot).Error; err != nil {
		t.Fatal(err)
	}
	projects, err := f.projects.ListProjectIDs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		f.svc.RunAbandonedRecovery(ctx, projects)
		f.drain(t)
	}
	var count int64
	if err = f.db.Table("cart_recovery_runs").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 || f.mail.calls.Load() != 0 {
		t.Fatalf("旧配置补发历史邮件: runs=%d calls=%d", count, f.mail.calls.Load())
	}
	st, err := f.svc.GetCartSettings(ctx, f.project)
	if err != nil {
		t.Fatal(err)
	}
	st.RecoverySequenceEnabled = true
	if err = f.svc.SaveCartSettings(ctx, f.project, st, "1", "operator"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		f.svc.RunAbandonedRecovery(ctx, projects)
		f.drain(t)
	}
	if f.mail.calls.Load() != 0 {
		t.Fatal("显式启用仍补发启用前历史")
	}
}

func TestRecoverySequenceBacklogSpacingAndDisableReopen(t *testing.T) {
	for _, toggle := range []string{"email", "recovery", "tracking"} {
		t.Run(toggle, func(t *testing.T) {
			f := newSequenceFixture(t)
			ctx := context.Background()
			f.start(t)
			f.dispatch(t)
			old := f.q.Records()
			f.q.Reset()
			st, err := f.svc.GetCartSettings(ctx, f.project)
			if err != nil {
				t.Fatal(err)
			}
			switch toggle {
			case "email":
				st.RecoveryEmailEnabled = false
			case "recovery":
				st.RecoveryEnabled = false
			case "tracking":
				st.TrackingEnabled = false
			}
			if err = f.svc.SaveCartSettings(ctx, f.project, st, "1", "operator"); err != nil {
				t.Fatal(err)
			}
			if f.run(t).State != "cancelled" {
				t.Fatal("关闭没有同步终止旧运行")
			}
			st.RecoveryEmailEnabled = true
			st.RecoveryEnabled = true
			st.TrackingEnabled = true
			st.RecoverySequenceEnabled = true
			if err = f.svc.SaveCartSettings(ctx, f.project, st, "1", "operator"); err != nil {
				t.Fatal(err)
			}
			if err = f.q.Enqueue(old[0].TaskType, old[0].Payload); err != nil {
				t.Fatal(err)
			}
			f.drain(t)
			projects, err := f.projects.ListProjectIDs(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for range 3 {
				f.svc.RunAbandonedRecovery(ctx, projects)
				f.drain(t)
			}
			if f.mail.calls.Load() != 0 {
				t.Fatal("关闭再开或迟到任务重发旧购物车")
			}
		})
	}
	f := newSequenceFixture(t)
	f.start(t)
	f.dispatch(t)
	f.drain(t)
	first := f.steps(t)[0]
	second := f.steps(t)[1]
	if first.AcceptedAt == nil || second.DueAt.Before(first.AcceptedAt.Add(time.Minute)) {
		t.Fatalf("积压第二封未从实际接收保持间距: %+v %+v", first, second)
	}
	for range 3 {
		f.dispatch(t)
		f.drain(t)
	}
	if f.mail.calls.Load() != 1 {
		t.Fatal("长积压被压成数个扫描周期集中发送")
	}
	// 首次已接收的同收件人新购物车运行：改后续配置不能丢失24小时启动冷却。
	if err := f.db.Exec(`UPDATE cart_snapshots SET items='[{"lineId":"new","quantity":3}]',last_active_at=now()-interval '10 minutes' WHERE id=?`, f.snapshot).Error; err != nil {
		t.Fatal(err)
	}
	f.start(t)
	run := f.run(t)
	if run.StartAfter.Before(first.AcceptedAt.Add(24 * time.Hour)) {
		t.Fatal("新运行缺启动冷却")
	}
	st, err := f.svc.GetCartSettings(context.Background(), f.project)
	if err != nil {
		t.Fatal(err)
	}
	st.RecoverySteps[2].Minutes++
	if err = f.svc.SaveCartSettings(context.Background(), f.project, st, "1", "operator"); err != nil {
		t.Fatal(err)
	}
	f.start(t)
	f.dispatch(t)
	if len(f.q.Records()) != 0 {
		t.Fatal("配置修订绕过启动冷却")
	}
}
