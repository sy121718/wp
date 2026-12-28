package feature

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	mailcontract "go_wp/internal/module/mail/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/publish"
	"go_wp/pkg/queue"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

type noticeSender struct {
	calls atomic.Int32
	send  func(context.Context, *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error)
}

func (s *noticeSender) SendFormNoticeOnce(ctx context.Context, in *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
	s.calls.Add(1)
	return s.send(ctx, in)
}

type unavailableNoticeQueue struct{ *queue.MemoryQueue }

func (q unavailableNoticeQueue) Enqueue(string, any, ...queue.Option) error {
	return errors.New("isolated enqueue failure")
}

type noticeFixture struct {
	features                *projectservice.Service
	db                      *gorm.DB
	svc                     *presentationservice.Service
	sender                  *noticeSender
	q                       *queue.MemoryQueue
	project, site, contract string
}

func newNoticeFixture(t *testing.T) *noticeFixture {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	p := uuid.NewString()
	support.SeedProjectRow(t, db, p, "通知测试")
	site := support.SeedDefaultSiteRow(t, db, p)
	if err := db.Exec(`UPDATE sites SET settings='{"contactEmail":"ops@example.com"}' WHERE id=?`, site).Error; err != nil {
		t.Fatal(err)
	}
	projects := projectservice.NewService(db)
	if err := db.Table("sites").Where("id=?", site).Update("status", "active").Error; err != nil {
		t.Fatal(err)
	}
	support.EnableFeatures(t, db, p, site, projectcontract.FeatureFormNotify|projectcontract.FeatureFormSpam)
	if err := projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	sender := &noticeSender{send: func(_ context.Context, in *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
		if in.To != "ops@example.com" || in.Fields["note"] != "hello" || in.Locale != "en-US" {
			t.Errorf("错误通知事实: %+v", in)
		}
		return mailcontract.NoticeOutcome{State: "accepted", ProviderMessageID: "fake-accepted"}, nil
	}}
	svc := presentationservice.NewService(db, nil, nil, projects, nil, nil)
	svc.Link(presentationservice.PresentationLinkDeps{Sites: sites, FormNoticeSender: sender})
	q := queue.UseMemory(t)
	svc.RegisterFormNoticeHandler()
	m := &publish.Manifest{SourceID: uuid.NewString(), SourceType: publish.SourceTypePage, CanonicalPath: "/contact", Lang: "en-US", References: &publish.ReferenceSnapshot{ProjectID: p}}
	key, err := m.FormRecorder().Record(p, "contact", []byte("input"), []publish.FormField{{Name: "note", Required: true}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := publish.NewArtifact([]byte("<html>contact</html>"), m)
	if err != nil {
		t.Fatal(err)
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	loc, err := store.PutArtifact(a)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), site)
	if err != nil {
		t.Fatal(err)
	}
	if err = pub.Activate("/contact", loc); err != nil {
		t.Fatal(err)
	}
	return &noticeFixture{projects, db, svc, sender, q, p, site, key}
}
func (f *noticeFixture) submit(t *testing.T) {
	t.Helper()
	if err := f.svc.SubmitSiteForm(context.Background(), &presentationdto.SiteFormSubmitReq{ProjectID: f.project, SourceSiteID: f.site, PagePath: "/contact", Contract: f.contract, IPHash: uuid.NewString(), Fields: map[string]string{"note": "hello", "ignored": "secret"}}, nil); err != nil {
		t.Fatal(err)
	}
}
func (f *noticeFixture) notice(t *testing.T) presentationmodel.FormNotification {
	t.Helper()
	var n presentationmodel.FormNotification
	if err := f.db.Order("create_time DESC").Take(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}
func (f *noticeFixture) due(t *testing.T) {
	t.Helper()
	if err := f.db.Exec("UPDATE site_form_notifications SET dispatch_after=now()-interval '1 minute'").Error; err != nil {
		t.Fatal(err)
	}
}
func (f *noticeFixture) dispatch(t *testing.T) {
	t.Helper()
	if _, err := f.svc.DispatchFormNotifications(context.Background(), 100); err != nil {
		t.Fatal(err)
	}
}
func (f *noticeFixture) drain(t *testing.T) {
	t.Helper()
	if err := f.q.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func TestFormNotificationOutboxAtomicAndReplay(t *testing.T) {
	f := newNoticeFixture(t)
	f.submit(t)
	n := f.notice(t)
	if n.State != "queued" || f.sender.calls.Load() != 0 || len(f.q.Records()) != 0 {
		t.Fatalf("收件不能依赖worker: %+v", n)
	}
	f.dispatch(t)
	records := f.q.Records()
	if len(records) != 1 {
		t.Fatalf("派发%d", len(records))
	}
	f.drain(t)
	n = f.notice(t)
	if n.State != "accepted" || n.Attempts != 1 {
		t.Fatalf("错误结果: %+v", n)
	}
	if err := f.q.Enqueue(records[0].TaskType, records[0].Payload); err != nil {
		t.Fatal(err)
	}
	f.drain(t)
	if f.sender.calls.Load() != 1 {
		t.Fatal("重放重复发送")
	}
	if err := f.db.Exec(`ALTER TABLE site_form_notifications ADD CONSTRAINT isolated_notice_fault CHECK(false) NOT VALID`).Error; err != nil {
		t.Fatal(err)
	}
	err := f.svc.SubmitSiteForm(context.Background(), &presentationdto.SiteFormSubmitReq{ProjectID: f.project, SourceSiteID: f.site, PagePath: "/contact", Contract: f.contract, Fields: map[string]string{"note": "hello"}}, nil)
	if err == nil {
		t.Fatal("通知写入故障未回滚")
	}
	var count int64
	if err = f.db.Table("site_form_submissions").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("收件未原子回滚 count=%d err=%v", count, err)
	}
}
func TestFormNotificationDispatchFailureLossAndWritebackFailure(t *testing.T) {
	f := newNoticeFixture(t)
	f.submit(t)
	restore := queue.UseProvider(unavailableNoticeQueue{f.q})
	_, err := f.svc.DispatchFormNotifications(context.Background(), 100)
	restore()
	if err == nil {
		t.Fatal("派发故障被吞")
	}
	if n := f.notice(t); n.State != "queued" || n.FailureKind != "queue_unavailable" {
		t.Fatalf("通知丢失: %+v", n)
	}
	f.due(t)
	f.dispatch(t)
	f.q.Reset()
	f.due(t)
	f.dispatch(t)
	if len(f.q.Records()) != 1 {
		t.Fatal("丢失任务未恢复")
	}
	// provider接受后本地回写故障：派发租约仍保留，下一轮可重复投递，业务尝试只执行一次。
	f.q.Reset()
	f.due(t)
	if err = f.db.Exec(`ALTER TABLE site_form_notifications ADD CONSTRAINT isolated_dispatch_fault CHECK(dispatched_at IS NULL) NOT VALID`).Error; err != nil {
		t.Fatal(err)
	}
	if err = f.db.Exec(`UPDATE site_form_notifications SET dispatched_at=NULL`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.DispatchFormNotifications(context.Background(), 100); err == nil {
		t.Fatal("回写故障未报告")
	}
	if len(f.q.Records()) != 1 {
		t.Fatal("provider未实际接受")
	}
	if err = f.db.Exec(`ALTER TABLE site_form_notifications DROP CONSTRAINT isolated_dispatch_fault`).Error; err != nil {
		t.Fatal(err)
	}
	f.due(t)
	f.dispatch(t)
	f.drain(t)
	if f.sender.calls.Load() != 1 || f.notice(t).State != "accepted" {
		t.Fatal("重复派发重复发送")
	}
}
func TestFormNotificationUnknownAndLateFailure(t *testing.T) {
	for _, confirm := range []bool{false, true} {
		t.Run(map[bool]string{false: "stale_then_failed", true: "confirmed_then_failed"}[confirm], func(t *testing.T) {
			f := newNoticeFixture(t)
			entered, release := make(chan struct{}), make(chan struct{})
			f.sender.send = func(context.Context, *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
				close(entered)
				<-release
				return mailcontract.NoticeOutcome{State: "failed", FailureKind: "rejected", Retryable: true}, errors.New("late 451")
			}
			f.submit(t)
			f.dispatch(t)
			done := make(chan error, 1)
			go func() { done <- f.q.Drain(context.Background()) }()
			<-entered
			if err := f.db.Exec(`UPDATE site_form_notifications SET started_at=now()-interval '5 minutes'`).Error; err != nil {
				t.Fatal(err)
			}
			f.dispatch(t)
			n := f.notice(t)
			if n.State != "unknown" {
				t.Fatalf("中断结果必须未知: %+v", n)
			}
			if confirm {
				if err := f.svc.RetryFormNotification(context.Background(), &presentationdto.FormNotificationRetryReq{ReviewNote: "已核对隔离发送记录", OperatorID: "operator", ID: n.ID, ProjectID: f.project, SiteID: f.site, Round: n.Round, Decision: "accepted", Confirmed: true}); err != nil {
					t.Fatal(err)
				}
			}
			close(release)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			n = f.notice(t)
			want := "unknown"
			if confirm {
				want = "accepted"
			}
			if n.State != want || n.Round != 1 {
				t.Fatalf("迟到回执覆盖状态: %+v", n)
			}
			var a presentationmodel.FormNotificationAttempt
			if err := f.db.Take(&a).Error; err != nil {
				t.Fatal(err)
			}
			if confirm && (a.State != "accepted" || a.Resolution != "confirmed_accepted") {
				t.Fatalf("人工确认未封闭尝试: %+v", a)
			}
			f.due(t)
			f.dispatch(t)
			if len(f.q.Records()) != 0 || f.sender.calls.Load() != 1 {
				t.Fatal("未知结果被自动重发")
			}
		})
	}
}
func TestFormNotificationRetryIsolationAndBound(t *testing.T) {
	f := newNoticeFixture(t)
	f.sender.send = func(context.Context, *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
		return mailcontract.NoticeOutcome{State: "failed", FailureKind: "rejected", Retryable: true}, errors.New("fake 451")
	}
	f.submit(t)
	for range 3 {
		f.due(t)
		f.dispatch(t)
		f.drain(t)
	}
	n := f.notice(t)
	if n.State != "failed" || n.Attempts != 3 || n.Round != 3 {
		t.Fatalf("自动重试失去上限: %+v", n)
	}
	p2 := uuid.NewString()
	support.SeedProjectRow(t, f.db, p2, "隔离工程")
	s2 := support.SeedDefaultSiteRow(t, f.db, p2)
	for _, scope := range [][2]string{{p2, s2}, {f.project, s2}} {
		if err := f.svc.RetryFormNotification(context.Background(), &presentationdto.FormNotificationRetryReq{ReviewNote: "已核对隔离发送记录", OperatorID: "operator", ID: n.ID, ProjectID: scope[0], SiteID: scope[1], Round: n.Round, Decision: "retry"}); err == nil {
			t.Fatal("跨工程/站点重试成功")
		}
	}
	if err := f.db.Exec(`INSERT INTO sites(project_id,code,name)VALUES(?, 'second','同工程第二站点')`, f.project).Error; err != nil {
		t.Fatal(err)
	}
	var sameProjectSite string
	if err := f.db.Raw(`SELECT id FROM sites WHERE project_id=? AND code='second'`, f.project).Scan(&sameProjectSite).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RetryFormNotification(context.Background(), &presentationdto.FormNotificationRetryReq{ReviewNote: "已核对隔离发送记录", OperatorID: "operator", ID: n.ID, ProjectID: f.project, SiteID: sameProjectSite, Round: n.Round, Decision: "retry"}); err == nil {
		t.Fatal("同工程跨站重试成功")
	}
	f.sender.send = func(context.Context, *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
		return mailcontract.NoticeOutcome{State: "accepted"}, nil
	}
	req := &presentationdto.FormNotificationRetryReq{ReviewNote: "已核对隔离发送记录", OperatorID: "operator", ID: n.ID, ProjectID: f.project, SiteID: f.site, Round: n.Round, Decision: "retry"}
	if err := f.svc.RetryFormNotification(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RetryFormNotification(context.Background(), req); err == nil {
		t.Fatal("重复操作未被版本阻止")
	}
	f.dispatch(t)
	f.drain(t)
	if n = f.notice(t); n.State != "accepted" || n.Attempts != 4 || n.Round != 4 {
		t.Fatalf("人工恢复失败: %+v", n)
	}
	var count int64
	f.db.Table("site_form_submissions").Count(&count)
	if count != 1 {
		t.Fatal("人工恢复重复收件")
	}
}

func TestFormNotificationBlockedUnknownAndManualRecovery(t *testing.T) {
	f := newNoticeFixture(t)
	if err := f.db.Exec(`UPDATE sites SET settings='{}' WHERE id=?`, f.site).Error; err != nil {
		t.Fatal(err)
	}
	f.submit(t)
	f.dispatch(t)
	f.drain(t)
	n := f.notice(t)
	if n.State != "blocked" || n.FailureKind != "recipient_missing" || f.sender.calls.Load() != 0 {
		t.Fatalf("缺联系人丢失或伪成功: %+v", n)
	}
	if err := f.db.Exec(`UPDATE sites SET settings='{"contactEmail":"ops@example.com"}' WHERE id=?`, f.site).Error; err != nil {
		t.Fatal(err)
	}
	f.sender.send = func(context.Context, *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
		return mailcontract.NoticeOutcome{State: "unknown", FailureKind: "delivery_unknown", ProviderMessageID: "stable-message"}, errors.New("fake EOF")
	}
	if err := f.svc.RetryFormNotification(context.Background(), &presentationdto.FormNotificationRetryReq{ReviewNote: "已核对隔离发送记录", OperatorID: "operator", ID: n.ID, ProjectID: f.project, SiteID: f.site, Round: n.Round, Decision: "retry"}); err != nil {
		t.Fatal(err)
	}
	f.dispatch(t)
	f.drain(t)
	n = f.notice(t)
	if n.State != "unknown" || n.ProviderMessageID != "stable-message" {
		t.Fatalf("未知结果未保留: %+v", n)
	}
	req := &presentationdto.FormNotificationRetryReq{ReviewNote: "已核对隔离发送记录", OperatorID: "operator", ID: n.ID, ProjectID: f.project, SiteID: f.site, Round: n.Round, Decision: "retry"}
	if err := f.svc.RetryFormNotification(context.Background(), req); err == nil {
		t.Fatal("未确认风险即重发未知结果")
	}
	req.Confirmed = true
	if err := f.svc.RetryFormNotification(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	f.sender.send = func(context.Context, *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
		return mailcontract.NoticeOutcome{State: "accepted"}, nil
	}
	f.dispatch(t)
	f.drain(t)
	n = f.notice(t)
	if n.State != "accepted" || n.Attempts != 3 {
		t.Fatalf("恢复错误: %+v", n)
	}
	var count int64
	if err := f.db.Table("site_form_submissions").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("恢复产生重复收件: %d %v", count, err)
	}
}

type existingNoticeQueue struct{ *queue.MemoryQueue }

func (q existingNoticeQueue) Enqueue(string, any, ...queue.Option) error {
	return queue.ErrTaskAlreadyExists
}
func TestFormNotificationExistingQueueTaskIsDispatched(t *testing.T) {
	f := newNoticeFixture(t)
	f.submit(t)
	f.dispatch(t)
	f.due(t)
	restore := queue.UseProvider(existingNoticeQueue{f.q})
	count, err := f.svc.DispatchFormNotifications(context.Background(), 100)
	restore()
	if err != nil || count != 1 {
		t.Fatalf("已有任务被误判派发失败: count=%d err=%v", count, err)
	}
	if n := f.notice(t); n.FailureKind != "" || n.State != "queued" {
		t.Fatalf("错误派发事实: %+v", n)
	}
	f.drain(t)
	if f.sender.calls.Load() != 1 {
		t.Fatal("重复派发重复发送")
	}
}

func TestFormFeaturesOffKeepsBaseInbox(t *testing.T) {
	f := newNoticeFixture(t)
	ctx := t.Context()
	f.submit(t)
	f.dispatch(t)
	if len(f.q.Records()) != 1 {
		t.Fatal("未派发测试通知")
	}
	if err := f.db.Table("sites").Where("id=?", f.site).Update("feature_mask", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.features.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("ALTER TABLE site_form_notifications RENAME TO disabled_notifications").Error; err != nil {
		t.Fatal(err)
	}
	f.drain(t)
	f.submit(t)
	f.dispatch(t)
	if f.sender.calls.Load() != 0 {
		t.Fatal("关闭后仍发送通知")
	}
	query := &presentationdto.SiteFormInboxQuery{Project: f.project, SiteID: f.site}
	box, err := f.svc.FormInbox(ctx, query)
	if err != nil || len(box.Rows) != 2 || box.NotifyEnabled || box.SpamEnabled {
		t.Fatalf("关闭后收件失效或仍在读取通知 %+v %v", box, err)
	}
	query.Status = "spam"
	if _, err := f.svc.FormInbox(ctx, query); err == nil {
		t.Fatal("关闭后仍可查看垃圾箱")
	}
	if err := f.svc.UpdateFormSubmissionStatus(ctx, &presentationdto.SiteFormInboxStatusFormReq{ProjectID: f.project, ID: box.Rows[0].ID, Status: "spam"}); err == nil {
		t.Fatal("关闭后仍可标记垃圾邮件")
	}
	if err := f.svc.UpdateFormSubmissionStatus(ctx, &presentationdto.SiteFormInboxStatusFormReq{ProjectID: f.project, ID: box.Rows[0].ID, Status: "read"}); err != nil {
		t.Fatal(err)
	}
}
